//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  栏目公告发现、来源录入与人工确认
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"net/url"
	"path"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

func (cfg policySettings) recordPolicyLinks(r *repository.PolicyRepo, row model.PolicySource, links []string, initial bool, now time.Time) error {
	parent, err := url.Parse(row.URL)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var list []string
	for _, href := range links {
		raw := policyfetch.ResourceURL(href)
		if raw == row.URL || seen[raw] || !evidence.OfficialSource(raw) {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || parent.Host != u.Host || path.Clean(u.Path) != strings.TrimSuffix(u.Path, "/") {
			continue
		}
		seen[raw] = true
		list = append(list, raw)
	}
	if err := r.RecordLinks(row.ID, initial, list, now); err != nil {
		return err
	}
	if initial || !row.Enabled || !cfg.MonitorEnabled {
		return nil
	}
	// 只有明确授权的栏目子路径能自动跟踪。每轮最多登记十篇，原有链接不回填。
	pending, err := r.UnregisteredLinks(row.ID)
	if err != nil {
		return err
	}
	added := 0
	for _, link := range pending {
		if !cfg.approvedDirectory(link.URL) || !cfg.trustedURL(link.URL) {
			continue
		}
		candidate := model.PolicySource{
			URL:           link.URL,
			Title:         ai.Clip(row.Title, 140) + " · 新公告 " + now.Format("2006-01-02"),
			Intake:        true,
			ParentID:      row.ID,
			IntervalHours: row.IntervalHours,
			Enabled:       true,
			Revision:      1,
			OwnerID:       row.OwnerID,
			Status:        "unchecked",
		}
		candidate.NextCheckAt = source.FirstCheck(candidate, now)
		if err := r.AddSource(&candidate); err != nil {
			return err
		}
		added++
		if added == 10 {
			break
		}
	}
	return nil
}

func (s *Service) Links(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicyLink], error) {
	out := dto.PolicyList[dto.PolicyLink]{Items: []dto.PolicyLink{}}
	r := s.repo.ForRequest(ctx)
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return out, err
	}
	rows, total, err := r.Links(page, size)
	if err != nil {
		return out, err
	}
	out.Total = total
	for _, row := range rows {
		trusted := cfg.trustedURL(row.URL)
		run := row.Run
		if run.Status == "" {
			run.Status, run.Reason = "waiting", "等待低频采集和系统核对"
		}
		switch {
		case !trusted:
			run.Status, run.Reason = "attention", "地址尚未纳入核准的官方栏目"
		case row.TargetID == 0:
			run.Reason = "等待下一次栏目登记"
		case !row.TargetEnabled || !row.TargetIntake:
			run.Status, run.Reason = "attention", "已有来源未启用自动入库"
		case row.TargetFailures > 0:
			run.Status, run.Reason, run.Attempts = "retrying", "暂时未取得完整原文", row.TargetFailures
			if row.TargetFailures >= 3 {
				run.Status = "attention"
			}
			run.NextAttemptAt = row.TargetNext
		case row.TargetStatus == "unchecked":
			run.NextAttemptAt = row.TargetNext
		}
		out.Items = append(out.Items, dto.PolicyLink{
			State:          run.Status,
			Reason:         run.Reason,
			Attempts:       run.Attempts,
			NextAttemptAt:  run.NextAttemptAt,
			ID:             row.ID,
			SourceID:       row.SourceID,
			URL:            row.URL,
			Title:          row.Title,
			FoundAt:        row.FoundAt,
			Trusted:        trusted,
			TargetID:       row.TargetID,
			TargetRevision: row.TargetRevision,
			TargetStatus:   row.TargetStatus,
		})
	}
	return out, nil
}

func (s *Service) DecideLink(ctx context.Context, uid, id uint64, action, title string) error {
	title = strings.TrimSpace(title)
	if uid == 0 || (action != "ignore" && action != "monitor") || action == "monitor" && (title == "" || !evidence.Text(title, 180)) {
		return ai.ErrBadRequest
	}
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		link, err := r.Link(id)
		if err != nil {
			return err
		}
		if action == "monitor" {
			cfg, err := loadPolicySettings(r, true)
			if err != nil {
				return err
			}
			if !cfg.trustedURL(link.URL) {
				return evidence.Invalid("请先核准官方地址或所属栏目。")
			}
			parent, err := r.LockedSource(link.SourceID)
			if err != nil {
				return err
			}
			if !parent.Directory || !parent.Enabled || !cfg.trustedURL(parent.URL) {
				return ai.ErrConflict
			}
			row := model.PolicySource{
				Title:         title,
				URL:           link.URL,
				Intake:        true,
				ParentID:      parent.ID,
				IntervalHours: parent.IntervalHours,
				Enabled:       true,
				Revision:      1,
				OwnerID:       uid,
				Status:        "unchecked",
			}
			row.NextCheckAt = source.FirstCheck(row, time.Now())
			// 登记后仍须处理公告影响，不能在尚未取得新原文时放行关联政策。
			return r.AddSource(&row)
		}
		if err := r.IgnoreDiscovery(link.SourceID, link.URL); err != nil {
			return err
		}
		return r.DecideLink(id, action)
	}))
}

// 确认原文只建立监测比较点，不审批任何政策结论。
func (s *Service) ConfirmSource(ctx context.Context, uid, id, revision uint64) (dto.PolicySourceItem, error) {
	var out dto.PolicySourceItem
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		cfg, err := loadPolicySettings(r, true)
		if err != nil {
			return err
		}
		row, err := r.LockedSource(id)
		if err != nil {
			return err
		}
		if uid == 0 || !cfg.usablePolicySource(row, revision) || source.Confirmed(row) || row.Digest == "" || !source.Recent(row, time.Now()) {
			return ai.ErrConflict
		}
		now := time.Now()
		row.ConfirmedAt, row.ConfirmedDigest, row.ConfirmedMaterial = &now, row.Digest, row.Material
		row.Difference = ""
		row.Status = "baseline"
		row.Revision++
		ok, err := r.UpdateSource(&row, "confirmed_at", "confirmed_digest", "confirmed_material", "difference", "status")
		if err != nil {
			return err
		}
		if !ok {
			return ai.ErrConflict
		}
		if err := r.FollowDiscoveryConfirmation(row.ID, row.Revision); err != nil {
			return err
		}
		out = cfg.sourceView(row)
		return r.RecordSourceCheck(&model.PolicySourceCheck{
			SourceID:  id,
			ActorID:   uid,
			Status:    "confirmed",
			CheckedAt: now,
			Digest:    row.Digest,
		})
	})
	return out, policyError(err)
}
