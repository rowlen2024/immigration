//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策来源管理、监测轮询和任务触发
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/policy/source"
)

func (cfg policySettings) sourceView(row model.PolicySource) dto.PolicySourceItem {
	trusted := cfg.trustedURL(row.URL)
	return dto.PolicySourceItem{
		ID:           row.ID,
		Status:       row.Status,
		Trusted:      trusted,
		Monitoring:   trusted && row.Enabled && cfg.MonitorEnabled,
		Difference:   row.Difference,
		AttemptedAt:  row.AttemptedAt,
		CheckedAt:    row.CheckedAt,
		ChangedAt:    row.ChangedAt,
		NextCheckAt:  row.NextCheckAt,
		Confirmed:    source.Confirmed(row),
		Pending:      row.Digest != "" && !source.Confirmed(row),
		ConfirmedAt:  row.ConfirmedAt,
		LastError:    row.LastError,
		FailureCount: row.FailureCount,
		SuccessCount: row.SuccessCount,
		ParentID:     row.ParentID,
		PolicySourceEdit: dto.PolicySourceEdit{
			Title:         row.Title,
			URL:           row.URL,
			IntervalHours: row.IntervalHours,
			Enabled:       row.Enabled,
			Directory:     row.Directory,
			Intake:        row.Intake,
			Revision:      row.Revision,
		},
	}
}

func (s *Service) Sources(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicySourceItem], error) {
	out := dto.PolicyList[dto.PolicySourceItem]{Items: []dto.PolicySourceItem{}}
	r := s.repo.ForRequest(ctx)
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return out, err
	}
	rows, total, err := r.Sources(page, size)
	if err != nil {
		return out, err
	}
	runs, err := r.IntakeRuns(rows)
	if err != nil {
		return out, err
	}
	var ids, parentIDs []uint64
	for _, row := range rows {
		ids = append(ids, row.ID)
		if row.ParentID != 0 {
			parentIDs = append(parentIDs, row.ParentID)
		}
	}
	linked, err := r.LinkedPolicyCounts(ids)
	if err != nil {
		return out, err
	}
	parents, err := r.SourceParents(parentIDs)
	if err != nil {
		return out, err
	}
	now := time.Now()
	requested, err := r.ReanalysisRequests(ids, now.Add(-reanalysisGap))
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		item := cfg.sourceView(row)
		run, exists := runs[row.ID]
		item.LinkedCount = linked[row.ID]
		item.ReanalyzeHint = cfg.reanalysisHint(row, parents[row.ParentID], run, requested[row.ID], now)
		item.CanReanalyze = item.ReanalyzeHint == ""
		if row.Intake || exists && run.AttemptDigest == row.Digest {
			if run.AttemptDigest != row.Digest || run.Status == "" {
				run = model.PolicyRun{
					Status: "waiting",
					Reason: "等待取得原文或完成独立核对",
				}
			}
			if row.FailureCount > 0 {
				run.Status, run.Reason, run.Attempts, run.NextAttemptAt = "retrying", row.LastError, row.FailureCount, &row.NextCheckAt
				if row.FailureCount >= 3 {
					run.Status = "attention"
				}
			}
			item.IntakeState, item.IntakeReason, item.Attempts, item.NextAttemptAt = run.Status, run.Reason, run.Attempts, run.NextAttemptAt
		}
		out.Items = append(out.Items, item)
	}
	out.Total = total
	return out, nil
}

func (s *Service) SaveSource(ctx context.Context, uid, id uint64, in dto.PolicySourceEdit) (dto.PolicySourceItem, error) {
	var out dto.PolicySourceItem
	if in.Directory && in.Intake || uid == 0 || in.IntervalHours < 24 || in.IntervalHours > 720 || strings.TrimSpace(in.Title) == "" || !evidence.Text(in.Title, 180) || (id == 0) != (in.Revision == 0) {
		return out, ai.ErrBadRequest
	}
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		cfg, err := loadPolicySettings(r, true)
		if err != nil {
			return err
		}
		out, err = cfg.saveSource(r, uid, id, in)
		return err
	})
	return out, err
}

