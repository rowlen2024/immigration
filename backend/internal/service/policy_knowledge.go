package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func sourceRecent(row model.PolicySource, now time.Time) bool {
	return maintenanceRecent(row, now) && now.Sub(*row.CheckedAt) <= min(7*24*time.Hour, policyInterval(row.IntervalHours)+15*time.Minute)
}
func maintenanceRecent(row model.PolicySource, now time.Time) bool {
	if row.CheckedAt == nil || row.CheckedAt.After(now) || row.AttemptedAt == nil || row.AttemptedAt.After(*row.CheckedAt) || row.Status == "failed" || row.Status == "unchecked" {
		return false
	}
	return now.Sub(*row.CheckedAt) <= policyInterval(row.IntervalHours)+policyCheckGap+15*time.Minute
}

// 只折叠排版空白，不丢弃小数点、货币符号、否定词或数字间隔。
func policyQuoteText(s string) string {
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}
func evidenceExcerpt(body, quote string) (string, string) {
	normalized := policyQuoteText(body)
	q := policyQuoteText(quote)
	i := strings.Index(normalized, q)
	if q == "" || i < 0 {
		return "missing", ""
	}
	if i != strings.LastIndex(normalized, q) {
		return "ambiguous", ""
	}
	before, after := []rune(normalized[:i]), []rune(normalized[i+len(q):])
	value := string(before[max(0, len(before)-95):]) + q + string(after[:min(len(after), 110)])
	if !policyText(value, 600) {
		value = quote
	}
	if !policyText(value, 600) {
		return "missing", ""
	}
	return "ok", value
}

type policyLibrary struct {
	cfg     policySettings
	byURL   map[string]*model.PolicySource
	byID    map[uint64]*model.PolicySource
	pending map[uint64]int
	now     time.Time
}

