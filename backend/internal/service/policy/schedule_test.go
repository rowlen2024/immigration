//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  来源监测和政策复核调度测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPolicySourceInvalidInterval 验证来源保存入口拒绝超出约定范围的周期。
func TestPolicySourceInvalidInterval(t *testing.T) {
	svc := New(servicetest.DryRun(t).Policies)
	for _, h := range []int{1, 23, 721} {
		_, err := svc.SaveSource(t.Context(), 1, 0, dto.PolicySourceEdit{
			Title:         "测试",
			URL:           testPolicyURL,
			IntervalHours: h,
		})
		aitest.RequireCode(t, err, 400)
	}
}

func TestPolicyMonitorSlotsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	now := time.Now()
	r := repository.New(tx).Policies
	if row, err := r.TakeDueSource(now, source.CheckGap); err != nil || row.ID != 0 {
		t.Fatal(row.ID, err)
	}
	var ids []uint64
	for i := 0; i < 8; i++ {
		row := model.PolicySource{
			URL:           fmt.Sprintf("https://example.org/a/%d", i),
			Revision:      1,
			Enabled:       true,
			IntervalHours: source.DefaultHours,
			NextCheckAt:   now.Add(-time.Duration(8-i) * time.Hour),
		}
		if err := r.AddSource(&row); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, row.ID)
	}
	first, err := r.TakeDueSource(now, source.CheckGap)
	if err != nil || first.ID != ids[0] {
		t.Fatal(first.ID, err)
	}
	// 本实例已开始检查。独立服务即使在应用时钟不一致时也不能拿到下一项。
	if err := tx.Model(&model.PolicySource{}).Where("id=?", first.ID).Update("next_check_at", now.Add(10*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		other, err := repository.New(tx).Policies.TakeDueSource(now.Add(time.Hour), source.CheckGap)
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
	second, err := r.TakeDueSource(now, source.CheckGap)
	if err != nil || second.ID != ids[1] {
		t.Fatal(second.ID, err)
	}
}
