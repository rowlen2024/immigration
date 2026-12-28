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
	"slices"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// sourceForIntake 锁定公告、任务和上级栏目，复查授权与采集有效期。
func (cfg Authorization) sourceForIntake(r *repository.PolicyRepo, id uint64, now time.Time) (model.PolicySource, model.PolicyIntake, uint64, error) {
	row, err := r.LockedSource(id)
	var run model.PolicyIntake
	if err != nil {
		return row, run, 0, err
	}
	if row.Directory || !row.Enabled {
		return row, run, 0, ai.ErrConflict
	}
	run, err = r.Intake(id)
	if err != nil {
		return row, run, 0, err
	}
	if !row.Intake && (row.ParentID != 0 || run.QueuedRevision == 0 || run.QueuedRevision != row.Revision || run.AttemptDigest != row.Digest) {
		return row, run, 0, ai.ErrConflict
	}
	var parentRevision uint64
	if row.ParentID != 0 {
		parent, err := r.LockedSource(row.ParentID)
		if err != nil {
			return row, run, 0, err
		}
		if !parent.Enabled || !parent.Directory || !parent.DirectoryChecked || !cfg.TrustedURL(parent.URL) || !source.RecentForMaintenance(parent, now) {
			return row, run, 0, ai.ErrDisabled
		}
		parentRevision = parent.Revision
	}
	if !cfg.TrustedURL(row.URL) || !source.RecentForMaintenance(row, now) || row.Material == "" || row.Digest == "" {
		return row, run, 0, ai.ErrDisabled
	}
	return row, run, parentRevision, nil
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
	if p.Paused || head.Draft != nil || head.State != "published" {
		return empty, ai.ErrConflict
	}
	if !sameStatement(p.Snapshot, d) && (p.Snapshot.Scope != d.Scope || d.ValidFrom <= p.ValidFrom) {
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
	// 上级栏目在评估期间撤销后又恢复，也需要重新领取。
	parentRevision uint64
	// target 在存在可能被替代的政策时保存该版本。
	target repository.KnowledgePolicy
	// lease 标识本次领取，未取得时不得调用模型。
	lease string
	work  discoveryWork
	known []repository.KnowledgePolicy
	ready []intakeResult
}

type intakeResult struct {
	decision Decision
	target   repository.KnowledgePolicy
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
	assessErr := task.evaluate(ctx, r, evidence.Day(now), assess)
	end := maxPolicyTime(now)
	return r.Transaction(func(tx *repository.PolicyRepo) error {
		return w.commitIntake(tx, task, now, end, assessErr)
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
	row, run, parentRevision, err := access.sourceForIntake(tx, id, now)
	if errors.Is(err, ai.ErrDisabled) {
		// 失去来源授权后，不把旧候选带入下一次采集。
		run = model.PolicyIntake{
			SourceID:       id,
			QueuedRevision: run.QueuedRevision,
			PolicyRun: model.PolicyRun{
				AttemptDigest: row.Digest,
				Status:        "retrying",
				Reason:        "等待核准来源和栏目取得完整原文",
				NextAttemptAt: NextAttempt(now, 6*time.Hour),
			},
		}
		return tx.SaveIntake(&run)
	}
	if err != nil {
		return err
	}
	if run.AttemptDigest == row.Digest && (run.NextAttemptAt == nil && run.Status != "waiting" || run.NextAttemptAt != nil && run.NextAttemptAt.After(now)) {
		return nil
	}
	task.known, err = tx.DiscoveryPolicies(row.URL, evidence.Day(now))
	if err != nil {
		return err
	}
	if run.AttemptDigest == row.Digest && run.DiscoveryQueue != nil {
		task.work.restore(run.DiscoveryQueue, access.Revision)
	}
	if run.AttemptDigest != row.Digest || run.DiscoveryQueue != nil && len(task.work.pending) == 0 {
		run.DiscoveryQueue = nil
		run.CandidateID, run.CandidateVersion, run.CandidateRevision = 0, 0, 0
	}
	// 仅缓存匹配的已发布版本号。跨日恢复仍须对新公告重新提取、独立核对明确替代条款。
	// 暂停模型时可保留同一文件的候选；材料变化仍须先清除旧候选。
	if run.CandidateID != 0 && access.ModelDailyLimit > 0 {
		prior, loadErr := tx.KnowledgeVersion(run.CandidateID, run.CandidateVersion)
		if loadErr != nil && !errors.Is(loadErr, gorm.ErrRecordNotFound) {
			return loadErr
		}
		if loadErr == nil && !prior.Paused && prior.State == "published" && prior.Version == prior.CurrentVersion && prior.DraftRevision == run.CandidateRevision {
			task.target = prior
		}
		run.CandidateID, run.CandidateVersion, run.CandidateRevision = 0, 0, 0
	}
	if Claim(&run.PolicyRun, row.Digest, access.ModelDailyLimit, now) {
		task.cfg, task.row, task.lease = cfg, row, run.LeaseToken
		task.parentRevision = parentRevision
	}
	return tx.SaveIntake(&run)
}

// evaluate 分别核验每个候选。若跨日额度用尽，已核准的独立事项可提交，其余从当前项续核。
func (task *intakeTask[C]) evaluate(ctx context.Context, r *repository.PolicyRepo, today string, assess Assess) error {
	materials := []Material{{URL: task.row.URL, Title: task.row.Title, Text: policyfetch.PolicyText(task.row.Material)}}
	if err := task.work.link(task.known, task.row.URL); err != nil {
		return err
	}
	for {
		decision, err := task.assessNext(ctx, r, materials, today, assess)
		if err != nil {
			return err
		}
		task.ready = append(task.ready, intakeResult{decision: decision, target: task.target})
		task.target = repository.KnowledgePolicy{}
		if len(task.work.pending) <= 1 {
			task.work.pending = nil
			return nil
		}
		task.work.pending = task.work.pending[1:]
	}
}

func (task *intakeTask[C]) assessNext(ctx context.Context, r *repository.PolicyRepo, materials []Material, today string, assess Assess) (Decision, error) {
	cfg := task.cfg.Automation()
	if task.target.PolicyID == 0 {
		cfg.discovery = &task.work
		d, err := assess(ctx, cfg, nil, materials, today)
		if err != nil {
			return Decision{}, err
		}
		if d.Action == "irrelevant" {
			if len(task.known) > 0 {
				d.Action = "linked"
			}
			return d, nil
		}
		if d.Action != "create" || len(d.Rule.Sources) != 1 || policyfetch.ResourceURL(d.Rule.Sources[0].URL) != task.row.URL {
			return Decision{}, errEvidence
		}
		for _, prior := range task.known {
			if sameMatter(prior.Snapshot, d.Rule) {
				return Decision{Action: "linked"}, nil
			}
		}
		task.target, err = replacementCandidate(r, d.Rule)
		if err != nil {
			return Decision{}, err
		}
		if task.target.PolicyID == 0 {
			return d, nil
		}
		if sameStatement(task.target.Snapshot, d.Rule) {
			d.Action = "linked"
			return d, nil
		}
	}
	// 跨文件须重新提取、核对替代关系。严禁由新文件的普通提取结果直接更新旧版本。
	next, err := assess(ctx, task.cfg.Automation(), &task.target.Snapshot, materials, today)
	if err != nil {
		return Decision{}, err
	}
	if next.Action != "update" || next.Rule.Scope != task.target.Snapshot.Scope || next.Rule.ValidFrom <= task.target.ValidFrom || len(next.Rule.Sources) != 1 || policyfetch.ResourceURL(next.Rule.Sources[0].URL) != task.row.URL {
		return Decision{}, ai.ErrConflict
	}
	return next, nil
}

// commitIntake 在同一个发布锁下重新核准原件、既有事项、草稿和冲突。
func (w Workflow[C]) commitIntake(tx *repository.PolicyRepo, task intakeTask[C], now, end time.Time, assessErr error) error {
	row := task.row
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
	current, run, parentRevision, err := access.sourceForIntake(tx, row.ID, end)
	if err != nil {
		return err
	}
	if row.Revision != current.Revision || current.Digest != row.Digest || parentRevision != task.parentRevision ||
		run.LeaseToken != task.lease || run.NextAttemptAt == nil || !run.NextAttemptAt.After(end) || evidence.Day(now) != evidence.Day(end) {
		return ai.ErrConflict
	}
	latest, err := tx.DiscoveryPolicies(row.URL, evidence.Day(end))
	if err != nil {
		return err
	}
	if !slices.EqualFunc(task.known, latest, func(a, b repository.KnowledgePolicy) bool {
		return a.PolicyID == b.PolicyID && a.Version == b.Version && a.DraftRevision == b.DraftRevision
	}) {
		return ai.ErrConflict
	}

	// 模型授权或版本已失效时整批重做。仅额度不足允许提交本批已独立核准的部分。
	resume := errors.Is(assessErr, ai.ErrRateLimited) || errors.Is(assessErr, ai.ErrDisabled) && len(task.ready) == 0
	if assessErr == nil || resume && len(task.ready) > 0 {
		var state string
		err = tx.Transaction(func(inner *repository.PolicyRepo) error {
			lib := w.NewSource(active, &current, end)
			var applyErr error
			state, applyErr = w.applyIntake(inner, lib, task.ready, &current, end)
			return applyErr
		})
		if err != nil {
			if _, ok := w.DatabaseError(err).(*ai.Error); !ok {
				return err
			}
			assessErr = err
			resume = false
		} else if assessErr == nil {
			return finishIntake(tx, current, state)
		}
	}
	run.DiscoveryQueue = nil
	if resume {
		if task.target.PolicyID != 0 {
			run.CandidateID, run.CandidateVersion, run.CandidateRevision = task.target.PolicyID, task.target.Version, task.target.DraftRevision
		}
		run.DiscoveryQueue, err = task.work.checkpoint(access.Revision)
		if err != nil {
			return err
		}
		if !current.Intake {
			run.QueuedRevision = current.Revision
		}
	}
	Retry(&run.PolicyRun, assessErr, end)
	return tx.SaveIntake(&run)
}

func (w Workflow[C]) applyIntake(tx *repository.PolicyRepo, lib Library, results []intakeResult, current *model.PolicySource, end time.Time) (string, error) {
	state := "linked"
	var drafts []model.Policy
	for _, result := range results {
		d, target := result.decision, result.target
		switch d.Action {
		case "linked":
			if target.PolicyID != 0 {
				latest, err := replacementCandidate(tx, d.Rule)
				if err != nil {
					return "", err
				}
				if latest.PolicyID != target.PolicyID || latest.Version != target.Version || latest.DraftRevision != target.DraftRevision {
					return "", ai.ErrConflict
				}
			}
			continue
		case "irrelevant":
			if err := w.confirmOfficialSources(tx, lib, []policy.Source{{URL: current.URL}}, end); err != nil {
				return "", err
			}
			state = "irrelevant"
		case "create", "update":
			if drafts == nil {
				var err error
				drafts, err = tx.DiscoveryDrafts()
				if err != nil {
					return "", err
				}
			}
			for _, draft := range drafts {
				if draft.Draft != nil && sameMatter(*draft.Draft, d.Rule) {
					return "", ai.ErrConflict
				}
			}
			var head model.Policy
			if target.PolicyID != 0 {
				var err error
				head, err = tx.Get(target.PolicyID, true)
				if err != nil {
					return "", err
				}
				latest, err := replacementCandidate(tx, d.Rule)
				if err != nil {
					return "", err
				}
				if latest.PolicyID != target.PolicyID || head.DraftRevision != target.DraftRevision || head.CurrentVersion != target.Version {
					return "", ai.ErrConflict
				}
			}
			if err := w.publishOfficial(tx, head, d.Rule, lib, *current.CheckedAt, end); err != nil {
				return "", err
			}
			state = "published"
		default:
			return "", ai.ErrBadRequest
		}
	}
	return state, nil
}