func readPolicyLibrary(r *repository.PolicyRepo, now time.Time, lock bool, urls []string) (policyLibrary, error) {
	cfg, err := loadPolicySettings(r, lock)
	if err != nil {
		return policyLibrary{}, err
	}
	lib := policyLibrary{cfg: cfg, byURL: map[string]*model.PolicySource{}, byID: map[uint64]*model.PolicySource{}, now: now}
	rows, err := r.KnowledgeSources(lock, urls)
	if err != nil {
		return lib, err
	}
	for i := range rows {
		row := &rows[i]
		lib.byURL[policyResourceURL(row.URL)] = row
		lib.byID[row.ID] = row
	}
	var ids []uint64
	if lock {
		for _, row := range rows {
			id := row.ParentID
			for id != 0 && lib.byID[id] == nil {
				parent, err := r.LockedSource(id)
				if err != nil {
					return lib, err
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
	return lib, err
}
func (lib policyLibrary) usable(row *model.PolicySource) bool {
	return row != nil && row.Enabled && lib.cfg.MonitorEnabled && lib.cfg.trustedURL(row.URL) && maintenanceRecent(*row, lib.now) && row.Digest != "" && row.Material != ""
}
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

func (lib policyLibrary) evidence(src policy.Source) dto.PolicyEvidenceStatus {
	e := dto.PolicyEvidenceStatus{URL: src.URL, Section: src.Section}
	row := lib.byURL[policyResourceURL(src.URL)]
	if row == nil {
		e.Status, e.Detail = "missing", "尚未登记来源"
		return e
	}
	e.SourceID = row.ID
	e.SourceTitle = row.Title
	e.Difference = row.Difference
	if lib.usable(row) {
		e.SourceRevision = row.Revision
	}
	switch {
	case row.Status == "failed":
		e.Status, e.Detail = "failed", row.LastError
	case !lib.usable(row):
		e.Status, e.Detail = "stale", "未启用、检查中或快照已过期"
	default:
		status, excerpt := policyEvidenceExcerpt(row.Material, src)
		e.Excerpt = excerpt
		if status == "missing" && policyText(src.Quote, 280) {
			e.Difference = strings.TrimSpace(e.Difference + "\n无法在原位置找到已审核短引：" + src.Quote)
		}
		switch {
		case row.Difference != "" || row.ConfirmedDigest != "" && row.ConfirmedDigest != row.Digest:
			e.Status, e.Detail = "changed", "原文变化尚未核对"
		case status == "missing":
			e.Status, e.Detail = "missing", "原文中未找到登记的连续引文"
		case status == "ambiguous":
			e.Status, e.Detail = "ambiguous", "短引出现多次，请补全章节和上下文"
		case !sourceConfirmed(*row):
			e.Status, e.Detail = "baseline", "首次取得原文，等待系统核对"
		case !lib.directoryReady(row):
			e.Status, e.Detail = "discovery", "本栏目或上级栏目有新链接、变化或尚未完成核验"
		default:
			e.Status, e.Detail = "ok", "原文与已确认基线一致"
		}
	}
	return e
}

func policyWindow(now time.Time, days int) string { return policyDay(now.AddDate(0, 0, days)) }

// 核验依据仅绑定事实所引用的原件。上级目录修订号参与并发校验，
// 无关公告处理完毕后，不会让同一栏目下所有文件重复调用模型。
type knowledgeCheck struct {
	item                                             dto.PolicyKnowledgeItem
	fingerprint                                      string
	material                                         []officialMaterial
	complete, needsAssessment, changed, missingQuote bool
	checked                                          time.Time
}

func (lib policyLibrary) check(p repository.KnowledgePolicy) knowledgeCheck {
	rule, m := p.Snapshot, p.Maintenance
	check := knowledgeCheck{complete: len(rule.Sources) > 0, checked: lib.now}
	item := &check.item
	*item = dto.PolicyKnowledgeItem{
		PolicyVerifyKey: dto.PolicyVerifyKey{PolicyID: p.PolicyID, Version: p.Version, Revision: p.DraftRevision},
		Title:           rule.Title, Conclusion: rule.Conclusion, ReviewDueAt: p.ReviewDueAt, CheckedOn: rule.CheckedAt,
		Automatic: m.VerifiedAt != nil && m.ActorID == 0, Paused: p.Paused, Attempts: m.Attempts, NextAttemptAt: m.NextAttemptAt, LastUpdateAt: m.LastUpdateAt,
		Evidence: []dto.PolicyEvidenceStatus{}, Status: "waiting", Reason: "等待系统核对官方原文",
	}
	digest, token := sha256.New(), sha256.New()
	located, baseline := true, true
	for _, src := range rule.Sources {
		e := lib.evidence(src)
		row := lib.byURL[policyResourceURL(src.URL)]
		if row != nil {
			fmt.Fprintf(digest, "%d:%s:%s\n", row.ID, row.URL, row.Digest)
			fmt.Fprintf(token, "%d/%d\n", row.ID, row.Revision)
			for depth, parent := 0, lib.byID[row.ParentID]; parent != nil && depth < len(lib.byID); depth, parent = depth+1, lib.byID[parent.ParentID] {
				fmt.Fprintf(token, "p%d/%d/%d\n", parent.ID, parent.Revision, lib.pending[parent.ID])
			}
			baseline = baseline && sourceConfirmed(*row) && !row.ConfirmedAt.After(p.PublishedAt) && (row.ChangedAt == nil || !row.ChangedAt.After(p.PublishedAt))
			if row.ChangedAt != nil && row.ChangedAt.After(p.PublishedAt) {
				check.changed = true
			}
		}
		if !lib.usable(row) || !lib.directoryReady(row) {
			check.complete = false
			if row != nil && lib.usable(row) {
				e.Status, e.Detail = "discovery", "关联栏目有待处理公告或检查尚未完成"
			}
			if item.Status != "attention" {
				item.Reason = e.Detail
			}
			if row == nil || row.FailureCount >= 3 || !row.Enabled || !lib.cfg.trustedURL(row.URL) {
				item.Status, item.Reason = "attention", e.Detail
			} else if item.Status != "attention" {
				item.Status = "retrying"
			}
		} else {
			if row.CheckedAt.Before(check.checked) {
				check.checked = *row.CheckedAt
			}
			located = located && e.Excerpt != ""
			check.material = append(check.material, officialMaterial{URL: src.URL, Title: row.Title, Text: row.Material})
		}
		item.Evidence = append(item.Evidence, e)
	}
	check.fingerprint = fmt.Sprintf("%x", digest.Sum(nil))
	if m.Fingerprint != "" {
		check.changed = m.Fingerprint != check.fingerprint
		baseline = !check.changed
	}
	check.missingQuote = !located
	check.needsAssessment = check.changed || !baseline || check.missingQuote
	today := policyDay(lib.now)
	v := p.PolicyVersion
	v.Blocked = false // 重新核对时允许读取被阻断的内容，写作仍须检查 Blocked。
	switch {
	case p.Paused:
		item.Status, item.Reason = "paused", "已暂停自动维护"
	case p.ValidUntil != "" && p.ValidUntil <= today || p.Replaced:
		item.Status, item.Reason = "historical", "已结束，仅供核对适用期内的历史事项"
	case p.State != "published":
		item.Status, item.Reason = "attention", "存在编辑中或待审核的草稿，保留人工修改"
	case !writingPolicyIndexed(v, today) || len(rule.Sources) == 0:
		item.Status, item.Reason = "attention", "已发布内容缺少完整审核信息或依据"
		check.complete = false
	default:
		if check.complete {
			item.CanAutomate = true
			item.Eligible = located && baseline && !p.Blocked
			if item.Eligible {
				fmt.Fprintf(token, "%d/%d/%d/%s/%s/%v", p.PolicyID, p.Version, p.DraftRevision, check.fingerprint, p.ReviewDueAt, m.VerifiedAt)
				item.Token = fmt.Sprintf("%x", token.Sum(nil))
				item.Status, item.Reason = "normal", "官方原文与已核实依据一致"
				if p.ValidFrom > today {
					item.Status, item.Reason = "future", "已核对，等待适用日期"
				}
				if p.ReviewDueAt <= today {
					item.Status, item.Reason = "waiting", "核验已到期，等待系统续核"
				}
			}
			if check.changed {
				item.Reason = "官方原文已变化，等待系统核对"
			}
		}
		if m.Status == "attention" || m.Status == "retrying" && item.Status != "attention" {
			item.Status, item.Reason = m.Status, m.Reason
		}
	}
	return check
}

func (lib policyLibrary) inspect(p repository.KnowledgePolicy) (dto.PolicyKnowledgeItem, string) {
	check := lib.check(p)
	return check.item, check.fingerprint
}

func (s *PolicyService) Knowledge(ctx context.Context, status string, page, size int) (dto.PolicyKnowledge, error) {
	var out dto.PolicyKnowledge
	out.Items = []dto.PolicyKnowledgeItem{}
	if !slices.Contains([]string{"", "ready", "attention", "due", "normal", "waiting", "future", "historical", "retrying", "paused", "updated"}, status) {
		return out, aiBadRequest
	}
	r := s.repo.ForRequest(ctx)
	now := time.Now()
	lib, err := readPolicyLibrary(r, now, false, nil)
	if err != nil {
		return out, err
	}
	out.AutoEnabled, out.ModelDailyLimit = lib.cfg.autoEnabled(), lib.cfg.ModelDailyLimit
	return r.KnowledgePage(out, status, policyWindow(now, 7), now.AddDate(0, 0, -30), page, size, lib.byID, lib.pending,
		func(row *model.PolicySource) bool {
			return lib.usable(row) && sourceConfirmed(*row) && lib.directoryReady(row)
		},
		func(p repository.KnowledgePolicy) dto.PolicyKnowledgeItem { item, _ := lib.inspect(p); return item })
}

// 批量事务重新锁定发布头与来源，过期勾选、变化和编辑竞争导致整批回滚。
func (s *PolicyService) VerifyKnowledge(ctx context.Context, uid uint64, in dto.PolicyVerifyInput) error {
	if uid == 0 || !in.Reviewed || len(in.Items) < 1 || len(in.Items) > 20 {
		return aiBadRequest
	}
	sort.Slice(in.Items, func(i, j int) bool { return in.Items[i].PolicyID < in.Items[j].PolicyID })
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if err := r.LockRelease(); err != nil {
			return err
		}
		for i, key := range in.Items {
			if key.PolicyID == 0 || key.Token == "" || i > 0 && key.PolicyID == in.Items[i-1].PolicyID {
				return aiBadRequest
			}
			now := time.Now()
			task, err := loadPolicyTask(r, key.PolicyID, key.Version, now)
			if err != nil {
				return err
			}
			if !task.check.item.Eligible || key != task.check.item.PolicyVerifyKey || task.p.CurrentVersion != key.Version {
				return aiConflict
			}
			if err := task.refresh(r, uid, now); err != nil {
				return err
			}
		}
		return nil
	}))
}

func (s *PolicyService) Maintenance(ctx context.Context, uid, id uint64, in dto.PolicyMaintenanceInput) error {
	if uid == 0 || id == 0 || in.Version == 0 || in.Revision == 0 {
		return aiBadRequest
	}
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		row, err := r.Get(id, true)
		if err != nil {
			return err
		}
		if row.CurrentVersion != in.Version || row.DraftRevision != in.Revision {
			return aiConflict
		}
		p, err := r.KnowledgeVersion(id, in.Version)
		if err != nil {
			return err
		}
		if p.Paused == in.Paused {
			return aiConflict
		}
		if err = r.PauseMaintenance(id, in.Paused); err != nil {
			return err
		}
		action, reason := "auto_resume", "管理员恢复官方来源自动维护"
		if in.Paused {
			action, reason = "auto_pause", "管理员暂停自动维护，已有核验时限保持不变"
		}
		return r.Record(&model.PolicyEvent{PolicyID: id, Version: in.Version, DraftRevision: in.Revision + 1, ActorID: uid, Action: action, Reason: reason, EventAt: time.Now()})
	}))
}
