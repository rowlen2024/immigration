package policy

import (
	"context"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/knowledge"
	"mygo-immigration/backend/internal/service/policy/maintenance"
)

// Diagnosis 按当前发布版本读取同一事务内的依据、编辑状态和阻断记录。读取不领取任务。
func (s *Service) Diagnosis(ctx context.Context, id uint64) (dto.PolicyDiagnosis, error) {
	var out dto.PolicyDiagnosis
	err := s.repo.ForRequest(ctx).ReadKnowledge(func(r *repository.PolicyRepo) error {
		head, err := r.Get(id, false)
		if err != nil {
			return err
		}
		if head.CurrentVersion == 0 || head.State == "withdrawn" {
			return evidence.Invalid("该政策没有可核对的发布版本")
		}
		p, err := r.KnowledgeVersion(id, head.CurrentVersion)
		if err != nil {
			return err
		}
		cfg, err := loadPolicySettings(r, false)
		if err != nil {
			return err
		}
		urls := make([]string, 0, len(p.Snapshot.Sources))
		for _, ref := range p.Snapshot.Sources {
			urls = append(urls, policyfetch.ResourceURL(ref.URL))
		}
		now := time.Now()
		lib, err := knowledge.Read(r, cfg.knowledgeAccess(), now, false, urls)
		if err != nil {
			return err
		}
		out, err = maintenance.Diagnose(r, head, p, cfg.Automation(), lib, now)
		if err != nil || !out.Blocked {
			return err
		}
		origin, err := r.BlockStart(id, head.CurrentVersion)
		if err != nil {
			return err
		}
		if origin.ID != 0 {
			out.BlockedAt, out.BlockReason = &origin.EventAt, origin.Reason
		} else {
			out.BlockReason = "未记录首次暂停原因，请核对当前版本和依据"
		}
		return nil
	})
	return out, policyError(err)
}

func (s *Service) RetryPolicy(ctx context.Context, uid, id uint64, in dto.PolicyRetry) error {
	return s.manualPolicy(ctx, uid, id, in, nil)
}

func (s *Service) ConfirmPolicy(ctx context.Context, uid, id uint64, in dto.PolicyConfirmation) error {
	if !in.Reviewed || in.Token == "" {
		return ai.ErrBadRequest
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || !evidence.Text(in.Reason, 400) {
		return evidence.Invalid("请填写不含敏感信息的核对说明，最多 400 字")
	}
	return s.manualPolicy(ctx, uid, id, in.PolicyRetry, &in)
}

func (s *Service) manualPolicy(ctx context.Context, uid, id uint64, in dto.PolicyRetry, confirmation *dto.PolicyConfirmation) error {
	if uid == 0 || id == 0 || in.Version == 0 || in.Revision == 0 {
		return ai.ErrBadRequest
	}
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if err := r.LockRelease(); err != nil {
			return err
		}
		head, err := r.Get(id, true)
		if err != nil {
			return err
		}
		if head.CurrentVersion != in.Version || head.DraftRevision != in.Revision {
			return ai.ErrConflict
		}
		return s.maintenance.Manual(r, uid, head, in, confirmation, time.Now())
	}))
}
