package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

type officialAssessor func(context.Context, policySettings, *policy.Rule, []officialMaterial, string) (officialDecision, error)

// 模型调用期间不持有数据库锁。再次请求和提交前核对任务领取时的配置，
// 即使管理员先关闭再开启，也不能继续使用旧授权。
func (cfg policySettings) sameAutomationAs(start policySettings) bool {
	return cfg.autoEnabled() && cfg.Revision == start.Revision && cfg.ModelDailyLimit == start.ModelDailyLimit
}

type policyTask struct {
	head  model.Policy
	p     repository.KnowledgePolicy
	lib   policyLibrary
	check knowledgeCheck
}

func loadPolicyTask(r *repository.PolicyRepo, id, version uint64, now time.Time) (task policyTask, err error) {
	head, err := r.Get(id, true)
	if err != nil {
		return task, err
	}
	if head.State != "published" || head.Draft != nil {
		return task, aiConflict
	}
	p, err := r.KnowledgeVersion(id, version)
	if err != nil {
		return task, err
	}
	if p.Paused || p.Replaced || p.ValidUntil != "" && p.ValidUntil <= policyDay(now) {
		return task, aiConflict
	}
	var urls []string
	for _, src := range p.Snapshot.Sources {
		urls = append(urls, policyResourceURL(src.URL))
	}
	lib, err := readPolicyLibrary(r, now, true, urls)
	if err != nil {
		return task, err
	}
	return policyTask{head, p, lib, lib.check(p)}, nil
}

// 保留执行租约到独立核对完成。宕机后到时可再次领取；同份材料连续失败三次后
// 等待新的输入或管理操作。预算与服务暂停不消耗内容验证重试次数。
func runAfter(now time.Time, d time.Duration) *time.Time { t := now.Add(d); return &t }

func (cfg policySettings) startOfficialRun(run *model.PolicyRun, digest string, now time.Time) bool {
	if run.AttemptDigest != digest {
		*run = model.PolicyRun{AttemptDigest: digest}
	}
	if run.Attempts >= 3 {
		if run.Status != "attention" {
			run.Status, run.Reason = "attention", "相同材料多次无法核实，等待来源更新或人工处理"
		}
		run.NextAttemptAt = runAfter(now, 7*24*time.Hour)
		return false
	}
	if cfg.ModelDailyLimit == 0 {
		retryOfficial(run, aiDisabled, now)
		return false
	}
	token := uuid.New()
	run.LeaseToken = fmt.Sprintf("%x", token[:])
	run.Status, run.Reason = "waiting", "系统正在提取并独立核对官方原文"
	run.NextAttemptAt = runAfter(now, 15*time.Minute)
	return true
}

func retryOfficial(run *model.PolicyRun, err error, now time.Time) {
	run.LeaseToken = ""
	run.Status, run.Reason = "retrying", "尚未从原文确认适用范围、条件或证据，系统将重试"
	switch {
	case errors.Is(err, aiDisabled):
		run.Reason = "自动模型未启用或配置不可用，将自动重新检查"
		run.NextAttemptAt = runAfter(now, 6*time.Hour)
	case errors.Is(err, aiRateLimited):
		run.Reason = "模型调用额度暂不可用，将错峰重试"
		run.NextAttemptAt = runAfter(now, time.Hour)
	default:
		run.Attempts++
		run.NextAttemptAt = runAfter(now, time.Duration(run.Attempts)*24*time.Hour)
		if run.Attempts >= 3 || errors.Is(err, aiConflict) {
			run.Attempts = 3
			run.Status, run.Reason = "attention", "多次无法核实官方依据，请检查原文、时点与适用范围"
			if errors.Is(err, aiConflict) {
				run.Reason = "与现有资料冲突，无法确定替代关系"
			}
			run.NextAttemptAt = runAfter(now, 7*24*time.Hour)
		}
	}
}

func (t policyTask) unchangedSince(old policyTask) bool {
	if t.p.DraftRevision != old.p.DraftRevision || t.p.CurrentVersion != old.p.CurrentVersion || !t.check.complete || t.check.fingerprint != old.check.fingerprint || len(t.lib.byID) != len(old.lib.byID) {
		return false
	}
	for id, row := range t.lib.byID {
		if prev := old.lib.byID[id]; prev == nil || prev.Revision != row.Revision || t.lib.pending[id] != old.lib.pending[id] {
			return false
		}
	}
	return true
}

