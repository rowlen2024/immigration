//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策维护任务的租约、额度和重试上限回归
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
)

// TestPolicyAutomaticRetry 检查同材料的重试上限、变化后的重新领取以及额度暂停。
func TestPolicyAutomaticRetry(t *testing.T) {
	now := time.Date(2026, 12, 22, 4, 0, 0, 0, time.UTC)
	run := model.PolicyRun{}
	for _, err := range []error{ai.ErrRateLimited, ai.ErrDisabled} {
		if !Claim(&run, "same", 10, now) || len(run.LeaseToken) != 32 || !run.NextAttemptAt.Equal(now.Add(15*time.Minute)) {
			t.Fatal(run)
		}
		Retry(&run, err, now)
		delay := time.Hour
		if err == ai.ErrDisabled {
			delay = 6 * time.Hour
		}
		if run.Attempts != 0 || run.LeaseToken != "" || run.Status != "retrying" || !run.NextAttemptAt.Equal(now.Add(delay)) {
			t.Fatal(run)
		}
	}
	for i := 1; i <= 3; i++ {
		if !Claim(&run, "same", 10, now) {
			t.Fatal(run)
		}
		Retry(&run, ai.ErrBadRequest, now)
		if run.Attempts != i || run.LeaseToken != "" {
			t.Fatal(run)
		}
		if i < 3 && !run.NextAttemptAt.Equal(now.Add(time.Duration(i)*24*time.Hour)) {
			t.Fatal("未按连续失败次数推迟重试", run)
		}
	}
	if Claim(&run, "same", 10, now) || run.Status != "attention" || !Claim(&run, "new", 10, now) || run.Attempts != 0 {
		t.Fatal(run)
	}
	if Claim(&run, "new", 0, now) || run.LeaseToken != "" || run.Attempts != 0 || run.Status != "retrying" {
		t.Fatal("额度为零时不应发起模型核对或消耗重试次数", run)
	}
	Retry(&run, ai.ErrConflict, now)
	if run.Status != "attention" || run.Attempts != 3 || !run.NextAttemptAt.Equal(now.Add(7*24*time.Hour)) {
		t.Fatal("冲突必须停止自动尝试并安排一周后检查", run)
	}
}
