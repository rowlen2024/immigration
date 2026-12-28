package policy

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

const reanalysisGap = 5 * time.Minute

// reanalysisHint 列表和提交共用相同的授权、快照和重复任务检查。
func (cfg policySettings) reanalysisHint(row, parent model.PolicySource, run model.PolicyRun, requested bool, now time.Time) string {
	switch {
	case row.Directory:
		return "栏目用于发现链接，请选择具体文件"
	case !row.Enabled || !cfg.trustedURL(row.URL):
		return "请先核准并启用此来源"
	case !cfg.autoEnabled() || cfg.ModelDailyLimit < 2:
		return "请先开启监测和自动维护，模型日额度至少为 2 次"
	case row.ParentID != 0 && (!row.Intake || !parent.Enabled || !parent.Directory || !parent.DirectoryChecked || !cfg.trustedURL(parent.URL) || !source.RecentForMaintenance(parent, now)):
		return "请先检查上级栏目和子文件的入库授权"
	case row.Digest == "" || !source.Recent(row, now):
		return "请先完成一次有效的来源检查"
	case run.AttemptDigest == row.Digest && run.Status == "waiting" && (run.LeaseToken == "" || run.NextAttemptAt != nil && run.NextAttemptAt.After(now)):
		return "当前材料已排队或正在分析"
	case requested:
		return "同一来源两次重新分析需间隔 5 分钟"
	}
	return ""
}

// ReanalyzeSource 只重新分析选中的成功快照，不触发网络采集或修改长期授权。
func (s *Service) ReanalyzeSource(ctx context.Context, uid, id, revision uint64) error {
	if uid == 0 || id == 0 || revision == 0 {
		return ai.ErrBadRequest
	}
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		cfg, err := loadPolicySettings(r, true)
		if err != nil {
			return err
		}
		row, err := r.LockedSource(id)
		if err != nil {
			return err
		}
		if row.Revision != revision || row.Material == "" {
			return ai.ErrConflict
		}
		run, err := r.Intake(id)
		if err != nil {
			return err
		}
		var parent model.PolicySource
		if row.ParentID != 0 {
			parent, err = r.LockedSource(row.ParentID)
			if err != nil {
				return err
			}
		}
		now := time.Now()
		requested, err := r.ReanalysisRequests([]uint64{id}, now.Add(-reanalysisGap))
		if err != nil {
			return err
		}
		progress := run.PolicyRun
		if !row.Intake && run.QueuedRevision != revision {
			progress = model.PolicyRun{}
		}
		if hint := cfg.reanalysisHint(row, parent, progress, requested[id], now); hint != "" {
			return evidence.Invalid(hint)
		}
		row.Revision++
		ok, err := r.UpdateSource(&row)
		if err != nil {
			return err
		}
		if !ok {
			return ai.ErrConflict
		}
		if err = r.QueueDiscovery(row.ID); err != nil {
			return err
		}
		return r.RecordSourceCheck(&model.PolicySourceCheck{
			SourceID: id, ActorID: uid, CheckedAt: now, Status: "reanalyze", Digest: row.Digest,
		})
	}))
}