func (t policyTask) record(r *repository.PolicyRepo, uid uint64, action, reason string, now time.Time) error {
	return r.Record(&model.PolicyEvent{PolicyID: t.p.PolicyID, Version: t.p.Version, DraftRevision: t.p.DraftRevision, ActorID: uid, EventAt: now, Action: action, Reason: reason})
}

func (t policyTask) saveState(r *repository.PolicyRepo, m model.PolicyMaintenance, now time.Time) error {
	if err := r.SaveMaintenance(&m); err != nil {
		return err
	}
	if !t.p.Blocked && m.Blocked {
		return t.record(r, 0, "auto_block", m.Reason, now)
	}
	return nil
}

// 自动核验仅以成功取得的最早一份材料为时限起点。不得通过重复扫描同一快照延长时限。
func evidenceDates(rule *policy.Rule, checked time.Time, lib policyLibrary) {
	rule.CheckedAt, rule.ReviewDueAt = policyDay(checked), policyWindow(checked, 30)
	// 复核日为排他的自然日。月检来源保留预定采集当天，避免午夜先到期再等待错峰。
	for _, src := range rule.Sources {
		row := lib.byURL[policyResourceURL(src.URL)]
		if row != nil && row.CheckedAt != nil && row.CheckedAt.Equal(checked) && policyDay(checked.Add(policyInterval(row.IntervalHours))) == rule.ReviewDueAt {
			rule.ReviewDueAt = policyWindow(checked, 31)
			break
		}
	}
	if rule.ValidUntil != "" {
		rule.ReviewDueAt = min(rule.ReviewDueAt, rule.ValidUntil)
	}
}

func maintenanceSuccess(m model.PolicyMaintenance, d policy.Rule, fingerprint string, uid uint64, now time.Time) model.PolicyMaintenance {
	m.CheckedOn, m.ReviewDueAt, m.Fingerprint = d.CheckedAt, d.ReviewDueAt, fingerprint
	m.ActorID, m.VerifiedAt, m.Blocked = uid, &now, false
	// 来源检查会即时唤醒引用方；额外的本地复查用于恢复错过的事件，不进行网络访问。
	m.PolicyRun = model.PolicyRun{Status: "normal", NextAttemptAt: runAfter(now, 24*time.Hour)}
	return m
}

func (t policyTask) refresh(r *repository.PolicyRepo, uid uint64, now time.Time) error {
	d := t.p.Snapshot
	evidenceDates(&d, t.check.checked, t.lib)
	if err := validatePolicy(&d, true, policyDay(now)); err != nil {
		return err
	}
	for _, src := range d.Sources {
		row := t.lib.byURL[policyResourceURL(src.URL)]
		if !t.lib.usable(row) {
			return aiConflict
		}
		if status, _ := policyEvidenceExcerpt(row.Material, src); status != "ok" {
			return aiConflict
		}
	}
	m := t.p.Maintenance
	if uid == 0 && !m.Blocked && m.Fingerprint == t.check.fingerprint && m.CheckedOn == d.CheckedAt && m.ReviewDueAt == d.ReviewDueAt {
		m.PolicyRun = model.PolicyRun{Status: "normal", NextAttemptAt: runAfter(now, 24*time.Hour)}
		return r.SaveMaintenance(&m)
	}
	if err := confirmOfficialSources(r, t.lib, d.Sources, now); err != nil {
		return err
	}
	m = maintenanceSuccess(m, d, t.check.fingerprint, uid, now)
	if err := r.SaveMaintenance(&m); err != nil {
		return err
	}
	if err := r.RefreshDue(t.p.PolicyID, t.p.Version, d.ReviewDueAt); err != nil {
		return err
	}
	if uid != 0 {
		return t.record(r, uid, "verify", "人工核对所有引用，结论保持不变", now)
	}
	return t.record(r, 0, "auto_verify", "官方材料已核对，原有结论及适用期保持不变", now)
}

func confirmOfficialSources(r *repository.PolicyRepo, lib policyLibrary, refs []policy.Source, now time.Time) error {
	for _, src := range refs {
		row := lib.byURL[policyResourceURL(src.URL)]
		if !lib.usable(row) {
			return aiConflict
		}
		if sourceConfirmed(*row) {
			continue
		}
		row.ConfirmedAt, row.ConfirmedDigest, row.ConfirmedMaterial = &now, row.Digest, row.Material
		row.Difference, row.Status = "", "baseline"
		row.Revision++
		ok, err := r.UpdateSource(row, "confirmed_at", "confirmed_digest", "confirmed_material", "difference", "status")
		if err != nil {
			return err
		}
		if !ok {
			return aiConflict
		}
		if err = r.RecordSourceCheck(&model.PolicySourceCheck{SourceID: row.ID, Status: "confirmed", CheckedAt: now, Digest: row.Digest}); err != nil {
			return err
		}
	}
	return nil
}

