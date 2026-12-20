package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

func policyMonitorEnabled() bool { return os.Getenv("AI_POLICY_MONITOR_ENABLED") == "true" }

func policySourceView(row model.PolicySource) dto.PolicySourceItem {
	trusted := trustedPolicyURL(row.URL)
	return dto.PolicySourceItem{ID: row.ID, Status: row.Status, Trusted: trusted, Monitoring: trusted && row.Enabled && policyMonitorEnabled(),
		Difference: row.Difference, AttemptedAt: row.AttemptedAt, CheckedAt: row.CheckedAt, ChangedAt: row.ChangedAt, NextCheckAt: row.NextCheckAt,
		PolicySourceEdit: dto.PolicySourceEdit{Title: row.Title, URL: row.URL, IntervalHours: row.IntervalHours, Enabled: row.Enabled, Revision: row.Revision}}
}

func (s *PolicyService) Sources(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicySourceItem], error) {
	out := dto.PolicyList[dto.PolicySourceItem]{Items: []dto.PolicySourceItem{}}
	rows, total, err := s.repo.ForRequest(ctx).Sources(page, size)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		out.Items = append(out.Items, policySourceView(row))
	}
	out.Total = total
	return out, nil
}

func (s *PolicyService) SaveSource(ctx context.Context, uid, id uint64, in dto.PolicySourceEdit) (dto.PolicySourceItem, error) {
	var empty dto.PolicySourceItem
	if uid == 0 || in.IntervalHours < 1 || in.IntervalHours > 720 || strings.TrimSpace(in.Title) == "" || !policyText(in.Title, 180) || (id == 0) != (in.Revision == 0) {
		return empty, aiBadRequest
	}
	if !trustedPolicyURL(in.URL) && (id == 0 || in.Enabled) {
		return empty, policyInvalid("该地址不在服务器核准的完整 HTTPS 来源清单内")
	}
	r := s.repo.ForRequest(ctx)
	now := time.Now()
	if id == 0 {
		row := model.PolicySource{Title: in.Title, URL: in.URL, IntervalHours: in.IntervalHours, Enabled: in.Enabled,
			OwnerID: uid, Revision: 1, Status: "unchecked", NextCheckAt: now}
		if err := r.AddSource(&row); err != nil {
			if e, ok := policyError(err).(*AIError); ok && e.Code == 409 {
				return empty, &AIError{409, "来源地址已经登记"}
			}
			return empty, err
		}
		return policySourceView(row), nil
	}
	row, err := r.Source(id)
	if err != nil {
		return empty, policyError(err)
	}
	if row.Revision != in.Revision {
		return empty, aiConflict
	}
	if row.URL != in.URL {
		return empty, policyInvalid("登记后不能更换来源地址，请停用后另行登记")
	}
	row.Title, row.Enabled, row.IntervalHours, row.OwnerID = in.Title, in.Enabled, in.IntervalHours, uid
	if row.AttemptedAt != nil {
		row.NextCheckAt = row.AttemptedAt.Add(time.Duration(in.IntervalHours) * time.Hour)
	}
	row.Revision++
	ok, err := r.UpdateSource(&row, "title", "enabled", "interval_hours", "owner_id", "next_check_at")
	if err != nil {
		return empty, err
	}
	if !ok {
		return empty, aiConflict
	}
	return policySourceView(row), nil
}

func policyDifference(before, after string) string {
	a, b := []rune(before), []rune(after)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	start := max(0, i-24)
	return "原文：" + string(a[start:min(len(a), i+120)]) + "\n现文：" + string(b[start:min(len(b), i+120)])
}

// 变化仅形成可供管理员提取的候选材料，绝不更改已审核政策、核验日或复核日。
// 失败不覆盖最后一份可用记录，且在再次成功前禁止按来源提取。
func noteSourceCheck(row *model.PolicySource, uid uint64, now time.Time, material string, err error) model.PolicySourceCheck {
	event := model.PolicySourceCheck{SourceID: row.ID, ActorID: uid, CheckedAt: now, PreviousDigest: row.Digest}
	switch {
	case err != nil || material == "":
		row.Status = "failed"
	default:
		event.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(material)))
		switch {
		case row.Digest == "":
			row.Status = "baseline"
		case event.Digest == row.Digest:
			row.Status = "unchanged"
		default:
			row.Status = "changed"
			event.Difference = policyDifference(row.Material, material)
			row.Difference, row.ChangedAt = event.Difference, &now
		}
		row.Material, row.Digest, row.CheckedAt = material, event.Digest, &now
	}
	event.Status = row.Status
	return event
}

type policyFetcher func(context.Context, string) (string, error)

func (s *PolicyService) CheckSource(ctx context.Context, uid, id, revision uint64) (dto.PolicySourceItem, error) {
	return s.checkSource(ctx, uid, id, revision, func(ctx context.Context, raw string) (string, error) { return fetchPolicySource(ctx, raw, nil) })
}

func (s *PolicyService) checkSource(ctx context.Context, uid, id, revision uint64, fetch policyFetcher) (dto.PolicySourceItem, error) {
	var empty dto.PolicySourceItem
	r := s.repo.ForRequest(ctx)
	row, err := r.Source(id)
	if err != nil {
		return empty, policyError(err)
	}
	if row.Revision != revision {
		return empty, aiConflict
	}
	now := time.Now()
	if uid == 0 && (!policyMonitorEnabled() || !row.Enabled || row.NextCheckAt.After(now)) {
		return empty, aiConflict
	}
	trusted := trustedPolicyURL(row.URL)
	if !trusted && uid != 0 {
		return empty, policyInvalid("来源不在服务器核准清单，禁止检查")
	}
	if row.AttemptedAt != nil && now.Sub(*row.AttemptedAt) < 5*time.Minute {
		return empty, &AIError{429, "同一来源两次检查需间隔至少 5 分钟"}
	}
	row.AttemptedAt = &now
	row.NextCheckAt = now.Add(time.Duration(row.IntervalHours) * time.Hour)
	row.Revision++
	ok, err := r.UpdateSource(&row, "attempted_at", "next_check_at")
	if err != nil {
		return empty, err
	}
	if !ok {
		return empty, aiConflict
	}
	var text string
	if trusted {
		text, err = fetch(ctx, row.URL)
	} else {
		err = errPolicyFetch
	}
	event := noteSourceCheck(&row, uid, time.Now(), text, err)
	row.Revision++
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
		ok, err := tx.UpdateSource(&row, "status", "material", "digest", "difference", "checked_at", "changed_at")
		if err != nil {
			return err
		}
		if !ok {
			return aiConflict
		}
		return tx.RecordSourceCheck(&event)
	})
	if err != nil {
		return empty, err
	}
	return policySourceView(row), nil
}

func RunPolicyMonitor(ctx context.Context, repo *repository.PolicyRepo) {
	if !policyMonitorEnabled() {
		return
	}
	s := NewPolicyService(repo)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		items, err := repo.ForRequest(ctx).DueSources(time.Now())
		if err != nil && ctx.Err() == nil {
			slog.Error("读取政策监测队列失败")
		}
		for _, row := range items {
			if ctx.Err() != nil {
				return
			}
			if _, err := s.CheckSource(ctx, 0, row.ID, row.Revision); err != nil && err != aiConflict && ctx.Err() == nil {
				slog.Warn("记录政策来源检查失败", "source_id", row.ID)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
