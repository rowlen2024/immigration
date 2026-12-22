package service

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/writing"
)

// writingSave 只在同一事务中使用页面、导航和政策仓储。
type writingSave func(*repository.PageRepo, *repository.NavRepo, *repository.PolicyRepo) error

// writingService 协调任务与实际依赖，处理器和任务内部不再访问根服务容器。
type writingService struct {
	// tasks 归写作流程持有，不与试连、技能和政策核验共享任务状态。
	tasks writing.Store[writingWork]
	// models 复用已装配的网关、模型配置和调用额度。
	models *AIService
	// permissions 在授权检查时读取账号的当前有效权限。
	permissions func(uint64) ([]string, error)
	// page 读取编辑底稿，保存时另在事务内加锁。
	page func(context.Context, uint64, bool) (model.Page, error)
	// policies 按请求上下文提供检索与核验需要的政策仓储。
	policies func(context.Context) *repository.PolicyRepo
	// transaction 在同一事务中保存页面和替换引用。
	transaction func(writingSave) error
}

// writingTask 绑定写作材料与独立的任务存储。
type writingTask = writing.Task[writingWork]

// lockWriting 只为仍有权限的账号延长任务有效期。
func (s *writingService) lockWriting(ctx context.Context, uid uint64, id string) (*writingTask, error) {
	t, err := s.tasks.Lock(uid, id)
	if err != nil {
		return nil, err
	}
	if err := s.writingAccess(ctx, uid, t.Work.in); err != nil {
		t.Unlock()
		return nil, err
	}
	t.Touch()
	return t, nil
}

// writingView 生成当前版本的任务响应，已取消的任务不回传稿件。
func writingView(t *writingTask) dto.WritingTask {
	f, w := t.Flow, t.Work
	out := dto.WritingTask{
		TaskID:    t.ID,
		Revision:  strconv.FormatUint(f.Revision, 10),
		Part:      f.Part,
		Stage:     f.Stage,
		State:     f.State,
		Budget:    f.Budget,
		Calls:     f.Calls,
		Reason:    t.Reason,
		ExpiresAt: t.Expires,
	}
	if !f.ResumeAt.IsZero() {
		out.ResumeAt = &f.ResumeAt
	}
	if f.State == "cancelled" {
		return out
	}
	out.BodyApproved = f.Approved
	out.ArticleTitle = w.title
	for _, batch := range w.candidate {
		out.Blocks = append(out.Blocks, batch...)
	}
	out.Checks, out.Changes, out.Coverage, out.SEO = w.checks, w.changes, w.coverage, w.seo
	out.Issues = append(slices.Clone(w.gaps), w.issues...)
	if w.coverage == nil {
		out.Issues = append(out.Issues, w.questionDiagnostics(false)...)
	}
	out.Evidence = w.evidence()
	return out
}

// StartWriting 校验材料并按账号和请求编号创建或复用任务。
func (s *writingService) StartWriting(ctx context.Context, uid uint64, in dto.WritingInput) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if in.PartCount == 0 {
		in.PartCount = 1
	}
	if err := validateWritingInput(in); err != nil {
		return empty, err
	}
	flow, err := writing.NewFlow(in.Mode, in.PartCount, in.Budget)
	if err != nil {
		return empty, err
	}
	w := writingWork{
		in:        in,
		candidate: make([][]dto.WritingBlock, in.PartCount),
	}
	if in.Mode == "optimize" {
		w.original = [][]dto.WritingBlock{in.Blocks}
	}
	if seo.Sensitive(w.article()) {
		return empty, aiBlocked
	}
	if _, err = s.writingRun(ctx, uid, &w, flow.Stage); err != nil {
		return empty, err
	}
	t, created, err := s.tasks.Insert(uid, in.ClientRequestID, factDigest(in), w, flow)
	if err != nil {
		return empty, err
	}
	if !created {
		return s.GetWriting(ctx, uid, t.ID)
	}
	t.Lock()
	defer t.Unlock()
	return writingView(t), nil
}

// GetWriting 复查在途任务的材料和权限，已取消任务只返回状态。
func (s *writingService) GetWriting(ctx context.Context, uid uint64, id string) (dto.WritingTask, error) {
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return dto.WritingTask{}, err
	}
	defer t.Unlock()
	if t.Flow.State != "cancelled" {
		if _, err := s.writingRun(ctx, uid, &t.Work, t.Flow.Stage); err != nil {
			return dto.WritingTask{}, err
		}
	}
	return writingView(t), nil
}

