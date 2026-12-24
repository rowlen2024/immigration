//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  管理写作任务的预算、取消、批次和阶段推进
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
	// mode 决定策划结束后进入创作、优化或直接审校。
	mode string
	// Stage 为当前模型步骤。
	Stage string
	// State 为任务对外状态。
	State string
	// Revision 每次领取、取消或提交步骤时递增。
	Revision uint64
	// Part 从一开始，表示当前批次。
	Part int
	// Parts 为任务的正文批次数。
	Parts int
	// Calls 为实际预占额度的调用次数。
	Calls int
	// Budget 为用户授权的本任务调用总上限。
	Budget int
	// Approved 仅在正文完整通过审核后置位。
	Approved bool
	// needsRevision 汇总同一轮各批次的修订要求。
	needsRevision bool
	// Charged 标记本步骤是否已成功预占日额度。
	Charged bool
	// ResumeAt 是分钟限流后最早的继续时间。
	ResumeAt time.Time
}

// Step 绑定领取时的任务版本，供计费和提交时识别迟到响应。
type Step struct {
	// revision 为领取成功后的版本。
	revision uint64
	// Stage 是本次请求执行的步骤。
	Stage string
	// Part 是请求处理的批次。
	Part int
}

// NewFlow 在任务创建边界校验批次与预算的组合。
func NewFlow(mode string, parts, budget int) (Flow, error) {
	f := Flow{
		mode:     mode,
		Stage:    "plan",
		State:    "ready",
		Revision: 1,
		Part:     1,
		Parts:    parts,
		Budget:   budget,
	}
	switch mode {
	case "seo":
		if parts != 1 || budget != 1 {
			return Flow{}, ai.ErrBadRequest
		}
		f.Stage = "seo"
	case "review":
		// 手动修订稿只检索一次、逐批审核，通过后再生成一次 SEO。
		if parts < 1 || budget != parts+2 {
			return Flow{}, ai.ErrBadRequest
		}
	case "create", "optimize":
		// 全局策划与 SEO 各一次。每批至少写、审各一次，最多再修、审各一次。
		if parts < 1 || mode == "create" && parts != 1 || budget < 4 ||
			parts > (budget-2)/2 || (budget-3)/4 >= parts {
			return Flow{}, ai.ErrBadRequest
		}
	default:
		return Flow{}, ai.ErrBadRequest
	}
	if parts > 1 {
		f.State = "uploading"
	}
	return f, nil
}

// AddPart 在工作副本上接收下一批，最后一批完成后从首批开始策划。
func (f *Flow) AddPart(rev uint64, part int) error {
	if f.State != "uploading" || f.Revision != rev || part != f.Part+1 {
		return ai.ErrConflict
	}
	f.Revision++
	f.Part = part
	if part == f.Parts {
		f.Part, f.State = 1, "ready"
	}
	return nil
}

// Begin 一次性领取当前步骤和本次重试授权的追加预算，失败不扣预算、不推进版本。
func (f *Flow) Begin(rev uint64, retry bool, extra int, now time.Time) (Step, error) {
	if f.Revision != rev || f.State != "ready" && f.State != "failed" && f.State != "waiting" {
		return Step{}, ai.ErrConflict
	}
	if (f.State == "failed") != retry || extra < 0 || extra > 6 || extra > 0 && (!retry || f.Budget > 128-extra) {
		return Step{}, ai.ErrBadRequest
	}
	if f.ResumeAt.After(now) || f.Calls >= f.Budget+extra {
		return Step{}, ai.ErrRateLimited
	}
	// 追加与领取只产生一个在途版本，客户端仍可凭此次请求携带的版本取消。
	f.Budget += extra
	f.State, f.Charged = "running", false
	f.Revision++
	return f.step(), nil
}

// step 只向当前任务签发一个步骤。
func (f *Flow) step() Step {
	return Step{
		revision: f.Revision,
		Stage:    f.Stage,
		Part:     f.Part,
	}
}

// Current 排除已取消、已提交或被新版本替代的步骤。
func (f *Flow) Current(s Step) bool {
	return f.State == "running" && s == f.step()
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
	case "uploading", "ready", "running", "waiting", "failed":
		f.Revision++
		f.State, f.Approved = "cancelled", false
		return nil
	}
	return ai.ErrConflict
}

// 每批覆盖须由独立校验得出。待修仅限可自动修正的问题，其他未决项
// 及全篇一致性检查失败直接停在待核稿，禁止把缺失答案改成导读通过。
type Outcome uint8

const (
	// OK 表示当前步骤已通过。
	OK Outcome = iota + 1
	// Fixable 表示本轮审核发现可自动修正的问题。
	Fixable
	// Blocked 表示有问题待人工核验。
	Blocked
	// Failed 表示调用或解析失败。
	Failed
)

// Finish 按实际审核结果推进批次和后续阶段。
func (f *Flow) Finish(s Step, result Outcome) error {
	if !f.Current(s) || !f.Charged {
		return ai.ErrConflict
	}
	if result < OK || result > Failed ||
		result == Fixable && s.Stage != "review" && s.Stage != "recheck" {
		return ai.ErrBadRequest
	}
	f.Revision++
	f.ResumeAt = time.Time{}
	switch result {
	case Failed:
		f.State = "failed"
		return nil
	case Blocked:
		f.State = "needs_review"
		return nil
	case Fixable:
		if s.Stage == "recheck" {
			f.State = "needs_review"
			return nil
		}
		f.needsRevision = true
	}

	f.State = "ready"
	if f.Stage != "plan" && f.Stage != "seo" && f.Part < f.Parts {
		f.Part++
		return nil
	}
	f.Part = 1
	switch f.Stage {
	case "plan":
		f.Stage = f.mode
	case "create", "optimize":
		f.Stage = "review"
	case "review", "recheck":
		switch {
		case f.needsRevision && f.mode == "review":
			// 汇总各批意见后交还编辑，手动修订稿未经授权不能进入自动改写。
			f.State = "needs_review"
		case f.needsRevision:
			f.needsRevision = false
			f.Stage = "revise"
		default:
			f.Approved = true
			f.Stage = "seo"
		}
	case "revise":
		f.Stage = "recheck"
	case "seo":
		f.State = "done"
	}
	return nil
}