func (cfg policySettings) saveSource(r *repository.PolicyRepo, uid, id uint64, in dto.PolicySourceEdit) (dto.PolicySourceItem, error) {
	var empty dto.PolicySourceItem
	if !cfg.trustedURL(in.URL) && (id == 0 || in.Enabled) {
		return empty, evidence.Invalid("请先在「AI 政策监测」中核准该官方 HTTPS 地址或所属栏目")
	}
	if id == 0 {
		in.URL = policyfetch.ResourceURL(in.URL)
		if in.URL == "" || !cfg.trustedURL(in.URL) {
			return empty, ai.ErrBadRequest
		}
	}
	now := time.Now()
	if id == 0 {
		row := model.PolicySource{
			Title:         in.Title,
			URL:           in.URL,
			IntervalHours: in.IntervalHours,
			Enabled:       in.Enabled,
			OwnerID:       uid,
			Directory:     in.Directory,
			Intake:        in.Intake,
			Revision:      1,
			Status:        "unchecked",
		}
		row.NextCheckAt = source.FirstCheck(row, now)
		if err := r.AddSource(&row); err != nil {
			if e, ok := policyError(err).(*ai.Error); ok && e.Code == 409 {
				return empty, &ai.Error{
					Code:    409,
					Message: "来源地址已经登记",
				}
			}
			return empty, err
		}
		return cfg.sourceView(row), nil
	}
	row, err := r.Source(id)
	if err != nil {
		return empty, policyError(err)
	}
	if row.Revision != in.Revision {
		return empty, ai.ErrConflict
	}
	if row.URL != in.URL {
		return empty, evidence.Invalid("登记后不能更换来源地址，请停用后另行登记")
	}
	reschedule := (!row.Enabled && in.Enabled) || row.IntervalHours != in.IntervalHours
	row.Title, row.Enabled, row.IntervalHours, row.OwnerID = in.Title, in.Enabled, in.IntervalHours, uid
	if row.Directory != in.Directory {
		row.DirectoryChecked = false
		row.SuccessCount = 0
	}
	row.Directory, row.Intake = in.Directory, in.Intake
	if reschedule {
		row.NextCheckAt = source.FirstCheck(row, now)
	}
	row.Revision++
	ok, err := r.UpdateSource(&row, "title", "enabled", "interval_hours", "owner_id", "next_check_at", "directory", "intake", "directory_checked", "success_count")
	if err != nil {
		return empty, err
	}
	if !ok {
		return empty, ai.ErrConflict
	}
	return cfg.sourceView(row), nil
}

type policyFetcher func(context.Context, string) (string, error)

func (s *Service) CheckSource(ctx context.Context, uid, id, revision uint64) (dto.PolicySourceItem, error) {
	return s.checkSource(ctx, uid, id, revision, nil)
}

func (s *Service) checkSource(ctx context.Context, uid, id, revision uint64, fetch policyFetcher) (dto.PolicySourceItem, error) {
	var empty dto.PolicySourceItem
	r := s.repo.ForRequest(ctx)
	row, err := r.Source(id)
	if err != nil {
		return empty, policyError(err)
	}
	if row.Revision != revision {
		return empty, ai.ErrConflict
	}
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return empty, err
	}
	now := time.Now()
	if uid == 0 && (!cfg.MonitorEnabled || !row.Enabled || row.NextCheckAt.After(now)) {
		return empty, ai.ErrConflict
	}
	trusted := cfg.trustedURL(row.URL)
	if !trusted && uid != 0 {
		return empty, evidence.Invalid("该来源尚未在「AI 政策监测」中核准，禁止检查")
	}
	if row.AttemptedAt != nil && now.Sub(*row.AttemptedAt) < 5*time.Minute {
		return empty, &ai.Error{
			Code:    429,
			Message: "同一来源两次检查需间隔至少 5 分钟",
		}
	}
	row.AttemptedAt = &now
	row.NextCheckAt = now.Add(source.Interval(row.IntervalHours))
	row.Revision++
	ok, err := r.UpdateSource(&row, "attempted_at", "next_check_at")
	if err != nil {
		return empty, err
	}
	if !ok {
		return empty, ai.ErrConflict
	}
	var text string
	var links []string
	if trusted {
		if fetch == nil {
			text, links, err = cfg.fetchPolicyDocument(ctx, row.URL, nil)
		} else {
			text, err = fetch(ctx, row.URL)
		}
	} else {
		err = policyfetch.Unapproved
	}
	if err == nil && row.Directory && len(links) > policyfetch.MaxDirectoryLinks {
		err = policyfetch.DirectoryOverflow
	}
	event := source.RecordCheck(&row, uid, time.Now(), text, err)
	initialDirectory := !row.DirectoryChecked
	if row.Directory && row.Status != "failed" {
		row.DirectoryChecked = true
	}
	row.Revision++
	stale := false
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
		// 阻断事件会引用政策主表，与发布、重新核验统一按发布头、配置、原件、维护记录加锁。
		// 网络请求已结束，不在锁内等待外部服务。
		if event.Status == "changed" {
			if err := tx.LockRelease(); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		// 抓取期间即使先撤销授权再恢复，也不能用原请求登记新链接。
		current, err := loadPolicySettings(tx, true)
		if err != nil {
			return err
		}
		if current.Revision != cfg.Revision || uid == 0 && !current.MonitorEnabled || current.trustedURL(row.URL) != trusted {
			stale = true
			// 只保留已发请求的冷却时间。若来源也被编辑，条件更新不会覆盖其新计划。
			row.NextCheckAt = now.Add(source.CheckGap)
			_, err := tx.UpdateSource(&row, "next_check_at")
			return err
		}
		cfg = current
		ok, err := tx.UpdateSource(&row, "status", "material", "digest", "difference", "checked_at", "changed_at", "success_count", "failure_count", "last_error", "next_check_at", "directory_checked")
		if err != nil {
			return err
		}
		if !ok {
			return ai.ErrConflict
		}
		if row.Directory && row.Status != "failed" {
			if err := cfg.recordPolicyLinks(tx, row, links, initialDirectory, event.CheckedAt); err != nil {
				return err
			}
		}
		if !row.Directory {
			if err := cfg.scheduleDiscovery(tx, row, event); err != nil {
				return err
			}
		}
		if cfg.autoEnabled() || event.Status == "changed" {
			var reason string
			if event.Status == "changed" {
				reason = fmt.Sprintf("来源 #%d 的正文发生变化，原有依据待核对", row.ID)
			}
			if err := tx.WakeSource(row.URL, evidence.Day(event.CheckedAt), event.CheckedAt, reason); err != nil {
				return err
			}
		}
		return tx.RecordSourceCheck(&event)
	})
	if err != nil {
		return empty, err
	}
	if stale {
		return empty, ai.ErrConflict
	}
	return cfg.sourceView(row), nil
}

