package service

import "time"

// 一次推进最多发出一次模型调用。任务持有方串行修改流程，网络等待期间
// 只保留已领用的步骤。取消或旧响应不得覆盖新版本。
type writingFlow struct {
	mode, stage, state string
	revision           uint64
	part, parts        int
	calls, budget      int
	approved           bool
	needsRevision      bool
	charged            bool
	resumeAt           time.Time
}

type writingStep struct {
	revision uint64
	stage    string
	part     int
}

func newWritingFlow(mode string, parts, budget int) (writingFlow, error) {
	f := writingFlow{mode: mode, stage: "plan", state: "ready", revision: 1, part: 1, parts: parts, budget: budget}
	switch mode {
	case "seo":
		if parts != 1 || budget != 1 {
			return writingFlow{}, aiBadRequest
		}
		f.stage = "seo"
	case "create", "optimize":
		// 全局策划与 SEO 各一次。每批至少写、审各一次，最多再修、审各一次。
		if parts < 1 || mode == "create" && parts != 1 || budget < 4 ||
			parts > (budget-2)/2 || (budget-3)/4 >= parts {
			return writingFlow{}, aiBadRequest
		}
	default:
		return writingFlow{}, aiBadRequest
	}
	return f, nil
}

func (f *writingFlow) begin(rev uint64, retry bool, now time.Time) (writingStep, error) {
	if f.revision != rev || f.state != "ready" && f.state != "failed" && f.state != "waiting" {
		return writingStep{}, aiConflict
	}
	if (f.state == "failed") != retry {
		return writingStep{}, aiBadRequest
	}
	if f.resumeAt.After(now) || f.calls >= f.budget {
		return writingStep{}, aiRateLimited
	}
	f.state, f.charged = "running", false
	f.revision++
	return writingStep{f.revision, f.stage, f.part}, nil
}

func (f *writingFlow) current(s writingStep) bool {
	return f.state == "running" && s == (writingStep{f.revision, f.stage, f.part})
}

// 预占账户额度成功后、发往上游前记录一次。超时、取消或解析失败不退款。
func (f *writingFlow) charge(s writingStep) error {
	if !f.current(s) || f.charged {
		return aiConflict
	}
	f.calls++
	f.charged = true
	return nil
}

func (f *writingFlow) deferStep(s writingStep, until time.Time) error {
	if !f.current(s) || f.charged || until.IsZero() {
		return aiConflict
	}
	f.revision++
	f.state, f.resumeAt = "waiting", until
	return nil
}

func (f *writingFlow) cancel(rev uint64) error {
	if rev != f.revision {
		return aiConflict
	}
	switch f.state {
	case "uploading", "ready", "running", "waiting", "failed":
		f.revision++
		f.state, f.approved = "cancelled", false
		return nil
	}
	return aiConflict
}

// 每批覆盖须由独立校验得出。待修仅限可自动修正的问题，其他未决项
// 及全篇一致性检查失败直接停在待核稿，禁止把缺失答案改成导读通过。
type writingOutcome uint8

const (
	writingOK writingOutcome = iota + 1
	writingFixable
	writingBlocked
	writingFailed
)

func (f *writingFlow) finish(s writingStep, result writingOutcome) error {
	if !f.current(s) || !f.charged {
		return aiConflict
	}
	if result < writingOK || result > writingFailed ||
		result == writingFixable && s.stage != "review" && s.stage != "recheck" {
		return aiBadRequest
	}
	f.revision++
	f.resumeAt = time.Time{}
	switch result {
	case writingFailed:
		f.state = "failed"
		return nil
	case writingBlocked:
		f.state = "needs_review"
		return nil
	case writingFixable:
		if s.stage == "recheck" {
			f.state = "needs_review"
			return nil
		}
		f.needsRevision = true
	}

	f.state = "ready"
	if f.stage != "plan" && f.stage != "seo" && f.part < f.parts {
		f.part++
		return nil
	}
	f.part = 1
	switch f.stage {
	case "plan":
		f.stage = f.mode
	case "create", "optimize":
		f.stage = "review"
	case "review", "recheck":
		if f.needsRevision {
			f.needsRevision = false
			f.stage = "revise"
		} else {
			f.approved = true
			f.stage = "seo"
		}
	case "revise":
		f.stage = "recheck"
	case "seo":
		f.state = "done"
	}
	return nil
}

// 预算用尽后只有用户明确增补才允许额外请求。限额、权限和凭证仍须由
// 实际调用方重查。仅扩展当前任务，不改变账号或其他任务的限制。
func (f *writingFlow) extend(rev uint64, extra int) error {
	if f.revision != rev || f.state != "ready" && f.state != "failed" {
		return aiConflict
	}
	if extra < 1 || extra > int(^uint(0)>>1)-f.budget {
		return aiBadRequest
	}
	f.budget += extra
	f.revision++
	return nil
}
