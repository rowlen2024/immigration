//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策知识库的实时原文读取、核验及凭证生成
//
//  Date: 2026-12-22
//  Author: mixlinker

package knowledge

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/policy/source"
)

// Access 限定一次列表读取或原件核验可以使用的来源范围。
type Access struct {
	// PolicySettings 是同一事务读取的监测配置。
	dto.PolicySettings
	// TrustedURL 使用配置所属服务的授权规则。
	TrustedURL func(string) bool
}

// policyLibrary 将来源判定、栏目和证据核对固定在同一时刻。
type policyLibrary struct {
	// available 仅列表投影预先计算可用性，锁定核验直接使用实时原文。
	available map[uint64]bool
	// excerpts 仅列表持有按原文摘要定位的短引，核验流程重新定位。
	excerpts map[quoteKey]quoteResult
	// cfg 保存当前授权范围。
	cfg Access
	// byURL 按去除页码后的原件地址定位来源。
	byURL map[string]*model.PolicySource
	// byID 按编号追溯父栏目。
	byID map[uint64]*model.PolicySource
	// pending 记录每个栏目尚未决定的链接数。
	pending map[uint64]int
	// now 是本次证据检查的统一时刻。
	now time.Time
}

// Read 加载实时原文，维护和批量核验会锁定所需原件及祖先栏目。
func Read(r *repository.PolicyRepo, cfg Access, now time.Time, lock bool, urls []string) (maintenance.Library, error) {
	lib := policyLibrary{
		cfg:   cfg,
		byURL: map[string]*model.PolicySource{},
		byID:  map[uint64]*model.PolicySource{},
		now:   now,
	}
	rows, err := r.KnowledgeSources(lock, urls)
	if err != nil {
		return maintenance.Library{}, err
	}
	for i := range rows {
		row := &rows[i]
		lib.byURL[policyfetch.ResourceURL(row.URL)] = row
		lib.byID[row.ID] = row
	}
	var ids []uint64
	if lock || urls != nil {
		for _, row := range rows {
			id := row.ParentID
			for id != 0 && lib.byID[id] == nil {
				var parent model.PolicySource
				if lock {
					parent, err = r.LockedSource(id)
				} else {
					parent, err = r.Source(id)
				}
				if err != nil {
					return maintenance.Library{}, err
				}
				lib.byID[id] = &parent
				id = parent.ParentID
			}
		}
		for id := range lib.byID {
			ids = append(ids, id)
		}
	}
	lib.pending, err = r.PendingDirectories(lock, ids)
	return lib.maintenance(), err
}

// Single 为新公告核验建立只有当前来源的视图。
func Single(cfg Access, row *model.PolicySource, now time.Time) maintenance.Library {
	lib := policyLibrary{
		cfg:   cfg,
		byURL: map[string]*model.PolicySource{row.URL: row},
		byID:  map[uint64]*model.PolicySource{row.ID: row},
		now:   now,
	}
	return lib.maintenance()
}

// maintenance 将核验入口和已读取的来源交给维护事务。
func (lib policyLibrary) maintenance() maintenance.Library {
	return maintenance.Library{
		ByURL:   lib.byURL,
		ByID:    lib.byID,
		Pending: lib.pending,
		Usable:  lib.usable,
		Check:   lib.check,
	}
}

// usable 只允许当前授权范围内未过期的原件参与核验。
func (lib policyLibrary) usable(row *model.PolicySource) bool {
	if row == nil {
		return false
	}
	if lib.available != nil {
		return lib.available[row.ID]
	}
	return lib.sourceUsable(row, row.Material != "")
}

// sourceUsable 统一完整原文和来源字段投影的授权、时效与采集状态规则。
func (lib policyLibrary) sourceUsable(row *model.PolicySource, hasMaterial bool) bool {
	return row.Enabled && lib.cfg.MonitorEnabled && lib.cfg.TrustedURL(row.URL) && source.RecentForMaintenance(*row, lib.now) && row.Digest != "" && hasMaterial
}

// directoryReady 检查直接来源和全部祖先栏目是否检查完毕且没有待办。
func (lib policyLibrary) directoryReady(row *model.PolicySource) bool {
	if row.Directory && !row.DirectoryChecked || lib.pending[row.ID] > 0 {
		return false
	}
	// 同时检查多级栏目的祖先，损坏的环形关系一律不放行。
	for depth := 0; row.ParentID != 0; depth++ {
		row = lib.byID[row.ParentID]
		if depth >= len(lib.byID) || !lib.usable(row) || !row.Directory || !row.DirectoryChecked || lib.pending[row.ID] > 0 {
			return false
		}
	}
	return true
}

