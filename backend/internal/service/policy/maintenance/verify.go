//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  已发布政策的维护领取、人工复核、在途重验和提交
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// policyTask 记录单条已锁定政策的发布头、版本与材料，供模型返回后复验。
type policyTask[C Settings] struct {
	// head 是发布头的当前版本和草稿状态。
	head model.Policy
	// p 保存本次复核的版本与维护进度。
	p repository.KnowledgePolicy
	// cfg 在领取时锁定，评估期间保持不变。
	cfg C
	// lib 持有本次引用及其所有上级目录。
	lib Library
	// check 依据锁定材料核对原引文和有效期。
	check Check
	// lease 只记录本次成功领取的令牌，不沿用读取到的旧租约。
	lease string
	// manualReason 仅来自带有本次原件凭证的人工确认。
	manualReason string
}

// loadPolicyTask 在发布锁内读取版本与全部依据，避免复核已暂停、已取代或失效的记录。
func (w Workflow[C]) loadPolicyTask(r *repository.PolicyRepo, id, version uint64, now time.Time) (task policyTask[C], err error) {
	head, err := r.Get(id, true)
	if err != nil {
		return task, err
	}
	return w.taskForHead(r, head, version, now)
}

// taskForHead 先按原件顺序锁来源，再锁维护进度，与采集事务的写入顺序一致。
// 如果锁等待期间提交了原文变化，必须读到最新的阻断状态及已撤销的租约。
func (w Workflow[C]) taskForHead(r *repository.PolicyRepo, head model.Policy, version uint64, now time.Time) (task policyTask[C], err error) {
	if head.State != "published" || head.Draft != nil {
		return task, ai.ErrConflict
	}
	urls, err := r.VersionSourceURLs(head.ID, version)
	if err != nil {
		return task, err
	}
	if urls == nil {
		// 缺少原件时仍由核验流程记录异常。nil 在库查询里表示全部来源。
		urls = []string{}
	}
	for i, raw := range urls {
		urls[i] = policyfetch.ResourceURL(raw)
	}
	cfg, lib, err := w.Library(r, now, urls)
	if err != nil {
		return task, err
	}
	p, err := r.LockedKnowledgeVersion(head.ID, version)
	if err != nil {
		return task, err
	}
	if p.Paused || p.Replaced || p.ValidUntil != "" && p.ValidUntil <= evidence.Day(now) {
		return task, ai.ErrConflict
	}
	return policyTask[C]{
		head:  head,
		p:     p,
		cfg:   cfg,
		lib:   lib,
		check: lib.Check(p),
	}, nil
}

// Verify 在批量人工复核共用的事务内复验令牌，只允许续核当前已发布版本。
func (w Workflow[C]) Verify(r *repository.PolicyRepo, uid uint64, key dto.PolicyVerifyKey, now time.Time) error {
	task, err := w.loadPolicyTask(r, key.PolicyID, key.Version, now)
	if err != nil {
		return err
	}
	if !task.check.Item.Eligible || key != task.check.Item.PolicyVerifyKey || task.p.CurrentVersion != key.Version {
		return ai.ErrConflict
	}
	return w.refresh(r, task, uid, now)
}

// unchangedSince 核对发布头、材料内容、目录修订和待处理数量，拒绝在途失效的评估。
func (t policyTask[C]) unchangedSince(old policyTask[C]) bool {
	if t.p.DraftRevision != old.p.DraftRevision || t.p.CurrentVersion != old.p.CurrentVersion || !t.check.Complete || t.check.Fingerprint != old.check.Fingerprint || len(t.lib.ByID) != len(old.lib.ByID) {
		return false
	}
	for id, row := range t.lib.ByID {
		if prev := old.lib.ByID[id]; prev == nil || prev.Revision != row.Revision || t.lib.Pending[id] != old.lib.Pending[id] {
			return false
		}
	}
	return true
}

// record 将核验操作记入当前政策版本的审计记录。
func (t policyTask[C]) record(r *repository.PolicyRepo, uid uint64, action, reason string, now time.Time) error {
	return r.Record(&model.PolicyEvent{
		PolicyID:      t.p.PolicyID,
		Version:       t.p.Version,
		DraftRevision: t.p.DraftRevision,
		ActorID:       uid,
		EventAt:       now,
		Action:        action,
		Reason:        reason,
	})
}

// saveState 在首次阻断时同时写入审计记录。
func (t policyTask[C]) saveState(r *repository.PolicyRepo, m model.PolicyMaintenance, now time.Time) error {
	if err := r.SaveMaintenance(&m); err != nil {
		return err
	}
	if !t.p.Blocked && m.Blocked {
		return t.record(r, 0, "auto_block", m.Reason, now)
	}
	return nil
}

