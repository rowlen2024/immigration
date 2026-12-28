//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  回放写作任务的状态转换和预算边界
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/service/ai"
)

// executeWritingStep 模拟一次成功预占和模型应答。
func executeWritingStep(t *testing.T, f *Flow, want string, result Outcome) {
	t.Helper()
	step, err := f.Begin(f.Revision, f.State == "failed", 0, time.Now())
	if err != nil || step.Stage != want {
		t.Fatalf("expected %s, got %+v, err=%v", want, step, err)
	}
	if f.Charge(step) != nil || f.Finish(step, result) != nil {
		t.Fatalf("failed to complete %s", want)
	}
}

// TestWritingFlowShortDraft 覆盖短稿通过、修订和待核分支。
func TestWritingFlowShortDraft(t *testing.T) {
	for _, mode := range []string{"create", "optimize"} {
		for _, check := range []Outcome{OK, Fixable, Blocked} {
			f, err := NewFlow(mode, 1, 6)
			if err != nil {
				t.Fatal(err)
			}
			executeWritingStep(t, &f, "plan", OK)
			executeWritingStep(t, &f, mode, OK)
			executeWritingStep(t, &f, "review", check)
			if check == Blocked {
				if f.State != "needs_review" || f.Approved || f.Calls != 3 {
					t.Fatal(f)
				}
				if _, err = f.Begin(f.Revision, false, 0, time.Now()); err != ai.ErrConflict {
					t.Fatal(err)
				}
				continue
			}
			want := 4
			if check == Fixable {
				want = 6
				executeWritingStep(t, &f, "revise", OK)
				if f.Approved {
					t.Fatal("unreviewed revision")
				}
				executeWritingStep(t, &f, "recheck", OK)
			}
			if !f.Approved {
				t.Fatal("no approved body")
			}
			executeWritingStep(t, &f, "seo", OK)
			if f.Calls != want || f.State != "done" {
				t.Fatal(f)
			}
		}
	}
}

