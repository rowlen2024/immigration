package service

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/policy/source"
)

func (cfg policySettings) sourceForIntake(r *repository.PolicyRepo, id uint64, now time.Time) (model.PolicySource, model.PolicyIntake, error) {
	row, err := r.LockedSource(id)
	var run model.PolicyIntake
	if err != nil {
		return row, run, err
	}
	if !row.Intake || row.Directory || !row.Enabled {
		return row, run, aiConflict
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
		if !parent.Enabled || !parent.Directory || !parent.DirectoryChecked || !cfg.trustedURL(parent.URL) || !source.RecentForMaintenance(parent, now) {
			return row, run, aiDisabled
		}
	}
	if !cfg.trustedURL(row.URL) || !source.RecentForMaintenance(row, now) || row.Material == "" || row.Digest == "" {
		return row, run, aiDisabled
	}
	return row, run, nil
}

func finishIntake(tx *repository.PolicyRepo, row model.PolicySource, run model.PolicyIntake, state string) error {
	run = model.PolicyIntake{SourceID: row.ID, PolicyRun: model.PolicyRun{Status: state, AttemptDigest: row.Digest}}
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
	indexed.Scope = policyScopeIndex(indexed.Scope)
	keys, err := r.Conflicts(0, indexed)
	if err != nil || len(keys) == 0 {
		return empty, err
	}
	if len(keys) != 1 {
		return empty, aiConflict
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
		return empty, aiConflict
	}
	return p, nil
}

func (s *PolicyService) intakeOne(ctx context.Context, now time.Time, assess officialAssessor) error {
	r := s.repo.ForRequest(ctx)
	id, err := r.NextIntake(now)
	if err != nil || id == 0 {
		return err
	}
	var cfg policySettings
	var row model.PolicySource
	var target repository.KnowledgePolicy
	var lease string
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
		var run model.PolicyIntake
		var err error
		cfg, err = loadPolicySettings(tx, true)
		if err != nil || !cfg.autoEnabled() {
			return err
		}
		row, run, err = cfg.sourceForIntake(tx, id, now)
		if errors.Is(err, aiDisabled) {
			run.PolicyRun = model.PolicyRun{
				AttemptDigest: row.Digest,
				Status:        "retrying",
				Reason:        "等待核准来源和栏目取得完整原文",
				NextAttemptAt: maintenance.NextAttempt(now, 6*time.Hour),
			}
			return tx.SaveIntake(&run)
		}
		if err != nil {
			return err
		}
		if run.AttemptDigest == row.Digest && (run.NextAttemptAt == nil || run.NextAttemptAt.After(now)) {
			return nil
		}
		used, err := tx.SourceInUse(row.URL, policyDay(now))
		if err != nil {
			return err
		}
		if used {
			return finishIntake(tx, row, run, "linked")
		}
		// 仅缓存匹配的已发布版本号。跨日恢复仍须对新公告重新提取、独立核对明确替代条款。
		// 暂停模型时可保留同一文件的候选；材料变化仍须先清除旧候选。
		if run.CandidateID != 0 && (cfg.ModelDailyLimit > 0 || run.AttemptDigest != row.Digest) {
			if run.AttemptDigest == row.Digest {
				prior, loadErr := tx.KnowledgeVersion(run.CandidateID, run.CandidateVersion)
				if loadErr != nil && !errors.Is(loadErr, gorm.ErrRecordNotFound) {
					return loadErr
				}
				if loadErr == nil && !prior.Paused && prior.State == "published" && prior.Version == prior.CurrentVersion && prior.DraftRevision == run.CandidateRevision {
					target = prior
				}
			}
			run.CandidateID, run.CandidateVersion, run.CandidateRevision = 0, 0, 0
		}
		if maintenance.Claim(&run.PolicyRun, row.Digest, cfg.ModelDailyLimit, now) {
			lease = run.LeaseToken
		}
		return tx.SaveIntake(&run)
	})
	if err != nil || lease == "" {
		return err
	}

	materials := []officialMaterial{{URL: row.URL, Title: row.Title, Text: row.Material}}
	var decision officialDecision
	var assessErr error
	if target.PolicyID == 0 {
		decision, assessErr = assess(ctx, cfg, nil, materials, policyDay(now))
		if assessErr == nil && decision.Action == "create" {
			target, assessErr = replacementCandidate(r, decision.Rule)
		}
	}
	if assessErr == nil && target.PolicyID != 0 {
		decision, assessErr = assess(ctx, cfg, &target.Snapshot, materials, policyDay(now))
		if assessErr == nil && (decision.Action != "update" || decision.Rule.Scope != target.Snapshot.Scope || decision.Rule.ValidFrom <= target.ValidFrom) {
			assessErr = aiConflict
		}
	}
	end := maxPolicyTime(now)
	return r.Transaction(func(tx *repository.PolicyRepo) error {
		if err := tx.LockRelease(); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		active, err := loadPolicySettings(tx, true)
		if err != nil {
			return err
		}
		if !active.sameAutomationAs(cfg) {
			return aiConflict
		}
		current, run, err := active.sourceForIntake(tx, id, end)
		if err != nil {
			return err
		}
		if row.Revision != current.Revision || current.Digest != row.Digest || run.LeaseToken != lease || policyDay(now) != policyDay(end) {
			return aiConflict
		}
		used, err := tx.SourceInUse(row.URL, policyDay(end))
		if err != nil {
			return err
		}
		if used {
			return finishIntake(tx, row, run, "linked")
		}
		lib := policyLibrary{cfg: active, byURL: map[string]*model.PolicySource{row.URL: &current}, byID: map[uint64]*model.PolicySource{id: &current}, now: end}
		if assessErr == nil {
			switch {
			case decision.Action == "irrelevant" && target.PolicyID == 0:
				if err = confirmOfficialSources(tx, lib, []policy.Source{{URL: row.URL}}, end); err != nil {
					return err
				}
				return finishIntake(tx, row, run, "irrelevant")
			case decision.Action == "create" && target.PolicyID == 0 || decision.Action == "update" && target.PolicyID != 0:
				var head model.Policy
				if target.PolicyID != 0 {
					head, err = tx.Get(target.PolicyID, true)
					if err != nil {
						return err
					}
					latest, err := replacementCandidate(tx, decision.Rule)
					if err != nil || latest.PolicyID != target.PolicyID || head.DraftRevision != target.DraftRevision || head.CurrentVersion != target.Version {
						return aiConflict
					}
				}
				assessErr = tx.Transaction(func(inner *repository.PolicyRepo) error {
					return publishOfficial(inner, head, decision.Rule, lib, *current.CheckedAt, end)
				})
				if assessErr == nil {
					return finishIntake(tx, row, run, "published")
				}
				if _, ok := policyError(assessErr).(*AIError); !ok {
					return assessErr
				}
			default:
				assessErr = aiBadRequest
			}
		}
		if target.PolicyID != 0 && (errors.Is(assessErr, aiRateLimited) || errors.Is(assessErr, aiDisabled)) {
			run.CandidateID, run.CandidateVersion, run.CandidateRevision = target.PolicyID, target.Version, target.DraftRevision
		}
		maintenance.Retry(&run.PolicyRun, assessErr, end)
		return tx.SaveIntake(&run)
	})
}