// AddWritingPart 按底稿的批次顺序接收剩余正文，收齐后才能开始策划。
func (s *writingService) AddWritingPart(ctx context.Context, uid uint64, id string, rev uint64, part int, blocks []dto.WritingBlock) (dto.WritingTask, error) {
	var empty dto.WritingTask
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	defer t.Unlock()
	// 先在副本推进，正文校验失败时保留原版本和批次。
	f, w := t.Flow, &t.Work
	if err := f.AddPart(rev, part); err != nil {
		return empty, err
	}
	if err := validateWritingBlocks(w.original, blocks); err != nil {
		return empty, err
	}
	next := *w
	next.original = append(slices.Clone(w.original), blocks)
	if seo.Sensitive(next.article()) {
		return empty, aiBlocked
	}
	t.Flow, t.Work = f, next
	return writingView(t), nil
}

// CancelWriting 使在途请求失效，同时取消本次采用凭证。
func (s *writingService) CancelWriting(ctx context.Context, uid uint64, id string, rev uint64) (dto.WritingTask, error) {
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return dto.WritingTask{}, err
	}
	defer t.Unlock()
	if err = t.Flow.Cancel(rev); err != nil {
		return dto.WritingTask{}, err
	}
	if t.Stop != nil {
		t.Stop()
	}
	t.Adoption = nil
	t.Reason = "后续处理已停止，已发出的调用可能计费。"
	return writingView(t), nil
}

// StepWriting 领取一步并在模型返回后重新核对任务版本与依据。
func (s *writingService) StepWriting(ctx context.Context, uid uint64, id string, rev uint64, action string, extra int) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if (action != "continue" && action != "retry") || extra < 0 || extra > 6 || extra > 0 && action != "retry" {
		return empty, aiBadRequest
	}
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	f := t.Flow
	if extra > 0 {
		if f.Budget+extra > 128 {
			t.Unlock()
			return empty, aiBadRequest
		}
		if err := f.Extend(rev, extra); err != nil {
			t.Unlock()
			return empty, err
		}
		rev = f.Revision
	}
	step, err := f.Begin(rev, action == "retry", time.Now())
	if err != nil || t.Saved {
		t.Unlock()
		if err == nil {
			err = aiConflict
		}
		return empty, err
	}
	w := t.Work
	run, err := s.writingRun(ctx, uid, &w, step.Stage)
	if err != nil {
		t.Unlock()
		return empty, err
	}
	req, cancel := context.WithCancel(ctx)
	defer cancel()
	t.Flow, t.Stop, t.Reason, t.Adoption = f, cancel, "", nil
	t.Unlock()
	// 工作副本只在这一轮调用完成、重新校验证据和权限后才提交。
	daily := false
	run.DailyLimit = func() { daily = true }
	run.Reserved = func() {
		t.Lock()
		defer t.Unlock()
		if t.Flow.Charge(step) != nil {
			t.Flow.Calls++
		}
	}
	outcome, callErr := s.writeOnce(req, &w, step, run)
	t.Lock()
	defer t.Unlock()
	if !t.Flow.Current(step) {
		return empty, aiConflict
	}
	t.Stop = nil
	f = t.Flow
	if !f.Charged {
		if errors.Is(callErr, aiRateLimited) && !daily {
			until := s.models.limits.RetryAt(uid)
			if err := f.DeferStep(step, until); err != nil {
				return empty, err
			}
			t.Reason = "账号调用频率已达上限，将在下一可用时段继续。"
		} else {
			f.Revision++
			f.State = "failed"
			f.ResumeAt = time.Time{}
			t.Reason = "本次未发起模型请求，请检查配置或材料。"
			if daily {
				t.Reason = "今日额度已用完，任务已暂停。"
			}
		}
	} else {
		if callErr != nil {
			outcome = writing.Failed
			t.Reason = "本阶段未取得有效结果。已保留前序成果，请确认后再试。"
		}
		if err := f.Finish(step, outcome); err != nil {
			return empty, err
		}
	}
	if f.State == "ready" && f.Calls >= f.Budget {
		f.State = "failed"
		t.Reason = "已达本次预算，追加预算后才能继续。"
	}
	if f.State == "needs_review" {
		t.Reason = "尚有未覆盖或缺少依据的内容，已停止自动采用。"
	}
	if callErr != nil {
		w = t.Work
	}
	if _, err := s.writingRun(ctx, uid, &w, f.Stage); err != nil || time.Now().After(t.Expires) {
		t.Flow.State = "failed"
		t.Flow.Revision++
		if err == nil {
			err = aiConflict
		}
		return empty, err
	}
	// 仅在最终复核仍缺证、且账号和任务状态重新通过校验后记一次。
	if callErr == nil && f.State == "needs_review" && step.Part == w.in.PartCount && (step.Stage == "review" || step.Stage == "recheck") {
		w.queuePolicyResearch(s.policies(ctx))
	}
	t.Flow, t.Work = f, w
	t.Touch()
	return writingView(t), nil
}
