//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策来源检查计划与时效回归
//
//  Date: 2026-12-22
//  Author: mixlinker

package source

import (
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
)

// TestPolicySchedule 核对首次错峰、失败退避与不同使用场景的材料时效。
func TestPolicySchedule(t *testing.T) {
	now := time.Date(2026, 6, 7, 1, 2, 3, 0, time.UTC)
	var row model.PolicySource
	row.IntervalHours = DefaultHours
	for _, baseline := range []bool{false, true} {
		low, high := CheckGap, 24*time.Hour
		if baseline {
			row.AttemptedAt = &now
			low, high = 24*time.Hour, 7*24*time.Hour
		}
		slots := map[int]bool{}
		for i := 0; i < 500; i++ {
			row.URL = fmt.Sprintf("https://example.org/article/%d", i)
			at := FirstCheck(row, now)
			if at.Sub(now) < low || at.Sub(now) > high || at != FirstCheck(row, now) {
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
		if got := RetryDelay(row); got != time.Duration(hours)*time.Hour {
			t.Fatalf("第 %d 次失败，等待 %s", i+1, got)
		}
	}
	row.FailureCount = 1
	for _, reason := range []string{"HTTP 403", "HTTP 404"} {
		row.LastError = reason
		if RetryDelay(row) != 7*24*time.Hour {
			t.Fatal("禁止高频重试", reason)
		}
	}
	row.CheckedAt, row.Status = &now, "unchanged"
	if !Recent(row, now.Add(6*24*time.Hour)) || Recent(row, now.Add(7*24*time.Hour+time.Second)) {
		t.Fatal("周检可用期错误")
	}
	row.IntervalHours = 720
	if Recent(row, now.Add(8*24*time.Hour)) {
		t.Fatal("长期低频不能延长核验窗口")
	}
	if !RecentForMaintenance(row, now.Add(8*24*time.Hour)) {
		t.Fatal("月检来源的维护时效不应受手工核对的七日上限影响")
	}
}
