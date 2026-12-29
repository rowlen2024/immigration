//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 任务创建、调用计量与取消
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"strconv"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

// lockWriting 只为仍有权限的账号延长任务有效期。
func (s *Service) lockWriting(ctx context.Context, uid uint64, id string) (*seoTask, error) {
	t, err := s.tasks.Lock(uid, id)
	if err != nil {
		return nil, err
	}
	if err := s.writingAccess(ctx, uid, t.in); err != nil {
		t.Unlock()
		return nil, err
	}
	t.Touch()
	return t, nil
}

// writingView 生成当前版本的任务响应，仅完成的任务回传搜索优化结果。
func writingView(t *seoTask) dto.WritingTask {
	f := t.Flow
	out := dto.WritingTask{
		TaskID:    t.ID,
		Revision:  strconv.FormatUint(f.Revision, 10),
		Stage:     "seo",
		State:     f.State,
		Budget:    f.Budget,
		Calls:     f.Calls,
		Reason:    t.Reason,
		ExpiresAt: t.Expires,
		SEO:       t.seo,
	}
	if !f.ResumeAt.IsZero() {
		out.ResumeAt = &f.ResumeAt
	}
	return out
}

// StartWriting 校验材料并按账号和请求编号创建或复用任务。
func (s *Service) StartWriting(ctx context.Context, uid uint64, in dto.WritingInput) (dto.WritingTask, error) {
	var empty dto.WritingTask
	flow, err := NewFlow(in.Mode, in.Budget)
	if err != nil {
		return empty, err
	}
	if err := validateWritingInput(in); err != nil {
		return empty, err
	}
	if err := s.writingAccess(ctx, uid, in); err != nil {
		return empty, err
	}
	candidate := &seoTask{
		owner: uid,
		in:    in,
		Flow:  flow,
	}
	if _, err := s.writingRun(ctx, candidate); err != nil {
		return empty, err
	}
	t, created, err := s.tasks.insert(candidate)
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
		if _, err := s.writingRun(ctx, t); err != nil {
			return dto.WritingTask{}, err
		}
	}
	return writingView(t), nil
}

// CancelWriting 终止尚未完成的任务并使在途请求失效。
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
	t.Reason = "后续处理已停止，已发出的调用可能计费。"
	return writingView(t), nil
}

// StepWriting 生成一次 SEO 建议并在模型返回后重新核对权限和版本。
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
	if err != nil {
		t.Unlock()
		return empty, err
	}
	run, err := s.writingRun(ctx, t)
	if err != nil {
		t.Unlock()
		return empty, err
	}
	req, cancel := context.WithCancel(ctx)
	defer cancel()
	t.Flow, t.Stop, t.Reason = f, cancel, ""
	t.Unlock()
	// 等待模型期间允许取消任务，取回结果后须重新核对领取版本。
	daily := false
	var failure string
	run.Failed = func(reason string) { failure = reason }
	run.DailyLimit = func() { daily = true }
	run.Reserved = func() {
		t.Lock()
		defer t.Unlock()
		if t.Flow.Charge(step) != nil {
			t.Flow.Calls++
		}
	}
	result, callErr := s.deps.Models.Generate(req, run)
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
			if errors.Is(callErr, ai.ErrBlocked) {
				t.Reason = "发送前检查发现风险，本次未调用模型。请检查 SEO 材料中的敏感信息或网址。"
			}
			if daily {
				t.Reason = "今日额度已用完，任务已暂停。"
			}
		}
	} else {
		if callErr != nil {
			t.Reason = failure
			if t.Reason == "" {
				t.Reason = "本次 SEO 建议未能通过复核，请检查材料后再试。"
			}
		}
		if err := f.Finish(step, callErr == nil); err != nil {
			return empty, err
		}
	}
	// 网络等待期间账号、底稿、类目预览或技能版本都可能发生变化。
	if err = s.writingAccess(ctx, uid, t.in); err == nil {
		_, err = s.writingRun(ctx, t)
	}
	if err != nil || time.Now().After(t.Expires) {
		t.Flow.State = "failed"
		t.Flow.Revision++
		if err == nil {
			err = ai.ErrConflict
		}
		return empty, err
	}
	if f.State == "done" {
		t.seo = &result
	}
	t.Flow = f
	t.Touch()
	return writingView(t), nil
}