// refresh 对保持原结论的版本续核，不重建政策版本。
func (w Workflow[C]) refresh(r *repository.PolicyRepo, t policyTask[C], uid uint64, now time.Time) error {
	d := t.p.Snapshot
	evidenceDates(&d, t.check.Checked, t.lib)
	if err := evidence.Validate(&d, true, evidence.Day(now)); err != nil {
		return err
	}
	for _, src := range d.Sources {
		row := t.lib.ByURL[policyfetch.ResourceURL(src.URL)]
		if !t.lib.Usable(row) {
			return ai.ErrConflict
		}
		if status, _ := evidence.SourceExcerpt(row.Material, src); status != "ok" {
			return ai.ErrConflict
		}
	}
	m := t.p.Maintenance
	if uid == 0 && !m.Blocked && m.Fingerprint == t.check.Fingerprint && m.CheckedOn == d.CheckedAt && m.ReviewDueAt == d.ReviewDueAt {
		m.PolicyRun = model.PolicyRun{
			Status:        "normal",
			NextAttemptAt: NextAttempt(now, 24*time.Hour),
		}
		return r.SaveMaintenance(&m)
	}
	if err := w.confirmOfficialSources(r, t.lib, d.Sources, now); err != nil {
		return err
	}
	m = maintenanceSuccess(m, d, t.check.Fingerprint, uid, now)
	if err := r.SaveMaintenance(&m); err != nil {
		return err
	}
	if err := r.RefreshDue(t.p.PolicyID, t.p.Version, d.ReviewDueAt); err != nil {
		return err
	}
	if uid != 0 {
		if t.manualReason != "" {
			return t.record(r, uid, "verify", t.manualReason, now)
		}
		return t.record(r, uid, "verify", "人工核对所有引用，结论保持不变", now)
	}
	if t.p.Blocked && !t.check.NeedsAssessment && t.check.Changed {
		return t.record(r, 0, "auto_verify", "已排除页面装饰变化，正文与本版本上次核验的全部依据一致，引文有效，恢复引用", now)
	}
	return t.record(r, 0, "auto_verify", "官方材料已核对，原有结论及适用期保持不变", now)
}

// confirmOfficialSources 在同一事务确认基线并写入来源检查记录。
func (w Workflow[C]) confirmOfficialSources(r *repository.PolicyRepo, lib Library, refs []policy.Source, now time.Time) error {
	for _, src := range refs {
		row := lib.ByURL[policyfetch.ResourceURL(src.URL)]
		if !lib.Usable(row) {
			return ai.ErrConflict
		}
		if source.Confirmed(*row) {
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
			return ai.ErrConflict
		}
		if err := r.FollowDiscoveryConfirmation(row.ID, row.Revision); err != nil {
			return err
		}
		if err = r.RecordSourceCheck(&model.PolicySourceCheck{
			SourceID:  row.ID,
			Status:    "confirmed",
			CheckedAt: now,
			Digest:    row.Digest,
		}); err != nil {
			return err
		}
	}
	return nil
}

// MaintainOne 在事务内领取任务或本地续核，只有需要重新判断事实时才调用模型。
func (w Workflow[C]) MaintainOne(ctx context.Context, now time.Time, assess Assess) error {
	r := w.Request(ctx)
	key, err := r.NextMaintenance(now, evidence.Day(now))
	if err != nil || key.PolicyID == 0 {
		return err
	}
	var task policyTask[C]
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
		if err := tx.LockRelease(); err != nil {
			return err
		}
		var err error
		task, err = w.loadPolicyTask(tx, key.PolicyID, key.Version, now)
		if err != nil {
			return err
		}
		return w.claimMaintenance(tx, &task, now)
	})
	if err != nil || task.lease == "" {
		return err
	}
	// 模型请求必须在发布锁外执行。评估期间被撤销的授权与租约在提交前重新检查。
	decision, assessErr := assess(ctx, task.cfg.Automation(), &task.p.Snapshot, task.check.Material, evidence.Day(now))
	end := maxPolicyTime(now)
	return r.Transaction(func(tx *repository.PolicyRepo) error {
		return w.commitMaintenance(tx, task, now, end, decision, assessErr)
	})
}

