//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  新公告的领取、独立评估、替代核对和发布事务
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// sourceForIntake 锁定公告、任务和上级栏目，复查授权与采集有效期。
func (cfg Authorization) sourceForIntake(r *repository.PolicyRepo, id uint64, now time.Time) (model.PolicySource, model.PolicyIntake, error) {
	row, err := r.LockedSource(id)
	var run model.PolicyIntake
	if err != nil {
		return row, run, err
	}
	if !row.Intake || row.Directory || !row.Enabled {
		return row, run, ai.ErrConflict
	}
	run, err = r.Intake(id)
	if err != nil {
		return row, run, err
	}
	if row.ParentID != 0 {
		parent, err := r.LockedSource(row.ParentID)
		if err != nil {
			return row, run, err
		}
		if !parent.Enabled || !parent.Directory || !parent.DirectoryChecked || !cfg.TrustedURL(parent.URL) || !source.RecentForMaintenance(parent, now) {
			return row, run, ai.ErrDisabled
		}
	}
	if !cfg.TrustedURL(row.URL) || !source.RecentForMaintenance(row, now) || row.Material == "" || row.Digest == "" {
		return row, run, ai.ErrDisabled
	}
	return row, run, nil
}

// finishIntake 清除已完成任务的租约与候选，同时关闭原链接的待处理状态。
func finishIntake(tx *repository.PolicyRepo, row model.PolicySource, state string) error {
	run := model.PolicyIntake{
		SourceID: row.ID,
		PolicyRun: model.PolicyRun{
			Status:        state,
			AttemptDigest: row.Digest,
		},
	}
	if err := tx.SaveIntake(&run); err != nil {
		return err
	}
	return tx.CloseLinks(row.URL, state)
}

// 新公告与已有事实只允许在完整范围唯一匹配、原文另行证实替代时合并。
// 在进入模型前单独读取候选，发布锁内还要复查头版本、草稿、暂停及冲突。
func replacementCandidate(r *repository.PolicyRepo, d policy.Rule) (repository.KnowledgePolicy, error) {
	var empty repository.KnowledgePolicy
	indexed := d
	indexed.Scope = evidence.ScopeIndex(indexed.Scope)
	keys, err := r.Conflicts(0, indexed)
	if err != nil || len(keys) == 0 {
		return empty, err
	}
	if len(keys) != 1 {
		return empty, ai.ErrConflict
	}
	head, err := r.ReplacementHead(keys[0])
	if err != nil {
		return empty, err
	}
	p, err := r.KnowledgeVersion(head.ID, head.CurrentVersion)
	if err != nil {
		return empty, err
	}
	if p.Snapshot.Scope != d.Scope || p.Paused || head.Draft != nil || head.State != "published" || d.ValidFrom <= p.ValidFrom {
		return empty, ai.ErrConflict
	}
	return p, nil
}

// intakeTask 绑定本次租约下的原件与候选政策，避免跨次使用不同版本的事实。
type intakeTask[C Settings] struct {
	// cfg 是领取时锁定的配置快照。
	cfg C
	// row 是领取时核准的公告。
	row model.PolicySource
	// target 在存在可能被替代的政策时保存该版本。
	target repository.KnowledgePolicy
	// lease 标识本次领取，未取得时不得调用模型。
	lease string
}

// IntakeOne 领取一份公告，在事务外评估并在重新取得发布锁后确认原件或写入版本。
func (w Workflow[C]) IntakeOne(ctx context.Context, now time.Time, assess Assess) error {
	r := w.Request(ctx)
	id, err := r.NextIntake(now)
	if err != nil || id == 0 {
		return err
	}
	var task intakeTask[C]
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
		return w.claimIntake(tx, id, now, &task)
	})
	if err != nil || task.lease == "" {
		return err
	}
	decision, assessErr := task.evaluate(ctx, r, evidence.Day(now), assess)
	end := maxPolicyTime(now)
	return r.Transaction(func(tx *repository.PolicyRepo) error {
		return w.commitIntake(tx, task, now, end, decision, assessErr)
	})
}