// knowledgeEvidence 使用本次核验已判定的来源可用性，栏目状态由核验流程统一处理。
func (lib policyLibrary) knowledgeEvidence(src policy.Source, row *model.PolicySource, usable bool) dto.PolicyEvidenceStatus {
	e := dto.PolicyEvidenceStatus{
		URL:     src.URL,
		Section: src.Section,
	}
	if row == nil {
		e.Status, e.Detail = "missing", "尚未登记来源"
		return e
	}
	e.SourceID = row.ID
	e.SourceTitle = row.Title
	e.Difference = row.Difference
	if usable {
		e.SourceRevision = row.Revision
	}
	switch {
	case row.Status == "failed":
		e.Status, e.Detail = "failed", row.LastError
	case !usable:
		e.Status, e.Detail = "stale", "未启用、检查中或快照已过期"
	default:
		status, excerpt := lib.locate(row, src)
		e.Excerpt = excerpt
		if status == "missing" && evidence.Text(src.Quote, 280) {
			e.Difference = strings.TrimSpace(e.Difference + "\n无法在原位置找到已审核短引：" + src.Quote)
		}
		switch {
		case row.Difference != "" || row.ConfirmedDigest != "" && row.ConfirmedDigest != row.Digest:
			e.Status, e.Detail = "changed", "原文变化尚未核对"
		case status == "missing":
			e.Status, e.Detail = "missing", "原文中未找到登记的连续引文"
		case status == "ambiguous":
			e.Status, e.Detail = "ambiguous", "短引出现多次，请补全章节和上下文"
		case !source.Confirmed(*row):
			e.Status, e.Detail = "baseline", "首次取得原文，等待系统核对"
		default:
			e.Status, e.Detail = "ok", "原文与已确认基线一致"
		}
	}
	return e
}