// claimMaintenance 根据锁定的原件和上次进度执行本地核验、写入等待状态或领取租约。
func (w Workflow[C]) claimMaintenance(tx *repository.PolicyRepo, task *policyTask[C], now time.Time) error {
	authorization := task.cfg.Automation()
	if !authorization.Enabled {
		return nil
	}
	p, c := task.p, task.check
	m := p.Maintenance
	if m.NextAttemptAt != nil && m.NextAttemptAt.After(now) {
		return nil
	}
	if !c.Complete {
		if m.Status == "transition" && p.Version != p.CurrentVersion && !m.Blocked {
			m.NextAttemptAt = NextAttempt(now, 6*time.Hour)
			return tx.SaveMaintenance(&m)
		}
		m.Status, m.Reason = c.Item.Status, c.Item.Reason
		m.NextAttemptAt, m.LeaseToken = NextAttempt(now, 6*time.Hour), ""
		m.Blocked = m.Blocked || c.Changed && len(c.Material) == len(p.Snapshot.Sources)
		return task.saveState(tx, m, now)
	}
	// 后继尚未生效时，已独立确认的同一份变更无需为旧版再次付费。
	// 旧版短引仍在时按正常流程复核；若原文已整份替换，不凭空延长旧证据。
	if p.Version != p.CurrentVersion && m.Fingerprint == c.Fingerprint && m.Status == "transition" && !m.Blocked && c.NeedsAssessment {
		m.NextAttemptAt = NextAttempt(now, 24*time.Hour)
		return tx.SaveMaintenance(&m)
	}
	if !c.NeedsAssessment {
		err := w.refresh(tx, *task, 0, now)
		if _, bad := err.(*ai.Error); !bad {
			return err
		}
		m.Status, m.Reason = "attention", "原有政策记录与当前证据不一致"
		m.NextAttemptAt = NextAttempt(now, 24*time.Hour)
		return task.saveState(tx, m, now)
	}
	m.Blocked = m.Blocked || c.Changed || c.MissingQuote
	if Claim(&m.PolicyRun, c.Fingerprint, authorization.ModelDailyLimit, now) {
		task.lease = m.LeaseToken
	}
	return task.saveState(tx, m, now)
}

// commitMaintenance 重读发布头和材料，当前任务仍有效时分开处理业务失败与数据库错误。
func (w Workflow[C]) commitMaintenance(tx *repository.PolicyRepo, task policyTask[C], now, end time.Time, decision Decision, assessErr error) error {
	if err := tx.LockRelease(); err != nil {
		return err
	}
	current, err := w.loadPolicyTask(tx, task.p.PolicyID, task.p.Version, end)
	if err != nil {
		return err
	}
	m := current.p.Maintenance
	if !current.cfg.Automation().Allows(task.cfg.Automation()) || m.LeaseToken != task.lease || m.NextAttemptAt == nil || !m.NextAttemptAt.After(end) || !current.unchangedSince(task) || evidence.Day(end) != evidence.Day(now) {
		return ai.ErrConflict
	}
	if assessErr == nil {
		assessErr = w.applyMaintenance(tx, current, decision, end)
		if assessErr == nil {
			return nil
		}
		if _, ok := assessErr.(*ai.Error); !ok {
			return assessErr
		}
	}
	Retry(&m.PolicyRun, assessErr, end)
	return current.saveState(tx, m, end)
}

// applyMaintenance 在保存点内续核或发布后继版本，业务失败可回滚后单独记录重试。
func (w Workflow[C]) applyMaintenance(tx *repository.PolicyRepo, current policyTask[C], decision Decision, end time.Time) error {
	// 模型即使将核验日期或示例改写标记为更新，也不能凭此制造新版本。
	if decision.Action == "update" && sameOfficialFacts(current.p.Snapshot, decision.Rule) {
		decision.Action = "unchanged"
	}
	switch decision.Action {
	case "retire":
		return tx.Transaction(func(inner *repository.PolicyRepo) error {
			return current.retire(inner, decision.Rule, end)
		})
	case "unchanged":
		return tx.Transaction(func(inner *repository.PolicyRepo) error { return w.refresh(inner, current, 0, end) })
	case "update":
		if current.p.CurrentVersion != current.p.Version || decision.Rule.Scope != current.p.Snapshot.Scope || decision.Rule.ValidFrom < current.p.ValidFrom {
			return ai.ErrConflict
		}
		return tx.Transaction(func(inner *repository.PolicyRepo) error {
			if err := w.publishOfficial(inner, current.head, decision.Rule, current.lib, current.check.Checked, end); err != nil {
				return err
			}
			// 已验证的替代只从新起日接管；旧版保留原来的核验日期与生效区间。
			m := current.p.Maintenance
			m.Blocked = false
			m.Fingerprint = current.check.Fingerprint
			m.PolicyRun = model.PolicyRun{
				Status:        "transition",
				NextAttemptAt: NextAttempt(end, 24*time.Hour),
			}
			return inner.SaveMaintenance(&m)
		})
	default:
		return ai.ErrBadRequest
	}
}

// maxPolicyTime 采用模型返回后的时间，防止回拨时产生早于领取的提交时间。
func maxPolicyTime(start time.Time) time.Time {
	if end := time.Now(); end.After(start) {
		return end
	}
	return start
}
