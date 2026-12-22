//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  自动政策发布的证据时限、冲突检查与版本写入
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// 自动核验仅以成功取得的最早一份材料为时限起点。不得通过重复扫描同一快照延长时限。
func evidenceDates(rule *policy.Rule, checked time.Time, lib Library) {
	rule.CheckedAt, rule.ReviewDueAt = evidence.Day(checked), evidence.Day(checked.AddDate(0, 0, 30))
	// 复核日为排他的自然日。月检来源保留预定采集当天，避免午夜先到期再等待错峰。
	for _, src := range rule.Sources {
		row := lib.ByURL[policyfetch.ResourceURL(src.URL)]
		if row != nil && row.CheckedAt != nil && row.CheckedAt.Equal(checked) && evidence.Day(checked.Add(source.Interval(row.IntervalHours))) == rule.ReviewDueAt {
			rule.ReviewDueAt = evidence.Day(checked.AddDate(0, 0, 31))
			break
		}
	}
	if rule.ValidUntil != "" {
		rule.ReviewDueAt = min(rule.ReviewDueAt, rule.ValidUntil)
	}
}

// maintenanceSuccess 同步证据指纹与截止日，清除失败和在途状态。
func maintenanceSuccess(m model.PolicyMaintenance, d policy.Rule, fingerprint string, uid uint64, now time.Time) model.PolicyMaintenance {
	m.CheckedOn, m.ReviewDueAt, m.Fingerprint = d.CheckedAt, d.ReviewDueAt, fingerprint
	m.ActorID, m.VerifiedAt, m.Blocked = uid, &now, false
	// 来源检查会即时唤醒引用方；额外的本地复查用于恢复错过的事件，不进行网络访问。
	m.PolicyRun = model.PolicyRun{
		Status:        "normal",
		NextAttemptAt: NextAttempt(now, 24*time.Hour),
	}
	return m
}

// 后台把长串连续数字视为联系方式，自动编号只使用可检索的字母。
func officialPolicyKey(d policy.Rule) string {
	digest := sha256.Sum256([]byte(d.Sources[0].URL + "\n" + fmt.Sprintf("%q", d.Scope) + "\n" + d.ValidFrom))
	// alphabet 用十六个字母编码摘要中的半字节。
	const alphabet = "abcdefghijklmnop"
	key := []byte("official-")
	for _, b := range digest[:20] {
		key = append(key, alphabet[b>>4], alphabet[b&15])
	}
	return string(key)
}

// sameOfficialFacts 排除核验日期和示例等不影响适用结论的改写。
func sameOfficialFacts(a, b policy.Rule) bool {
	return a.Scope == b.Scope && a.Conclusion == b.Conclusion && a.Conditions == b.Conditions && a.Exceptions == b.Exceptions &&
		a.ValidFrom == b.ValidFrom && a.ValidUntil == b.ValidUntil && a.EffectiveOn == b.EffectiveOn && slices.Equal(a.Sources, b.Sources)
}

// 发布始终在重新锁定原文、版本和发布头之后执行。系统身份 0 仅配合系统验证标记生效。
func (w Workflow[C]) publishOfficial(r *repository.PolicyRepo, head model.Policy, d policy.Rule, lib Library, checked, now time.Time) error {
	evidenceDates(&d, checked, lib)
	if err := evidence.Validate(&d, true, evidence.Day(now)); err != nil {
		return err
	}
	if head.Draft != nil || head.ID != 0 && head.State != "published" {
		return ai.ErrConflict
	}
	for _, src := range d.Sources {
		row := lib.ByURL[policyfetch.ResourceURL(src.URL)]
		if !lib.Usable(row) {
			return ai.ErrConflict
		}
		if status, _ := evidence.SourceExcerpt(row.Material, src); status != "ok" {
			return ai.ErrBadRequest
		}
	}
	indexed := d
	indexed.Scope = evidence.ScopeIndex(d.Scope)
	withdrawn, err := r.WithdrawnScope(indexed)
	if err != nil {
		return err
	}
	if withdrawn {
		return ai.ErrConflict
	}
	conflicts, err := r.Conflicts(head.ID, indexed)
	if err != nil {
		return err
	}
	if len(conflicts) > 0 {
		return ai.ErrConflict
	}
	action, reason := "auto_update", "官方变更已通过提取和独立核对，发布新版本"
	if head.ID == 0 {
		action, reason = "auto_create", "新官方材料已通过提取和独立核对，首次发布"
		head.PolicyKey = officialPolicyKey(d)
	}
	prev := head.CurrentVersion
	head.DraftRevision++
	head.CurrentVersion, head.BaseVersion, head.State, head.OwnerID, head.UpdatedAt = prev+1, prev+1, "published", 0, now
	w.Index(&head, &d)
	if err = r.Save(&head); err != nil {
		return err
	}
	v := model.PolicyVersion{
		PolicyID:       head.ID,
		Version:        head.CurrentVersion,
		Jurisdiction:   indexed.Jurisdiction,
		Program:        indexed.Program,
		Topic:          indexed.Topic,
		SubjectType:    indexed.SubjectType,
		EventType:      indexed.EventType,
		ValidFrom:      d.ValidFrom,
		ValidUntil:     d.ValidUntil,
		ReviewDueAt:    d.ReviewDueAt,
		Snapshot:       d,
		PublishedAt:    now,
		Supersedes:     prev,
		SystemVerified: true,
	}
	if err = r.Publish(&v); err != nil {
		return err
	}
	if err = w.confirmOfficialSources(r, lib, d.Sources, now); err != nil {
		return err
	}
	check := lib.Check(repository.KnowledgePolicy{
		PolicyVersion: v,
		State:         "published",
	})
	m := maintenanceSuccess(model.PolicyMaintenance{
		PolicyID:       v.PolicyID,
		Version:        v.Version,
		SystemVerified: true,
		LastUpdateAt:   &now,
	}, d, check.Fingerprint, 0, now)
	if err = r.SaveMaintenance(&m); err != nil {
		return err
	}
	return r.Record(&model.PolicyEvent{
		PolicyID:      v.PolicyID,
		Version:       v.Version,
		DraftRevision: head.DraftRevision,
		Action:        action,
		Reason:        reason,
		EventAt:       now,
	})
}
