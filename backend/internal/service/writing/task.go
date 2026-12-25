//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作任务创建、阶段推进与取消计量
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// lockWriting 只为仍有权限的账号延长任务有效期。
func (s *Service) lockWriting(ctx context.Context, uid uint64, id string) (*Task[writingWork], error) {
	t, err := s.tasks.Lock(uid, id)
	if err != nil {
		return nil, err
	}
	if err := s.writingAccess(ctx, uid, t.Work.in, t.Work.feedback); err != nil {
		t.Unlock()
		return nil, err
	}
	t.Touch()
	return t, nil
}

// writingView 生成当前版本的任务响应，已取消的任务不回传稿件。
func writingView(t *Task[writingWork]) dto.WritingTask {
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
func (s *Service) StartWriting(ctx context.Context, uid uint64, in dto.WritingInput) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if in.PartCount == 0 {
		in.PartCount = 1
	}
	if err := validateWritingInput(in); err != nil {
		return empty, err
	}
	flow, err := NewFlow(in.Mode, in.PartCount, in.Budget)
	if err != nil {
		return empty, err
	}
	w := writingWork{
		in:        in,
		candidate: make([][]dto.WritingBlock, in.PartCount),
	}
	if len(in.Blocks) > 0 {
		w.original = [][]dto.WritingBlock{in.Blocks}
	}
	digest := snapshot.Digest(in)
	if in.SourceReview != nil {
		if id, err := s.tasks.existing(uid, in.ClientRequestID, digest); err != nil {
			return empty, err
		} else if id != "" {
			return s.GetWriting(ctx, uid, id)
		}
		w.feedback, err = s.reviewSource(ctx, uid, in)
		if err != nil {
			return empty, err
		}
		if err := w.alignFeedback(); err != nil {
			return empty, err
		}
	}
	return s.registerWriting(ctx, uid, w, flow, digest)
}

// registerWriting 在对外提供任务编号之前校验材料、底稿、权限和模型配置。
func (s *Service) registerWriting(ctx context.Context, uid uint64, w writingWork, flow Flow, digest [32]byte) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if seo.Sensitive(w.article()) {
		return empty, ai.ErrBlocked
	}
	if _, err := s.writingRun(ctx, uid, &w, flow.Stage); err != nil {
		return empty, err
	}
	t, created, err := s.tasks.Insert(uid, w.in.ClientRequestID, digest, w, flow)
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
func (s *Service) GetWriting(ctx context.Context, uid uint64, id string) (dto.WritingTask, error) {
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
func (s *Service) AddWritingPart(ctx context.Context, uid uint64, id string, rev uint64, part int, blocks []dto.WritingBlock) (dto.WritingTask, error) {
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
	if err := next.alignFeedback(); err != nil {
		return empty, err
	}
	if seo.Sensitive(next.article()) {
		return empty, ai.ErrBlocked
	}
	t.Flow, t.Work = f, next
	return writingView(t), nil
}

// CancelWriting 使在途请求失效，同时取消本次采用凭证。
func (s *Service) CancelWriting(ctx context.Context, uid uint64, id string, rev uint64) (dto.WritingTask, error) {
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
	if t.Work.fromDatabase && t.Flow.Calls == 0 && t.Stop == nil {
		// 更新参考资料或关闭预览不占用正式任务名额。
		s.tasks.discard(t.ID)
	}
	return writingView(t), nil
}

// StepWriting 领取一步并在模型返回后重新核对任务版本与依据。
func (s *Service) StepWriting(ctx context.Context, uid uint64, id string, rev uint64, action string, extra int) (dto.WritingTask, error) {
	var empty dto.WritingTask
	if action != "continue" && action != "retry" {
		return empty, ai.ErrBadRequest
	}
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	f := t.Flow
	step, err := f.Begin(rev, action == "retry", extra, time.Now())
	// 原文记录独立于 SEO 建议。已登记的原文任务只能重试失败的 SEO 步骤。
	retrySEO := t.Work.fromDatabase && t.Flow.Approved && step.Stage == "seo" &&
		(t.Flow.State == "failed" || t.Flow.State == "waiting")
	if err != nil || t.Saved && !retrySEO {
		t.Unlock()
		if err == nil {
			err = ai.ErrConflict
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
	var failure string
	run.Stage, run.Part = step.Stage, step.Part
	run.Failed = func(reason string) { failure = reason }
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
		return empty, ai.ErrConflict
	}
	t.Stop = nil
	f = t.Flow
	if !f.Charged {
		if errors.Is(callErr, ai.ErrRateLimited) && !daily {
			until := s.deps.Models.RetryAt(uid)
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
			outcome = Failed
			t.Reason = failure
			if t.Reason == "" {
				t.Reason = "本步结果未能通过复核，请检查材料与政策依据后再试。"
			}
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
			err = ai.ErrConflict
		}
		return empty, err
	}
	// 仅在最终复核仍缺证、且账号和任务状态重新通过校验后记一次。
	if callErr == nil && f.State == "needs_review" && step.Part == w.in.PartCount && (step.Stage == "review" || step.Stage == "recheck") {
		if err := s.recordPendingReview(ctx, uid, &w, t.Expires); err != nil {
			t.Reason += "本次待核结果未写入审查历史，请保留当前核验结果。"
		}
		s.deps.QueueResearch(ctx, w.researchQuestions())
	}
	t.Flow, t.Work = f, w
	t.Touch()
	return writingView(t), nil
}