// TestWritingFlowLongDraft 验证多批次修订与复审。
func TestWritingFlowLongDraft(t *testing.T) {
	f, err := NewFlow("optimize", 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Begin(f.Revision, false, 0, time.Now()); err != ai.ErrConflict {
		t.Fatal("批次未齐就开始策划", err)
	}
	if f.AddPart(f.Revision, 3) != ai.ErrConflict || f.AddPart(f.Revision, 2) != nil || f.AddPart(f.Revision, 2) != ai.ErrConflict {
		t.Fatal("批次顺序或重复上传处理错误", f)
	}
	executeWritingStep(t, &f, "plan", OK)
	for _, stage := range []string{"optimize", "review", "revise", "recheck"} {
		for i := 1; i <= 2; i++ {
			if f.Part != i || f.Approved {
				t.Fatal(f)
			}
			r := OK
			if stage == "review" && i == 1 || stage == "recheck" && i == 2 {
				r = Fixable
			}
			executeWritingStep(t, &f, stage, r)
		}
	}
	if f.State != "needs_review" || f.Calls != 9 || f.Approved {
		t.Fatal(f)
	}
}

// TestWritingFlowManualReview 验证逐批复核手改稿，未通过时不改写、不生成 SEO。
func TestWritingFlowManualReview(t *testing.T) {
	for _, result := range []Outcome{OK, Fixable, Blocked} {
		f, err := NewFlow("review", 2, 4)
		if err != nil || f.AddPart(f.Revision, 2) != nil {
			t.Fatal(f, err)
		}
		executeWritingStep(t, &f, "plan", OK)
		executeWritingStep(t, &f, "review", result)
		if result != Blocked {
			if f.Part != 2 || f.Approved {
				t.Fatal(f)
			}
			executeWritingStep(t, &f, "review", OK)
		}
		if result != OK {
			if f.State != "needs_review" || f.Approved || f.Stage != "review" {
				t.Fatal(f)
			}
			continue
		}
		executeWritingStep(t, &f, "seo", OK)
		if f.State != "done" || !f.Approved || f.Calls != 4 {
			t.Fatal(f)
		}
	}
}

func TestRecheckCollectsAllBatchesWithoutApprovingOrRepeating(t *testing.T) {
	f := Flow{mode: "optimize", State: "ready", Stage: "recheck", Part: 1, Parts: 3, Budget: 14, Calls: 10}
	executeWritingStep(t, &f, "recheck", Fixable)
	if f.Part != 2 || f.State != "ready" || f.Approved {
		t.Fatal(f)
	}
	executeWritingStep(t, &f, "recheck", Failed)
	if f.Part != 2 || f.State != "failed" || f.Approved {
		t.Fatal(f)
	}
	executeWritingStep(t, &f, "recheck", OK)
	if f.Part != 3 || f.Approved {
		t.Fatal(f)
	}
	executeWritingStep(t, &f, "recheck", OK)
	if f.State != "needs_review" || f.Approved || f.Calls != f.Budget {
		t.Fatal(f)
	}
}

// TestWritingFlowQuotaAndCancellation 验证限频、取消与迟到计费。
func TestWritingFlowQuotaAndCancellation(t *testing.T) {
	now := time.Now()
	f, err := NewFlow("seo", 1, 1)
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
	if f.Cancel(f.Revision) != nil || f.Finish(late, OK) != ai.ErrConflict || f.Calls != 1 || f.State != "cancelled" {
		t.Fatal(f)
	}
}

// TestWritingFlowRetrySEO 验证补充预算后仅重试 SEO。
func TestWritingFlowRetrySEO(t *testing.T) {
	f, err := NewFlow("optimize", 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"plan", "optimize", "review"} {
		executeWritingStep(t, &f, stage, OK)
	}
	executeWritingStep(t, &f, "seo", Failed)
	if !f.Approved || f.State != "failed" {
		t.Fatal(f)
	}
	if _, err = f.Begin(f.Revision, true, 0, time.Now()); err != ai.ErrRateLimited {
		t.Fatal(err)
	}
	if _, err = f.Begin(f.Revision, false, 0, time.Now()); err != ai.ErrBadRequest {
		t.Fatal("unexpected implicit retry")
	}
	step, err := f.Begin(f.Revision, true, 1, time.Now())
	if err != nil || step.Stage != "seo" || f.Charge(step) != nil || f.Finish(step, OK) != nil {
		t.Fatal(f, err)
	}
	if f.State != "done" || f.Calls != 5 || !f.Approved {
		t.Fatal(f)
	}
}

// TestWritingFlowCancelExtendedRetry 验证追加预算失败不改变任务，在途取消精确匹配当前步骤。
func TestWritingFlowCancelExtendedRetry(t *testing.T) {
	f, err := NewFlow("seo", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Begin(f.Revision, false, 1, time.Now()); err != ai.ErrBadRequest {
		t.Fatal("继续操作不能追加预算", err)
	}
	executeWritingStep(t, &f, "seo", Failed)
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
	if f.Cancel(previous.Revision) != nil || f.Finish(step, OK) != ai.ErrConflict || f.Calls != 2 || f.State != "cancelled" {
		t.Fatal("取消未生效或迟到结果覆盖了取消", f)
	}
}

// TestWritingFlowBudgetBounds 检查不同任务的预算边界。
func TestWritingFlowBudgetBounds(t *testing.T) {
	for _, tc := range []struct {
		// mode 为任务模式。
		mode string
		// parts 和 budget 为批次与授权额度。
		parts, budget int
	}{
		{
			mode:   "unknown",
			parts:  1,
			budget: 4,
		},
		{
			mode:   "create",
			parts:  2,
			budget: 6,
		},
		{
			mode:   "optimize",
			parts:  0,
			budget: 4,
		},
		{
			mode:   "optimize",
			parts:  2,
			budget: 5,
		},
		{
			mode:   "create",
			parts:  1,
			budget: 7,
		},
		{
			mode:   "seo",
			parts:  1,
			budget: 2,
		},
		{
			mode:   "seo",
			parts:  2,
			budget: 1,
		},
		{
			mode:   "optimize",
			parts:  2,
			budget: 11,
		},
		{
			mode:   "review",
			parts:  2,
			budget: 3,
		},
		{
			mode:   "review",
			parts:  1,
			budget: 4,
		},
	} {
		if _, err := NewFlow(tc.mode, tc.parts, tc.budget); err != ai.ErrBadRequest {
			t.Fatal(tc)
		}
	}
	f, _ := NewFlow("seo", 1, 1)
	executeWritingStep(t, &f, "seo", OK)
	if f.Approved || f.State != "done" {
		t.Fatal("SEO cannot approve the body")
	}
}

// TestWritingFlowCancelInFlight 验证客户端可用领取前的版本取消正在进行的步骤。
func TestWritingFlowCancelInFlight(t *testing.T) {
	f, err := NewFlow("seo", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	observed := f.Revision
	step, err := f.Begin(observed, false, 0, time.Now())
	if err != nil || f.Cancel(observed) != nil || f.Current(step) || f.Cancel(observed) != ai.ErrConflict {
		t.Fatal(f, err)
	}
}
