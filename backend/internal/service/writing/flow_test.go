//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证 SEO 任务的状态转换和预算边界
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/service/ai"
)

// failSEO 模拟一次已预占日额度、模型请求失败的任务。
func failSEO(t *testing.T, f *Flow) {
	t.Helper()
	step, err := f.Begin(f.Revision, false, 0, time.Now())
	if err != nil || f.Charge(step) != nil || f.Finish(step, false) != nil || f.State != "failed" {
		t.Fatal("无法模拟 SEO 请求失败", f, err)
	}
}

// TestWritingFlowQuotaAndCancellation 验证限频、取消与迟到计费。
func TestWritingFlowQuotaAndCancellation(t *testing.T) {
	now := time.Now()
	f, err := NewFlow("seo", 1)
	if err != nil {
		t.Fatal(err)
	}
	rev := f.Revision
	step, err := f.Begin(rev, false, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Begin(rev, false, 0, now); err != ai.ErrConflict {
		t.Fatal("duplicate step")
	}
	if err = f.DeferStep(step, now.Add(time.Minute)); err != nil || f.Calls != 0 {
		t.Fatal(f, err)
	}
	if _, err = f.Begin(f.Revision, false, 0, now); err != ai.ErrRateLimited {
		t.Fatal(err)
	}
	late, err := f.Begin(f.Revision, false, 0, now.Add(time.Minute))
	if err != nil || f.Charge(step) != ai.ErrConflict || f.Charge(late) != nil || f.Charge(late) != ai.ErrConflict {
		t.Fatal(f, err)
	}
	if f.DeferStep(late, now) != ai.ErrConflict {
		t.Fatal("refunded a sent call")
	}
	if f.Cancel(f.Revision) != nil || f.Finish(late, true) != ai.ErrConflict || f.Calls != 1 || f.State != "cancelled" {
		t.Fatal(f)
	}
}

// TestWritingFlowRetrySEO 验证 SEO 任务补充预算后可以重试。
func TestWritingFlowRetrySEO(t *testing.T) {
	f, err := NewFlow("seo", 1)
	if err != nil {
		t.Fatal(err)
	}
	failSEO(t, &f)
	if _, err = f.Begin(f.Revision, true, 0, time.Now()); err != ai.ErrRateLimited {
		t.Fatal(err)
	}
	if _, err = f.Begin(f.Revision, false, 0, time.Now()); err != ai.ErrBadRequest {
		t.Fatal("unexpected implicit retry")
	}
	step, err := f.Begin(f.Revision, true, 1, time.Now())
	if err != nil || f.Charge(step) != nil || f.Finish(step, true) != nil {
		t.Fatal(f, err)
	}
	if f.State != "done" || f.Calls != 2 {
		t.Fatal(f)
	}
}

// TestWritingFlowCancelExtendedRetry 验证追加预算失败不改变任务，在途取消精确匹配当前步骤。
func TestWritingFlowCancelExtendedRetry(t *testing.T) {
	f, err := NewFlow("seo", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Begin(f.Revision, false, 1, time.Now()); err != ai.ErrBadRequest {
		t.Fatal("继续操作不能追加预算", err)
	}
	failSEO(t, &f)
	previous := f
	for _, extra := range []int{-1, 7} {
		if _, err = f.Begin(f.Revision, true, extra, time.Now()); err != ai.ErrBadRequest || f != previous {
			t.Fatal("非法预算改变了任务", f, err)
		}
	}
	atLimit := previous
	atLimit.Budget = 128
	if _, err = atLimit.Begin(atLimit.Revision, true, 1, time.Now()); err != ai.ErrBadRequest {
		t.Fatal("超出任务预算上限", err)
	}
	step, err := f.Begin(previous.Revision, true, 1, time.Now())
	if err != nil || f.Revision != previous.Revision+1 || f.Budget != 2 {
		t.Fatal(f, err)
	}
	if f.Cancel(previous.Revision-1) != ai.ErrConflict || !f.Current(step) || f.Charge(step) != nil {
		t.Fatal("过期取消干扰了当前重试", f)
	}
	if f.Cancel(previous.Revision) != nil || f.Finish(step, true) != ai.ErrConflict || f.Calls != 2 || f.State != "cancelled" {
		t.Fatal("取消未生效或迟到结果覆盖了取消", f)
	}
}

// TestWritingFlowCancelInFlight 验证客户端可用领取前的版本取消正在进行的步骤。
func TestWritingFlowCancelInFlight(t *testing.T) {
	f, err := NewFlow("seo", 1)
	if err != nil {
		t.Fatal(err)
	}
	observed := f.Revision
	step, err := f.Begin(observed, false, 0, time.Now())
	if err != nil || f.Cancel(observed) != nil || f.Current(step) || f.Cancel(observed) != ai.ErrConflict {
		t.Fatal(f, err)
	}
}
