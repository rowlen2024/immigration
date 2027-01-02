//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  统一执行模型调用、额度预占、解析与脱敏日志
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
)

// Gateway 由服务启动时注入，配置与调用使用同一套网络目标策略。
type Gateway interface {
	// ProxyAvailable 判断服务器是否配置了转发代理。
	ProxyAvailable() bool
	// InternalBaseURL 返回服务器预设的内网地址。
	InternalBaseURL() string
	// NormalizeTarget 按渠道和代理选择验证目标地址。
	NormalizeTarget(provider, rawBase string, useProxy bool) (string, error)
	// Complete 执行一次模型调用。
	Complete(context.Context, aigateway.Request) (aigateway.Response, error)
	// ResearchResponse 执行政策纠错的联网请求，调用方单独核对原文和引用。
	ResearchResponse(context.Context, aigateway.Request) ([]byte, error)
}

// DailyQuota 在请求所属的数据库会话内原子预占每日调用次数。
type DailyQuota interface {
	// Reserve 返回是否取得名额，发生存储错误时禁止外发。
	Reserve(user uint64, day string, limit int) (bool, error)
}

// Executor 按请求组装依赖，进程内限流状态由各场景共享。
type Executor struct {
	// Gateway 使用启动时配置的传输策略。
	Gateway Gateway
	// Vault 根据目标解密已保存的令牌。
	Vault aigateway.Vault
	// Limits 分配并发和分钟额度。
	Limits *Limits
	// Quota 记录跨进程共享的每日调用次数。
	Quota DailyQuota
}

// Run 绑定一次 SEO 建议或技能试跑的连接、额度、技能版本和页面材料。
type Run struct {
	// Failed 仅传递预占后失败的固定提示，不含请求或响应原文。
	Failed func(reason string)
	// Reserved 在每日额度预占成功后、外发之前通知任务已计费。
	Reserved func()
	// DailyLimit 仅在日额度耗尽时通知任务停止。
	DailyLimit func()
	// User 为发起操作的账号，由调用方绑定。
	User uint64
	// Kind 区分 SEO 建议与技能试跑。
	Kind string
	// Scene 标明调用所属的业务场景。
	Scene string
	// Settings 为本次执行绑定的模型配置。
	Settings model.AISettings
	// Common 为通用技能版本。
	Common model.AISkillVersion
	// Skill 为 SEO 优化技能版本。
	Skill model.AISkillVersion
	// Input 仅供 SEO 提示词和结果解析使用。
	Input seo.Input
	// DraftRevision 记录试跑的技能草稿修订号。
	DraftRevision uint64
}

// Generate 为 SEO 建议和技能试跑组装材料、预占额度并解析一次模型调用。
func (s Executor) Generate(ctx context.Context, run Run) (seo.Result, error) {
	system, user := seo.Prompt(run.Input, run.Scene, ExecutionRules(run.Common), ExecutionRules(run.Skill))
	if !safePrompt(user) {
		return seo.Result{}, ErrBlocked
	}
	cfg := run.Settings
	if !cfg.Enabled || cfg.Protocol != "chat_completions" || !ValidTimeout(cfg.TimeoutSeconds) {
		return seo.Result{}, ErrDisabled
	}
	// 已移除的服务器预设必须在解密或占用额度之前阻断调用。
	if base, err := s.Gateway.NormalizeTarget(cfg.Provider, cfg.BaseURL, cfg.UseProxy); err != nil || base != cfg.BaseURL {
		return seo.Result{}, ErrDisabled
	}
	token, err := s.Vault.Open(cfg.TokenCipher, Target(cfg))
	if err != nil {
		return seo.Result{}, GatewayError(err)
	}
	if err := CheckVisibleSettings(cfg, token); err != nil {
		return seo.Result{}, ErrDisabled
	}
	release, err := s.Limits.Acquire(run.User, cfg.MaxConcurrent, cfg.PerMinute)
	if err != nil {
		return seo.Result{}, err
	}
	defer release()
	today := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	ok, err := s.Quota.Reserve(run.User, today, cfg.PerDay)
	if err != nil {
		return seo.Result{}, err
	}
	if !ok {
		if run.DailyLimit != nil {
			run.DailyLimit()
		}
		return seo.Result{}, ErrRateLimited
	}
	if run.Reserved != nil {
		run.Reserved()
	}
	id := uuid.NewString()
	start := time.Now()
	out, err := s.Gateway.Complete(ctx, Request(cfg, token, system, user))
	var result seo.Result
	status, failure := "", ""
	received := err == nil
	if received {
		result, err = seo.Parse(run.Input, out.Content)
		status = result.Status
	}
	if err != nil {
		status = "error"
		var reason string
		failure, reason = callFailure(err, received)
		if run.Failed != nil {
			run.Failed(reason)
		}
	}
	slog.Info("AI 模型调用", "request_id", id, "user", run.User, "kind", run.Kind, "scene", run.Scene,
		"provider", cfg.Provider, "model", cfg.Model,
		"common_version", run.Common.Version, "skill_version", run.Skill.Version, "draft_revision", run.DraftRevision,
		"latency_ms", time.Since(start).Milliseconds(),
		"status", status, "failure", failure, "tokens", out.Tokens)
	if err != nil {
		return seo.Result{}, GatewayError(err)
	}
	result.RequestID = id
	return result, nil
}
