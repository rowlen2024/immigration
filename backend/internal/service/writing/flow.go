//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  管理 SEO 任务的预算、计费、重试与取消
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"time"

	"mygo-immigration/backend/internal/service/ai"
)

// 一次推进最多发出一次模型调用。任务持有方串行修改流程，网络等待期间
// 只保留已领用的步骤。取消或旧响应不得覆盖新版本。
type Flow struct {
	// State 为任务对外状态。
	State string
	// Revision 每次领取、取消或提交步骤时递增。
	Revision uint64
	// Calls 为实际预占额度的调用次数。
	Calls int
	// Budget 为用户授权的本任务调用总上限。
	Budget int
	// Charged 标记本步骤是否已成功预占日额度。
	Charged bool
	// ResumeAt 是分钟限流后最早的继续时间。
	ResumeAt time.Time
}

// Step 绑定领取时的任务版本，供计费和提交时识别迟到响应。
type Step uint64

// NewFlow 在任务入口核对模式及首次调用预算。
func NewFlow(mode string, budget int) (Flow, error) {
	if mode != "seo" || budget != 1 {
		return Flow{}, ai.ErrBadRequest
	}
	return Flow{
		State:    "ready",
		Revision: 1,
		Budget:   budget,
	}, nil
}

// Begin 一次性领取当前步骤和本次重试授权的追加预算，失败不扣预算、不推进版本。
func (f *Flow) Begin(rev uint64, retry bool, extra int, now time.Time) (Step, error) {
	if f.Revision != rev || f.State != "ready" && f.State != "failed" && f.State != "waiting" {
		return 0, ai.ErrConflict
	}
	if (f.State == "failed") != retry || extra < 0 || extra > 6 || extra > 0 && (!retry || f.Budget > 128-extra) {
		return 0, ai.ErrBadRequest
	}
	if f.ResumeAt.After(now) || f.Calls >= f.Budget+extra {
		return 0, ai.ErrRateLimited
	}
	// 追加与领取只产生一个在途版本，客户端仍可凭此次请求携带的版本取消。
	f.Budget += extra
	f.State, f.Charged = "running", false
	f.Revision++
	return Step(f.Revision), nil
}

// Current 排除已取消、已提交或被新版本替代的步骤。
func (f *Flow) Current(s Step) bool {
	return f.State == "running" && s == Step(f.Revision)
}

// 预占账户额度成功后、发往上游前记录一次。超时、取消或解析失败不退款。
func (f *Flow) Charge(s Step) error {
	if !f.Current(s) || f.Charged {
		return ai.ErrConflict
	}
	f.Calls++
	f.Charged = true
	return nil
}

// DeferStep 仅推迟未扣费的请求。
func (f *Flow) DeferStep(s Step, until time.Time) error {
	if !f.Current(s) || f.Charged || until.IsZero() {
		return ai.ErrConflict
	}
	f.Revision++
	f.State, f.ResumeAt = "waiting", until
	return nil
}

// Cancel 终止尚可继续的任务，使迟到响应失效。
func (f *Flow) Cancel(rev uint64) error {
	// 在途请求的客户端只见过领取步骤前的版本。
	if rev != f.Revision && !(f.State == "running" && rev == f.Revision-1) {
		return ai.ErrConflict
	}
	switch f.State {
	case "ready", "running", "waiting", "failed":
		f.Revision++
		f.State = "cancelled"
		return nil
	}
	return ai.ErrConflict
}

// Finish 根据模型调用是否成功结束本次 SEO 生成。
func (f *Flow) Finish(s Step, success bool) error {
	if !f.Current(s) || !f.Charged {
		return ai.ErrConflict
	}
	f.Revision++
	f.ResumeAt = time.Time{}
	if success {
		f.State = "done"
	} else {
		f.State = "failed"
	}
	return nil
}