// claimIntake 在事务内核对原件、进度和候选版本，必要时更新租约。
func (w Workflow[C]) claimIntake(tx *repository.PolicyRepo, id uint64, now time.Time, task *intakeTask[C]) error {
	cfg, err := w.Settings(tx)
	if err != nil {
		return err
	}
	access := cfg.Automation()
	if !access.Enabled {
		return nil
	}
	row, run, err := access.sourceForIntake(tx, id, now)
	if errors.Is(err, ai.ErrDisabled) {
		run.PolicyRun = model.PolicyRun{
			AttemptDigest: row.Digest,
			Status:        "retrying",
			Reason:        "等待核准来源和栏目取得完整原文",
			NextAttemptAt: NextAttempt(now, 6*time.Hour),
		}
		return tx.SaveIntake(&run)
	}
	if err != nil {
		return err
	}
	if run.AttemptDigest == row.Digest && (run.NextAttemptAt == nil || run.NextAttemptAt.After(now)) {
		return nil
	}
	used, err := tx.SourceInUse(row.URL, evidence.Day(now))
	if err != nil {
		return err
	}
	if used {
		return finishIntake(tx, row, "linked")
	}
	// 仅缓存匹配的已发布版本号。跨日恢复仍须对新公告重新提取、独立核对明确替代条款。
	// 暂停模型时可保留同一文件的候选；材料变化仍须先清除旧候选。
	if run.CandidateID != 0 && (access.ModelDailyLimit > 0 || run.AttemptDigest != row.Digest) {
		if run.AttemptDigest == row.Digest {
			prior, loadErr := tx.KnowledgeVersion(run.CandidateID, run.CandidateVersion)
			if loadErr != nil && !errors.Is(loadErr, gorm.ErrRecordNotFound) {
				return loadErr
			}
			if loadErr == nil && !prior.Paused && prior.State == "published" && prior.Version == prior.CurrentVersion && prior.DraftRevision == run.CandidateRevision {
				task.target = prior
			}
		}
		run.CandidateID, run.CandidateVersion, run.CandidateRevision = 0, 0, 0
	}
	if Claim(&run.PolicyRun, row.Digest, access.ModelDailyLimit, now) {
		task.cfg, task.row, task.lease = cfg, row, run.LeaseToken
	}
	return tx.SaveIntake(&run)
}

// evaluate 在事务外提取新事实。匹配现有政策时，再单独验证新公告能否替代旧条款。
func (task *intakeTask[C]) evaluate(ctx context.Context, r *repository.PolicyRepo, today string, assess Assess) (Decision, error) {
	materials := []Material{{
		URL:   task.row.URL,
		Title: task.row.Title,
		Text:  task.row.Material,
	}}
	var decision Decision
	var assessErr error
	if task.target.PolicyID == 0 {
		decision, assessErr = assess(ctx, task.cfg.Automation(), nil, materials, today)
		if assessErr == nil && decision.Action == "create" {
			task.target, assessErr = replacementCandidate(r, decision.Rule)
		}
	}
	if assessErr == nil && task.target.PolicyID != 0 {
		decision, assessErr = assess(ctx, task.cfg.Automation(), &task.target.Snapshot, materials, today)
		if assessErr == nil && (decision.Action != "update" || decision.Rule.Scope != task.target.Snapshot.Scope || decision.Rule.ValidFrom <= task.target.ValidFrom) {
			assessErr = ai.ErrConflict
		}
	}
	return decision, assessErr
}

// commitIntake 重读授权、原件和租约，在发布锁内确认、发布或登记下次重试。
func (w Workflow[C]) commitIntake(tx *repository.PolicyRepo, task intakeTask[C], now, end time.Time, decision Decision, assessErr error) error {
	row, target := task.row, task.target
	if err := tx.LockRelease(); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	active, err := w.Settings(tx)
	if err != nil {
		return err
	}
	access := active.Automation()
	if !access.Allows(task.cfg.Automation()) {
		return ai.ErrConflict
	}
	current, run, err := access.sourceForIntake(tx, row.ID, end)
	if err != nil {
		return err
	}
	if row.Revision != current.Revision || current.Digest != row.Digest || run.LeaseToken != task.lease || evidence.Day(now) != evidence.Day(end) {
		return ai.ErrConflict
	}
	used, err := tx.SourceInUse(row.URL, evidence.Day(end))
	if err != nil {
		return err
	}
	if used {
		return finishIntake(tx, row, "linked")
	}
	if assessErr == nil {
		lib := w.NewSource(active, &current, end)
		switch {
		case decision.Action == "irrelevant" && target.PolicyID == 0:
			if err = w.confirmOfficialSources(tx, lib, []policy.Source{{URL: row.URL}}, end); err != nil {
				return err
			}
			return finishIntake(tx, row, "irrelevant")
		case decision.Action == "create" && target.PolicyID == 0 || decision.Action == "update" && target.PolicyID != 0:
			var head model.Policy
			if target.PolicyID != 0 {
				head, err = tx.Get(target.PolicyID, true)
				if err != nil {
					return err
				}
				latest, err := replacementCandidate(tx, decision.Rule)
				if err != nil || latest.PolicyID != target.PolicyID || head.DraftRevision != target.DraftRevision || head.CurrentVersion != target.Version {
					return ai.ErrConflict
				}
			}
			assessErr = tx.Transaction(func(inner *repository.PolicyRepo) error {
				return w.publishOfficial(inner, head, decision.Rule, lib, *current.CheckedAt, end)
			})
			if assessErr == nil {
				return finishIntake(tx, row, "published")
			}
			if _, ok := w.DatabaseError(assessErr).(*ai.Error); !ok {
				return assessErr
			}
		default:
			assessErr = ai.ErrBadRequest
		}
	}
	if target.PolicyID != 0 && (errors.Is(assessErr, ai.ErrRateLimited) || errors.Is(assessErr, ai.ErrDisabled)) {
		run.CandidateID, run.CandidateVersion, run.CandidateRevision = target.PolicyID, target.Version, target.DraftRevision
	}
	Retry(&run.PolicyRun, assessErr, end)
	return tx.SaveIntake(&run)
}
