package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/source"
)

func (cfg policySettings) sourceView(row model.PolicySource) dto.PolicySourceItem {
	trusted := cfg.trustedURL(row.URL)
	return dto.PolicySourceItem{ID: row.ID, Status: row.Status, Trusted: trusted, Monitoring: trusted && row.Enabled && cfg.MonitorEnabled,
		Difference: row.Difference, AttemptedAt: row.AttemptedAt, CheckedAt: row.CheckedAt, ChangedAt: row.ChangedAt, NextCheckAt: row.NextCheckAt,
		Confirmed: sourceConfirmed(row), Pending: row.Digest != "" && !sourceConfirmed(row), ConfirmedAt: row.ConfirmedAt,
		LastError: row.LastError, FailureCount: row.FailureCount, SuccessCount: row.SuccessCount, ParentID: row.ParentID,
		PolicySourceEdit: dto.PolicySourceEdit{Title: row.Title, URL: row.URL, IntervalHours: row.IntervalHours, Enabled: row.Enabled, Directory: row.Directory, Intake: row.Intake, Revision: row.Revision}}
}

func (s *PolicyService) Sources(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicySourceItem], error) {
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
	for _, row := range rows {
		item := cfg.sourceView(row)
		if row.Intake {
			run := runs[row.ID]
			if run.AttemptDigest != row.Digest || run.Status == "" {
				run = model.PolicyRun{Status: "waiting", Reason: "等待取得原文或完成独立核对"}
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

func (s *PolicyService) SaveSource(ctx context.Context, uid, id uint64, in dto.PolicySourceEdit) (dto.PolicySourceItem, error) {
	var out dto.PolicySourceItem
	if in.Directory && in.Intake || uid == 0 || in.IntervalHours < 24 || in.IntervalHours > 720 || strings.TrimSpace(in.Title) == "" || !policyText(in.Title, 180) || (id == 0) != (in.Revision == 0) {
		return out, aiBadRequest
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
		return empty, policyInvalid("请先在「AI 政策监测」中核准该官方 HTTPS 地址或所属栏目")
	}
	if id == 0 {
		in.URL = policyResourceURL(in.URL)
		if in.URL == "" || !cfg.trustedURL(in.URL) {
			return empty, aiBadRequest
		}
	}
	now := time.Now()
	if id == 0 {
		row := model.PolicySource{Title: in.Title, URL: in.URL, IntervalHours: in.IntervalHours, Enabled: in.Enabled,
			OwnerID: uid, Directory: in.Directory, Intake: in.Intake, Revision: 1, Status: "unchecked"}
		row.NextCheckAt = source.FirstCheck(row, now)
		if err := r.AddSource(&row); err != nil {
			if e, ok := policyError(err).(*AIError); ok && e.Code == 409 {
				return empty, &AIError{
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
		return empty, aiConflict
	}
	if row.URL != in.URL {
		return empty, policyInvalid("登记后不能更换来源地址，请停用后另行登记")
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
		return empty, aiConflict
	}
	return cfg.sourceView(row), nil
}

// 首处变化可能只是页首日期。另找一段涉及数值、否定、资格或过渡安排的变化，
// 只作定位提示，不能以命中或未命中关键词决定是否允许续核。
var policyChangeSignal = regexp.MustCompile(`(?i)[0-9０-９]|[￥$€£¥]|不再|不得|不准|禁止|除外|获准|資格|资格|身份|身分|过渡|過渡|暂停|生效|延期|豁免|撤销|\b(not|except|eligible|eligibility|must|shall|effective|transitional|suspended|withdrawn)\b`)

func policyChangedClause(text, other, shown string) string {
	unchanged := map[string]bool{}
	for line := range strings.SplitSeq(other, "\n") {
		if len(line) > 0 {
			unchanged[line] = true
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		if unchanged[line] || strings.Contains(shown, line) {
			continue
		}
		hit := policyChangeSignal.FindStringIndex(line)
		if hit == nil {
			continue
		}
		prefix, rest := []rune(line[:hit[0]]), []rune(line[hit[0]:])
		clause := string(prefix[max(0, len(prefix)-32):]) + string(rest[:min(78, len(rest))])
		if clause != "" && !strings.Contains(shown, clause) && policyText(clause, 110) {
			return clause
		}
	}
	return ""
}

func policyDifference(before, after string) string {
	a, b := []rune(before), []rune(after)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	start := max(0, i-24)
	beforeText, afterText := string(a[start:min(len(a), i+120)]), string(b[start:min(len(b), i+120)])
	if !policyText(beforeText, 160) || !policyText(afterText, 160) {
		return "正文已变化。涉及联系方式或特殊格式，请打开官方原文核对。"
	}
	diff := "原文：" + beforeText + "\n现文：" + afterText
	if len(a)-i > 120 || len(b)-i > 120 {
		if prev := policyChangedClause(before, after, beforeText); prev != "" {
			diff += "\n另请核对原条款：" + prev
		}
		if next := policyChangedClause(after, before, afterText); next != "" {
			diff += "\n另请核对现条款：" + next
		}
	}
	return diff
}

// 本步骤只记录采集结果，独立的维护任务负责提取、核对与版本发布。
// 失败不覆盖最后一份可用记录，且在再次成功前禁止按来源提取。
func noteSourceCheck(row *model.PolicySource, uid uint64, now time.Time, material string, err error) model.PolicySourceCheck {
	event := model.PolicySourceCheck{SourceID: row.ID, ActorID: uid, CheckedAt: now, PreviousDigest: row.Digest}
	switch {
	case err != nil || material == "":
		row.Status = "failed"
		row.SuccessCount = 0
		row.FailureCount++
		row.LastError = policyFetchFailure(err)
		if row.LastError == "" {
			row.LastError = "未取得完整原文"
		}
		row.NextCheckAt = now.Add(source.RetryDelay(*row))
	default:
		event.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(material)))
		row.FailureCount, row.LastError = 0, ""
		if event.Digest == row.Digest {
			row.SuccessCount++
		} else {
			row.SuccessCount = 1
		}
		switch {
		case row.Digest == "":
			row.Status = "baseline"
		case event.Digest == row.Digest:
			row.Status = "unchanged"
		default:
			row.Status = "changed"
			before := row.ConfirmedMaterial
			if before == "" {
				before = row.Material
			}
			event.Difference = policyDifference(before, material)
			if event.Digest == row.ConfirmedDigest {
				event.Difference = "正文已恢复至上次确认的版本，请核对期间变动。"
			}
			row.Difference, row.ChangedAt = event.Difference, &now
		}
		row.Material, row.Digest, row.CheckedAt = material, event.Digest, &now
	}
	event.Status = row.Status
	return event
}

type policyFetcher func(context.Context, string) (string, error)

func (s *PolicyService) CheckSource(ctx context.Context, uid, id, revision uint64) (dto.PolicySourceItem, error) {
	return s.checkSource(ctx, uid, id, revision, nil)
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
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return empty, err
	}
	now := time.Now()
	if uid == 0 && (!cfg.MonitorEnabled || !row.Enabled || row.NextCheckAt.After(now)) {
		return empty, aiConflict
	}
	trusted := cfg.trustedURL(row.URL)
	if !trusted && uid != 0 {
		return empty, policyInvalid("该来源尚未在「AI 政策监测」中核准，禁止检查")
	}
	if row.AttemptedAt != nil && now.Sub(*row.AttemptedAt) < 5*time.Minute {
		return empty, &AIError{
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
		return empty, aiConflict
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
		err = errPolicyFetch
	}
	if err == nil && row.Directory && len(links) > policyfetch.MaxDirectoryLinks {
		err = policyfetch.DirectoryOverflow
	}
	event := noteSourceCheck(&row, uid, time.Now(), text, err)
	initialDirectory := !row.DirectoryChecked
	if row.Directory && row.Status != "failed" {
		row.DirectoryChecked = true
	}
	row.Revision++
	stale := false
	err = r.Transaction(func(tx *repository.PolicyRepo) error {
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
			return aiConflict
		}
		if row.Directory && row.Status != "failed" {
			if err := cfg.recordPolicyLinks(tx, row, links, initialDirectory, event.CheckedAt); err != nil {
				return err
			}
		}
		if cfg.autoEnabled() || event.Status == "changed" {
			if err := tx.WakeSource(row.URL, policyDay(event.CheckedAt), event.CheckedAt, event.Status == "changed"); err != nil {
				return err
			}
		}
		return tx.RecordSourceCheck(&event)
	})
	if err != nil {
		return empty, err
	}
	if stale {
		return empty, aiConflict
	}
	return cfg.sourceView(row), nil
}

// RunPolicyMonitor 兼容单独启动监测的调用。服务进程复用启动时组装的服务。
func RunPolicyMonitor(ctx context.Context, repo *repository.PolicyRepo) {
	if repo == nil {
		return
	}
	NewPolicyService(repo).RunMonitor(ctx, NewAIService(repo.AutomationAI()))
}

func (s *PolicyService) RunMonitor(ctx context.Context, ai *AIService) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.monitorOnce(ctx, ai.assessOfficial)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *PolicyService) monitorOnce(ctx context.Context, assess officialAssessor) {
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
		if _, err := s.CheckSource(ctx, 0, row.ID, row.Revision); err != nil && err != aiConflict && ctx.Err() == nil {
			slog.Warn("记录政策来源检查失败", "source_id", row.ID)
		}
	}
	if cfg.autoEnabled() && ctx.Err() == nil {
		for _, work := range []func(context.Context, time.Time, officialAssessor) error{s.maintainOne, s.intakeOne} {
			task, cancel := context.WithTimeout(ctx, 10*time.Minute)
			err := work(task, time.Now(), assess)
			cancel()
			if err != nil && err != aiConflict && ctx.Err() == nil {
				slog.Warn("政策自动维护失败，将按队列重试")
			}
		}
	}
}
