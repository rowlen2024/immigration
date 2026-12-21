package service

import (
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

func TestPolicySchedule(t *testing.T) {
	now := time.Date(2026, 6, 7, 1, 2, 3, 0, time.UTC)
	var row model.PolicySource
	row.IntervalHours = defaultPolicyHours
	for _, baseline := range []bool{false, true} {
		low, high := policyCheckGap, 24*time.Hour
		if baseline {
			row.AttemptedAt = &now
			low, high = 24*time.Hour, 7*24*time.Hour
		}
		slots := map[int]bool{}
		for i := 0; i < 500; i++ {
			row.URL = fmt.Sprintf("https://example.org/article/%d", i)
			at := firstPolicyCheck(row, now)
			if at.Sub(now) < low || at.Sub(now) > high || at != firstPolicyCheck(row, now) {
				t.Fatal(baseline, i, at)
			}
			slots[int(12*(at.Sub(now)-low)/(high-low))] = true
		}
		if len(slots) != 12 {
			t.Fatal("计划未分散", slots)
		}
	}
	for i, hours := range []int{24, 48, 96, 168, 168} {
		row.FailureCount = i + 1
		if got := policyRetry(row); got != time.Duration(hours)*time.Hour {
			t.Fatalf("第 %d 次失败，等待 %s", i+1, got)
		}
	}
	row.FailureCount = 1
	for _, reason := range []string{"HTTP 403", "HTTP 404"} {
		row.LastError = reason
		if policyRetry(row) != 7*24*time.Hour {
			t.Fatal("禁止高频重试", reason)
		}
	}
	row.CheckedAt, row.Status = &now, "unchanged"
	if !sourceRecent(row, now.Add(6*24*time.Hour)) || sourceRecent(row, now.Add(7*24*time.Hour+time.Second)) {
		t.Fatal("周检可用期错误")
	}
	row.IntervalHours = 720
	if sourceRecent(row, now.Add(8*24*time.Hour)) {
		t.Fatal("长期低频不能延长核验窗口")
	}
	for _, h := range []int{1, 23, 721} {
		_, err := new(PolicyService).SaveSource(t.Context(), 1, 0, dto.PolicySourceEdit{Title: "测试", URL: testPolicyURL, IntervalHours: h})
		aiRequireCode(t, err, 400)
	}
}

func TestPolicyMonitorSlotsMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	now := time.Now()
	r := repository.New(tx).Policies
	if row, err := r.TakeDueSource(now, policyCheckGap); err != nil || row.ID != 0 {
		t.Fatal(row.ID, err)
	}
	var ids []uint64
	for i := 0; i < 8; i++ {
		row := model.PolicySource{URL: fmt.Sprintf("https://example.org/a/%d", i), Revision: 1, Enabled: true, IntervalHours: defaultPolicyHours, NextCheckAt: now.Add(-time.Duration(8-i) * time.Hour)}
		if err := r.AddSource(&row); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, row.ID)
	}
	first, err := r.TakeDueSource(now, policyCheckGap)
	if err != nil || first.ID != ids[0] {
		t.Fatal(first.ID, err)
	}
	// 本实例已开始检查。独立服务即使在应用时钟不一致时也不能拿到下一项。
	if err := tx.Model(&model.PolicySource{}).Where("id=?", first.ID).Update("next_check_at", now.Add(10*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		other, err := repository.New(tx).Policies.TakeDueSource(now.Add(time.Hour), policyCheckGap)
		if err != nil || other.ID != 0 {
			t.Fatal("重启或积压导致重复领取", other.ID, err)
		}
	}
	var remaining int
	if err := tx.Raw("SELECT TIMESTAMPDIFF(SECOND,CURRENT_TIMESTAMP(3),next_at) FROM ai_policy_monitor_schedule WHERE id=1").Scan(&remaining).Error; err != nil || remaining < 290 || remaining > 300 {
		t.Fatal(remaining, err)
	}
	if err := tx.Exec("UPDATE ai_policy_monitor_schedule SET next_at=CURRENT_TIMESTAMP(3) WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	second, err := r.TakeDueSource(now, policyCheckGap)
	if err != nil || second.ID != ids[1] {
		t.Fatal(second.ID, err)
	}
}