func (s *PolicyService) maintainOne(ctx context.Context, now time.Time, assess officialAssessor) error {
	r := s.repo.ForRequest(ctx)
	key, err := r.NextMaintenance(now, policyDay(now))
	if err != nil || key.PolicyID == 0 {
		return err
	}
	var task policyTask
	var lease string
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
		if err := tx.LockRelease(); err != nil {
			return err
		}
		var err error
		task, err = loadPolicyTask(tx, key.PolicyID, key.Version, now)
		if err != nil {
			return err
		}
		if !task.lib.cfg.autoEnabled() {
			return nil
		}
		p, c := task.p, task.check
		m := p.Maintenance
		if m.NextAttemptAt != nil && m.NextAttemptAt.After(now) {
			return nil
		}
		if !c.complete {
			if m.Status == "transition" && p.Version != p.CurrentVersion && !m.Blocked {
				m.NextAttemptAt = runAfter(now, 6*time.Hour)
				return tx.SaveMaintenance(&m)
			}
			m.Status, m.Reason = c.item.Status, c.item.Reason
			m.NextAttemptAt, m.LeaseToken = runAfter(now, 6*time.Hour), ""
			m.Blocked = m.Blocked || c.changed && len(c.material) == len(p.Snapshot.Sources)
			return task.saveState(tx, m, now)
		}
		// 后继尚未生效时，已独立确认的同一份变更无需为旧版再次付费。
		// 旧版短引仍在时按正常流程复核；若原文已整份替换，不凭空延长旧证据。
		if p.Version != p.CurrentVersion && m.Fingerprint == c.fingerprint && m.Status == "transition" && !m.Blocked && c.needsAssessment {
			m.NextAttemptAt = runAfter(now, 24*time.Hour)
			return tx.SaveMaintenance(&m)
		}
		if !c.needsAssessment {
			err = task.refresh(tx, 0, now)
			if _, bad := err.(*AIError); !bad {
				return err
			}
			m.Status, m.Reason = "attention", "原有政策记录与当前证据不一致"
			m.NextAttemptAt = runAfter(now, 24*time.Hour)
			return task.saveState(tx, m, now)
		}
		m.Blocked = m.Blocked || c.changed || c.missingQuote
		if task.lib.cfg.startOfficialRun(&m.PolicyRun, c.fingerprint, now) {
			lease = m.LeaseToken
		}
		return task.saveState(tx, m, now)
	})
	if err != nil || lease == "" {
		return err
	}

	decision, assessErr := assess(ctx, task.lib.cfg, &task.p.Snapshot, task.check.material, policyDay(now))
	end := maxPolicyTime(now)
	return r.Transaction(func(tx *repository.PolicyRepo) error {
		if err := tx.LockRelease(); err != nil {
			return err
		}
		current, err := loadPolicyTask(tx, key.PolicyID, key.Version, end)
		if err != nil {
			return err
		}
		m := current.p.Maintenance
		if !current.lib.cfg.sameAutomationAs(task.lib.cfg) || m.LeaseToken != lease || !current.unchangedSince(task) || policyDay(end) != policyDay(now) {
			return aiConflict
		}
		if assessErr == nil {
			// 模型即使将核验日期或示例改写标记为更新，也不能凭此制造新版本。
			if decision.Action == "update" && sameOfficialFacts(current.p.Snapshot, decision.Rule) {
				decision.Action = "unchanged"
			}
			switch decision.Action {
			case "unchanged":
				assessErr = tx.Transaction(func(inner *repository.PolicyRepo) error { return current.refresh(inner, 0, end) })
			case "update":
				if current.p.CurrentVersion != key.Version || decision.Rule.Scope != current.p.Snapshot.Scope || decision.Rule.ValidFrom < current.p.ValidFrom {
					assessErr = aiConflict
				} else {
					assessErr = tx.Transaction(func(inner *repository.PolicyRepo) error {
						if err := publishOfficial(inner, current.head, decision.Rule, current.lib, current.check.checked, end); err != nil {
							return err
						}
						// 已验证的替代只从新起日接管；旧版保留原来的核验日期与生效区间。
						m.Blocked = false
						m.Fingerprint = current.check.fingerprint
						m.PolicyRun = model.PolicyRun{Status: "transition", NextAttemptAt: runAfter(end, 24*time.Hour)}
						return inner.SaveMaintenance(&m)
					})
				}
			default:
				assessErr = aiBadRequest
			}
			if assessErr == nil {
				return nil
			}
			if _, ok := assessErr.(*AIError); !ok {
				return assessErr
			}
		}
		retryOfficial(&m.PolicyRun, assessErr, end)
		return current.saveState(tx, m, end)
	})
}