// check 生成统一的知识库状态和复核凭证，祖先修订只参与凭证，不影响原文指纹。
func (lib policyLibrary) check(p repository.KnowledgePolicy) maintenance.Check {
	rule, m := p.Snapshot, p.Maintenance
	check := maintenance.Check{
		Complete: len(rule.Sources) > 0,
		Checked:  lib.now,
	}
	item := &check.Item
	*item = dto.PolicyKnowledgeItem{
		PolicyVerifyKey: dto.PolicyVerifyKey{
			PolicyID: p.PolicyID,
			Version:  p.Version,
			Revision: p.DraftRevision,
		},
		Title:         rule.Title,
		Conclusion:    rule.Conclusion,
		ReviewDueAt:   p.ReviewDueAt,
		CheckedOn:     rule.CheckedAt,
		Automatic:     m.VerifiedAt != nil && m.ActorID == 0,
		Paused:        p.Paused,
		Attempts:      m.Attempts,
		NextAttemptAt: m.NextAttemptAt,
		LastUpdateAt:  m.LastUpdateAt,
		Evidence:      []dto.PolicyEvidenceStatus{},
		Status:        "waiting",
		Reason:        "等待系统核对官方原文",
	}
	digest, token := sha256.New(), sha256.New()
	located, baseline := true, true
	for _, src := range rule.Sources {
		row := lib.byURL[policyfetch.ResourceURL(src.URL)]
		usable := lib.usable(row)
		e := lib.knowledgeEvidence(src, row, usable)
		if row != nil {
			fmt.Fprintf(digest, "%d:%s:%s\n", row.ID, row.URL, row.Digest)
			fmt.Fprintf(token, "%d/%d\n", row.ID, row.Revision)
			for depth, parent := 0, lib.byID[row.ParentID]; parent != nil && depth < len(lib.byID); depth, parent = depth+1, lib.byID[parent.ParentID] {
				fmt.Fprintf(token, "p%d/%d/%d\n", parent.ID, parent.Revision, lib.pending[parent.ID])
			}
			baseline = baseline && source.Confirmed(*row) && !row.ConfirmedAt.After(p.PublishedAt) && (row.ChangedAt == nil || !row.ChangedAt.After(p.PublishedAt))
			if row.ChangedAt != nil && row.ChangedAt.After(p.PublishedAt) {
				check.Changed = true
			}
		}
		if !usable || !lib.directoryReady(row) {
			check.Complete = false
			if usable {
				e.Status, e.Detail = "discovery", "关联栏目有待处理公告或检查尚未完成"
			}
			if item.Status != "attention" {
				item.Reason = e.Detail
			}
			if row == nil || row.FailureCount >= 3 || !row.Enabled || !lib.cfg.TrustedURL(row.URL) {
				item.Status, item.Reason = "attention", e.Detail
			} else if item.Status != "attention" {
				item.Status = "retrying"
			}
		} else {
			if row.CheckedAt.Before(check.Checked) {
				check.Checked = *row.CheckedAt
			}
			located = located && e.Excerpt != ""
			check.Material = append(check.Material, maintenance.Material{
				URL:   src.URL,
				Title: row.Title,
				Text:  policyfetch.PolicyText(row.Material),
			})
		}
		item.Evidence = append(item.Evidence, e)
	}
	check.Fingerprint = fmt.Sprintf("%x", digest.Sum(nil))
	if m.Fingerprint != "" {
		check.Changed = m.Fingerprint != check.Fingerprint
		baseline = !check.Changed
	}
	check.MissingQuote = !located
	check.NeedsAssessment = check.Changed || !baseline || check.MissingQuote
	if p.Blocked && check.Complete && located {
		// 不能只凭「已确认来源」解锁。旧版误报必须能重建本条政策上次核验的全部依据。
		check.NeedsAssessment = !lib.onlyDecorationsChanged(p)
	}
	today := evidence.Day(lib.now)
	v := p.PolicyVersion
	v.Blocked = false // 重新核对时允许读取被阻断的内容，文章引用仍须检查 Blocked。
	switch {
	case p.Paused:
		item.Status, item.Reason = "paused", "已暂停自动维护"
	case p.ValidUntil != "" && p.ValidUntil <= today || p.Replaced:
		item.Status, item.Reason = "historical", "已结束，仅供核对适用期内的历史事项"
	case p.State != "published":
		item.Status, item.Reason = "attention", "存在编辑中或待审核的草稿，保留人工修改"
	case !evidence.Indexed(v, today) || len(rule.Sources) == 0:
		item.Status, item.Reason = "attention", "已发布内容缺少完整审核信息或依据"
		check.Complete = false
	default:
		if check.Complete {
			item.CanAutomate = true
			item.Eligible = located && baseline && !p.Blocked
			if item.Eligible {
				fmt.Fprintf(token, "%d/%d/%d/%s/%s/%v", p.PolicyID, p.Version, p.DraftRevision, check.Fingerprint, p.ReviewDueAt, m.VerifiedAt)
				item.Token = fmt.Sprintf("%x", token.Sum(nil))
				item.Status, item.Reason = "normal", "官方原文与已核实依据一致"
				if p.ValidFrom > today {
					item.Status, item.Reason = "future", "已核对，等待适用日期"
				}
				if p.ReviewDueAt <= today {
					item.Status, item.Reason = "waiting", "核验已到期，等待系统续核"
				}
			}
			if check.Changed {
				item.Reason = "官方原文已变化，等待系统核对"
			}
		}
		if m.Status == "attention" || m.Status == "retrying" && item.Status != "attention" {
			item.Status, item.Reason = m.Status, m.Reason
		}
	}
	return check
}

// onlyDecorationsChanged 只在实时核验中比较已锁定的原件。列表投影没有整份基线，
// 不能用于恢复引用。其他政策已确认的新版基线也不能代替本条政策的上次核验。
func (lib policyLibrary) onlyDecorationsChanged(p repository.KnowledgePolicy) bool {
	m := p.Maintenance
	if m.VerifiedAt == nil || m.Fingerprint == "" || m.Status == "transition" {
		return false
	}
	original := sha256.New()
	changed := false
	for _, ref := range p.Snapshot.Sources {
		row := lib.byURL[policyfetch.ResourceURL(ref.URL)]
		if row == nil || row.ConfirmedAt == nil || row.ConfirmedDigest == "" ||
			row.ConfirmedMaterial == "" || row.Material == "" {
			return false
		}
		fmt.Fprintf(original, "%d:%s:%s\n", row.ID, row.URL, row.ConfirmedDigest)
		if row.Digest != row.ConfirmedDigest {
			if row.Material == row.ConfirmedMaterial ||
				policyfetch.PolicyText(row.ConfirmedMaterial) != policyfetch.PolicyText(row.Material) {
				return false
			}
			changed = true
		}
	}
	return changed && fmt.Sprintf("%x", original.Sum(nil)) == m.Fingerprint
}