// 独立文件已有常驻队列。普通来源仅在正文变化且仍有政策引用该原件时追加一次发现任务。
func (cfg policySettings) scheduleDiscovery(tx *repository.PolicyRepo, row model.PolicySource, event model.PolicySourceCheck) error {
	switch event.Status {
	case "unchanged", "failed":
		return tx.FollowDiscoveryCheck(row.ID, row.Revision)
	case "changed":
		if !cfg.autoEnabled() || !row.Enabled || row.Intake || row.ParentID != 0 {
			return nil
		}
		inUse, err := tx.SourceInUse(row.URL, evidence.Day(event.CheckedAt))
		if err != nil || !inUse {
			return err
		}
		return tx.QueueDiscovery(row.ID)
	}
	return nil
}

// RunMonitor 按分钟轮询来源并按当前开关调度自动维护。
func (s *Service) RunMonitor(ctx context.Context, assess maintenance.Assess) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.MonitorOnce(ctx, assess)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// MonitorOnce 重读当前配置并处理一轮来源、复核及公告入库任务。
func (s *Service) MonitorOnce(ctx context.Context, assess maintenance.Assess) {
	r := s.repo.ForRequest(ctx)
	cfg, err := loadPolicySettings(r, false)
	if err != nil && ctx.Err() == nil {
		slog.Error("读取政策监测配置失败")
	}
	if err != nil || !cfg.MonitorEnabled {
		return
	}
	row, err := r.TakeDueSource(time.Now(), source.CheckGap)
	if err != nil && ctx.Err() == nil {
		slog.Error("读取政策监测队列失败")
	}
	if row.ID != 0 && err == nil && ctx.Err() == nil {
		if _, err := s.CheckSource(ctx, 0, row.ID, row.Revision); err != nil && err != ai.ErrConflict && ctx.Err() == nil {
			slog.Warn("记录政策来源检查失败", "source_id", row.ID)
		}
	}
	if cfg.autoEnabled() && ctx.Err() == nil {
		for _, work := range []func(context.Context, time.Time, maintenance.Assess) error{s.maintenance.MaintainOne, s.maintenance.IntakeOne} {
			task, cancel := context.WithTimeout(ctx, 10*time.Minute)
			err := work(task, time.Now(), assess)
			cancel()
			if err != nil && err != ai.ErrConflict && ctx.Err() == nil {
				slog.Warn("政策自动维护失败，将按队列重试")
			}
		}
	}
}
