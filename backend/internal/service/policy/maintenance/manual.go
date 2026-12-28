package maintenance

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

const manualRetryReason = "管理员已安排重新核验，等待系统处理"

// confirmationToken 是当前核对内容的比对凭证，不能替代授权与提交时的事实检查。
// 所有原件及祖先栏目均参与，即便只是同一份正文再次采集也要重新确认。
func confirmationToken(p repository.KnowledgePolicy, cfg Authorization, lib Library, day string) string {
	h := sha256.New()
	fmt.Fprintf(h, "confirm/%d/%s\n", cfg.Revision, day)
	b, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	h.Write(b)
	for _, id := range slices.Sorted(maps.Keys(lib.ByID)) {
		row := lib.ByID[id]
		fmt.Fprintf(h, "\n%d/%d/%d/%s/%d", id, row.ParentID, row.Revision, row.Digest, lib.Pending[id])
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func manualUnavailable(head model.Policy, p repository.KnowledgePolicy, c Check, now time.Time) string {
	switch {
	case head.State != "published" || head.Draft != nil:
		return "请先处理草稿或审核中的修改"
	case p.Paused:
		return "请先恢复自动维护"
	case p.Version != head.CurrentVersion || evidence.Archived(p.PolicyVersion, evidence.Day(now)):
		return "历史版本不能重新核验"
	case !c.Complete || !c.Item.CanAutomate:
		return "请先处理来源、栏目或发布资料中的异常"
	case p.Maintenance.LeaseToken != "" && p.Maintenance.NextAttemptAt != nil && p.Maintenance.NextAttemptAt.After(now):
		return "系统正在核验，请稍后刷新"
	}
	return ""
}

func retryHint(r *repository.PolicyRepo, p repository.KnowledgePolicy, c Check, cfg Authorization, now time.Time) (string, error) {
	m := p.Maintenance
	switch {
	case !cfg.Enabled:
		return "自动维护未开启", nil
	case c.NeedsAssessment && cfg.ModelDailyLimit < 2:
		return "模型日额度至少需要 2 次才能复核新材料", nil
	case m.Status == "waiting" && m.LeaseToken == "" && m.NextAttemptAt == nil && m.AttemptDigest == c.Fingerprint:
		return "已安排重新核验", nil
	case !p.Blocked && c.Item.Eligible && (c.Item.Status == "normal" || c.Item.Status == "future"):
		return "当前依据已通过核验", nil
	}
	recent, err := r.RecentPolicyRetry(p.PolicyID, p.Version, now.Add(-5*time.Minute))
	if recent {
		return "同一版本两次重新核验需间隔 5 分钟", nil
	}
	return "", err
}

func confirmationHint(r *repository.PolicyRepo, p repository.KnowledgePolicy, c Check, lib Library, now time.Time) (string, error) {
	if !p.Blocked {
		return "当前版本未暂停引用", nil
	}
	if c.MissingQuote {
		return "原引文缺失或无法唯一定位，请修订政策及依据", nil
	}
	for _, row := range lib.ByID {
		if !source.Recent(*row, now) {
			return "请先重新检查已过期的原件或栏目", nil
		}
	}
	d := p.Snapshot
	evidenceDates(&d, c.Checked, lib)
	if err := evidence.Validate(&d, true, evidence.Day(now)); err != nil {
		return "原有政策资料或适用期不完整，请修订后发布", nil
	}
	d.Scope = evidence.ScopeIndex(d.Scope)
	conflicts, err := r.Conflicts(p.PolicyID, d)
	if len(conflicts) != 0 {
		return "存在同范围且适用期重叠的政策，请先处理冲突", nil
	}
	return "", err
}

// Diagnose 只判断当前发布快照可执行的操作。原批量续核的 Eligible 仍不允许阻断中的版本。
func Diagnose(r *repository.PolicyRepo, head model.Policy, p repository.KnowledgePolicy, cfg Authorization, lib Library, now time.Time) (dto.PolicyDiagnosis, error) {
	c := lib.Check(p)
	out := dto.PolicyDiagnosis{
		PolicyKnowledgeItem: c.Item,
		Snapshot:            p.Snapshot,
		Blocked:             !evidence.Approved(p.PolicyVersion),
	}
	out.Token = ""
	if p.Maintenance.Status == "waiting" && out.Status == "waiting" && p.Maintenance.Reason != "" {
		out.Reason = p.Maintenance.Reason
	}
	if why := manualUnavailable(head, p, c, now); why != "" {
		out.RetryHint, out.ConfirmHint = why, why
		return out, nil
	}
	var err error
	out.RetryHint, err = retryHint(r, p, c, cfg, now)
	if err != nil {
		return out, err
	}
	out.CanRetry = out.RetryHint == ""
	out.ConfirmHint, err = confirmationHint(r, p, c, lib, now)
	if err == nil && out.ConfirmHint == "" {
		out.Token = confirmationToken(p, cfg, lib, evidence.Day(now))
		out.CanConfirm = out.Token != ""
	}
	return out, err
}

// Manual 仅使用发布锁内重新加载的材料。重试不能清除阻断，人工确认复用
// 逐条重新定位和续核流程，既不新建内容版本，也不直接篡改历史发布快照。
func (w Workflow[C]) Manual(r *repository.PolicyRepo, uid uint64, head model.Policy, in dto.PolicyRetry, confirmation *dto.PolicyConfirmation, now time.Time) error {
	t, err := w.taskForHead(r, head, in.Version, now)
	if err != nil {
		return err
	}
	if t.p.CurrentVersion != in.Version || t.p.DraftRevision != in.Revision || manualUnavailable(t.head, t.p, t.check, now) != "" {
		return ai.ErrConflict
	}
	cfg := t.cfg.Automation()
	if confirmation != nil {
		hint, err := confirmationHint(r, t.p, t.check, t.lib, now)
		if err != nil {
			return err
		}
		if hint != "" || confirmation.Token != confirmationToken(t.p, cfg, t.lib, evidence.Day(now)) {
			return ai.ErrConflict
		}
		t.manualReason = confirmation.Reason
		return w.refresh(r, t, uid, now)
	}
	hint, err := retryHint(r, t.p, t.check, cfg, now)
	if err != nil {
		return err
	}
	if hint != "" {
		return evidence.Invalid(hint)
	}
	m := t.p.Maintenance
	m.PolicyRun = model.PolicyRun{Status: "waiting", Reason: manualRetryReason, AttemptDigest: t.check.Fingerprint}
	if err := r.SaveMaintenance(&m); err != nil {
		return err
	}
	return t.record(r, uid, "retry", manualRetryReason, now)
}