// 后台把长串连续数字视为联系方式，自动编号只使用可检索的字母。
func officialPolicyKey(d policy.Rule) string {
	digest := sha256.Sum256([]byte(d.Sources[0].URL + "\n" + fmt.Sprintf("%q", d.Scope) + "\n" + d.ValidFrom))
	const alphabet = "abcdefghijklmnop"
	key := []byte("official-")
	for _, b := range digest[:20] {
		key = append(key, alphabet[b>>4], alphabet[b&15])
	}
	return string(key)
}

func sameOfficialFacts(a, b policy.Rule) bool {
	return a.Scope == b.Scope && a.Conclusion == b.Conclusion && a.Conditions == b.Conditions && a.Exceptions == b.Exceptions &&
		a.ValidFrom == b.ValidFrom && a.ValidUntil == b.ValidUntil && a.EffectiveOn == b.EffectiveOn && slices.Equal(a.Sources, b.Sources)
}

func maxPolicyTime(start time.Time) time.Time {
	if end := time.Now(); end.After(start) {
		return end
	}
	return start
}

// 发布始终在重新锁定原文、版本和发布头之后执行。系统身份 0 仅配合系统验证标记生效。
func publishOfficial(r *repository.PolicyRepo, head model.Policy, d policy.Rule, lib policyLibrary, checked, now time.Time) error {
	evidenceDates(&d, checked, lib)
	if err := validatePolicy(&d, true, policyDay(now)); err != nil {
		return err
	}
	if head.Draft != nil || head.ID != 0 && head.State != "published" {
		return aiConflict
	}
	for _, src := range d.Sources {
		row := lib.byURL[policyResourceURL(src.URL)]
		if !lib.usable(row) {
			return aiConflict
		}
		if status, _ := policyEvidenceExcerpt(row.Material, src); status != "ok" {
			return aiBadRequest
		}
	}
	indexed := d
	indexed.Scope = policyScopeIndex(d.Scope)
	withdrawn, err := r.WithdrawnScope(indexed)
	if err != nil {
		return err
	}
	if withdrawn {
		return aiConflict
	}
	conflicts, err := r.Conflicts(head.ID, indexed)
	if err != nil {
		return err
	}
	if len(conflicts) > 0 {
		return aiConflict
	}
	action, reason := "auto_update", "官方变更已通过提取和独立核对，发布新版本"
	if head.ID == 0 {
		action, reason = "auto_create", "新官方材料已通过提取和独立核对，首次发布"
		head.PolicyKey = officialPolicyKey(d)
	}
	prev := head.CurrentVersion
	head.DraftRevision++
	head.CurrentVersion, head.BaseVersion, head.State, head.OwnerID, head.UpdatedAt = prev+1, prev+1, "published", 0, now
	indexPolicy(&head, &d)
	if err = r.Save(&head); err != nil {
		return err
	}
	v := model.PolicyVersion{PolicyID: head.ID, Version: head.CurrentVersion, Jurisdiction: indexed.Jurisdiction, Program: indexed.Program, Topic: indexed.Topic, SubjectType: indexed.SubjectType, EventType: indexed.EventType, ValidFrom: d.ValidFrom, ValidUntil: d.ValidUntil, ReviewDueAt: d.ReviewDueAt, Snapshot: d, PublishedAt: now, Supersedes: prev, SystemVerified: true}
	if err = r.Publish(&v); err != nil {
		return err
	}
	if err = confirmOfficialSources(r, lib, d.Sources, now); err != nil {
		return err
	}
	check := lib.check(repository.KnowledgePolicy{PolicyVersion: v, State: "published"})
	m := maintenanceSuccess(model.PolicyMaintenance{PolicyID: v.PolicyID, Version: v.Version, SystemVerified: true, LastUpdateAt: &now}, d, check.fingerprint, 0, now)
	if err = r.SaveMaintenance(&m); err != nil {
		return err
	}
	return r.Record(&model.PolicyEvent{PolicyID: v.PolicyID, Version: v.Version, DraftRevision: head.DraftRevision, Action: action, Reason: reason, EventAt: now})
}
