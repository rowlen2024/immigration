//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证模型调用的进程内限额
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import "testing"

// TestAIQuotas 验证并发、分钟窗口和试连互相独立。
func TestAIQuotas(t *testing.T) {
	var limits Limits

	finish, err := limits.Acquire(1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limits.Acquire(1, 1, 2); err != ErrRateLimited {
		t.Fatal("concurrent request allowed")
	}
	finish()
	if _, err := limits.Acquire(1, 1, 1); err != ErrRateLimited {
		t.Fatal("minute cap missed")
	}
	if _, err := limits.AcquireTest(1); err != nil {
		t.Fatal("connection test should have independent quota")
	}
}
