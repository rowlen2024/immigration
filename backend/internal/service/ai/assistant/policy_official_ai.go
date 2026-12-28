//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策自动核验的权限复查和模型计量
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"errors"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	policysvc "mygo-immigration/backend/internal/service/policy"
	"mygo-immigration/backend/internal/service/policy/maintenance"
)

// 两次请求独立构造消息，核对请求不接收第一次判定或理由。
// 复用站点凭据、限流和原子日计数。系统身份 0 不占用编辑的个人额度。
func (s *Service) AssessOfficial(ctx context.Context, settings maintenance.Authorization, previous *policy.Rule, sources []maintenance.Material, today string) (maintenance.Decision, error) {
	var empty maintenance.Decision
	if !settings.Enabled || settings.ModelDailyLimit <= 0 {
		return empty, ai.ErrDisabled
	}
	repo := s.repo.ForRequest(ctx)
	cfg, err := repo.Settings(false)
	if err != nil {
		return empty, err
	}
	if !cfg.Enabled || len(cfg.TokenCipher) == 0 || !aiModelName.MatchString(cfg.Model) || cfg.PerMinute < 1 {
		return empty, ai.ErrDisabled
	}
	cfg.PerDay = min(cfg.PerDay, settings.ModelDailyLimit)
	if cfg.PerDay < 2 {
		return empty, ai.ErrRateLimited
	}
	versions, err := s.activeWritingSkills(ctx, skills.Policy())
	if err != nil {
		return empty, err
	}
	run := ai.Run{
		User:     0,
		Kind:     "body",
		Settings: cfg,
		Common:   versions[writingCommonSkill],
		Skill:    versions["writing-review"],
	}
	return settings.Evaluate(previous, sources, today, func(system, user string, parse func(string) (string, error)) error {
		run.Scene = "policy-official-extract"
		if system == maintenance.VerifyInstruction {
			run.Scene = "policy-official-verify"
		}
		if err := s.waitOfficialTurn(ctx, cfg.PerMinute); err != nil {
			return err
		}
		active, err := repo.Settings(false)
		if err != nil {
			return err
		}
		current, err := policysvc.ActiveAutomation(repo.AutomationPolicies())
		if err != nil {
			return err
		}
		if !active.Enabled || active.Version != cfg.Version || !current.Allows(settings) {
			return ai.ErrDisabled
		}
		for _, src := range sources {
			if !current.TrustedURL(src.URL) {
				return ai.ErrDisabled
			}
		}
		// 两轮可能跨过限流等待，独立核验前重新核对首轮使用的技能版本。
		if system == maintenance.VerifyInstruction {
			if err := s.recheckPolicySkills(ctx, run); err != nil {
				return err
			}
		}
		// 网关会把解析失败映射成通用 502。保留本地受控的校验错误供维护队列区分，
		// 不把模型原始回答或上游错误写入状态。
		var validation error
		_, err = s.complete(ctx, run, system, user, func(raw string) (string, error) {
			var result string
			result, validation = parse(raw)
			return result, validation
		})
		if validation != nil {
			return validation
		}
		if err == nil && system == maintenance.VerifyInstruction {
			return s.recheckPolicyRun(ctx, run)
		}
		var e *ai.Error
		if errors.As(err, &e) && (e.Code == 503 || e.Code == 422) {
			return ai.ErrDisabled
		}
		return err
	})
}

// 一份新公告可能还需针对被替代文件再评估一次。低速配置要为同一任务的
// 后续请求等到下一个可用时隙，避免每轮都只完成前半程。complete 仍会原子占额。
func (s *Service) waitOfficialTurn(ctx context.Context, perMinute int) error {
	next := s.limits.SystemSlot(perMinute)
	if delay := time.Until(next); delay > 0 {
		if deadline, ok := ctx.Deadline(); !ok || !next.Before(deadline) {
			return ai.ErrRateLimited
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}
	return ctx.Err()
}
