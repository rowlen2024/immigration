//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  在当前请求内执行技能测试、独立取证并模拟写回
//
//  Date: 2026-12-30
//  Author: mixlinker

package correction

import (
	"context"
	"errors"
	"slices"
	"time"

	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// checkTrial 在模型调用前及每侧结果发送前重查授权、底稿和模型连接。
func (s *Service) checkTrial(ctx context.Context, t *skillTest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	projects, err := s.allowed(ctx, t.userID, true)
	if err != nil {
		return err
	}
	p, _, linked, err := trialSource(s.repo.Corrections(ctx), t, projects, false)
	if err != nil {
		return err
	}
	// 历史报告中的原稿不随当前文章变动。
	if t.TaskID == 0 && (linked != t.requiresProjects || snapshot.Page(p) != t.BaseRevision) {
		return errTrialRevision
	}
	settings, err := s.repo.AI.ForRequest(ctx).Settings(false)
	if err != nil {
		return err
	}
	if ai.ConnectionIdentity(settings) != t.connection {
		return errStale
	}
	return nil
}

// trialDocument 历史测试只取原始段落，不混入改后稿、旧建议或当前网页。
func (s *Service) trialDocument(ctx context.Context, p model.Page, task model.CorrectionTask) (*document, error) {
	if task.ID == 0 {
		return parse(p.Title, p.Content)
	}
	original, err := s.buildDetail(ctx, task, p, 0)
	if err != nil {
		return nil, err
	}
	if len(original.Lines) < 2 {
		return nil, invalidDocument()
	}
	return &document{
		lines:    original.Lines,
		textOnly: true,
	}, nil
}

// runSkillTest 仅解析和脱敏一次。首条消息返回底稿，后续只更新正在核查的一侧。
func (s *Service) runSkillTest(ctx context.Context, t *skillTest, p model.Page, task model.CorrectionTask, send func(TrialDetail) error) error {
	doc, err := s.trialDocument(ctx, p, task)
	if err != nil {
		return err
	}
	lines, limits, err := doc.masked()
	if err != nil {
		return err
	}
	in := ce.Input{
		Trial: true,
		Lines: lines,
		Date:  t.CheckDate,
	}
	if !p.CreatedAt.IsZero() {
		in.Published = p.CreatedAt.In(zone).Format(time.DateOnly)
	}
	if t.Active != nil {
		in.Rules, err = s.boundRules(ctx, t.ActiveVersion)
		if err != nil {
			return err
		}
	}
	if err = s.checkTrial(ctx, t); err != nil {
		return err
	}
	t.Lines = lines
	if err = send(t.TrialDetail); err != nil {
		return err
	}
	t.Lines = nil
	if t.Active != nil {
		if err = s.runTrialSide(ctx, t, t.Active, doc, in, limits, send); err != nil || t.Status != "running" {
			return err
		}
		// 生效版结果已送达，后续事件不重复发送材料。
		t.Active = nil
	}
	in.Rules = t.draftRules
	return s.runTrialSide(ctx, t, t.Draft, doc, in, limits, send)
}

// runTrialSide 两侧独立取证和计量。请求中断立即结束，单侧模型失败仍可测试另一侧。
func (s *Service) runTrialSide(parent context.Context, t *skillTest, side *TrialResult, doc *document, in ce.Input, limits []string, send func(TrialDetail) error) error {
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	side.Status, side.Message = "running", "核对底稿"
	if err := send(t.TrialDetail); err != nil {
		return err
	}
	call := s.stepCaller(t.userID, 0, stepCache{}, callSteps{
		check: func(ctx context.Context) error {
			return s.checkTrial(ctx, t)
		},
		reserve: func(ctx context.Context, stage string) error {
			side.Calls++
			side.Message = stage
			return nil
		},
		charged: func(ctx context.Context) error {
			side.Charged++
			return send(t.TrialDetail)
		},
		received: func(ctx context.Context, tokens int, next string) error {
			side.Tokens += tokens
			side.Message = next
			return send(t.TrialDetail)
		},
	})
	result, err := ce.Run(ctx, in, call)
	// 外发期间的撤权和版本变动优先于模型返回，不允许迟到响应写入对照。
	if check := s.checkTrial(parent, t); check != nil {
		err = check
	}
	switch {
	case parent.Err() != nil:
		return parent.Err()
	case errors.Is(err, forbidden), errors.Is(err, notFound):
		return err
	case errors.Is(err, errTrialRevision), errors.Is(err, errStale):
		t.Status = "expired"
		msg := "模型连接已更新，请重新测试。"
		if errors.Is(err, errTrialRevision) {
			msg = errTrialRevision.Message
		}
		side.Status, side.Message = t.Status, msg
		t.Draft.Status, t.Draft.Message = t.Status, msg
	case err != nil:
		side.Status, _, side.Message = failure(err)
	default:
		result = trialFindings(doc, result, limits)
		side.Result = &result
		side.Status, side.Message = "completed", ""
		if result.Partial {
			side.Status = "partial"
		}
	}
	if side == t.Draft && t.Status == "running" {
		t.Status = "completed"
	}
	return send(t.TrialDetail)
}

// trialFindings 分离终审和最终建议，安全写回被拦截的内容只记录限制。
func trialFindings(doc *document, result ce.Result, limits []string) ce.Result {
	// apply 只在局部副本中模拟替换。历史提取稿跳过网页和链接验证。
	result = doc.vetted(result)
	result.Limits = append(append([]string{}, limits...), result.Limits...)
	result.Partial = result.Partial || len(result.Limits) > 0
	result.Reviews = slices.DeleteFunc(result.Reviews, func(review ce.Review) bool {
		return review.Action == "keep" && !slices.ContainsFunc(result.Findings, func(f ce.Finding) bool {
			return f.Line == review.Line && f.Quote == review.Quote && f.Fix == review.Fix
		})
	})
	return result
}
