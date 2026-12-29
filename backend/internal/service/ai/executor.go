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

// Call 提供模型连接、调用身份和计量回调，政策知识库只使用这些公共信息。
type Call struct {
	// Failed 仅传递预占后失败的固定提示，不含请求或响应原文。
	Failed func(reason string)
	// Reserved 在每日额度预占成功后、外发之前通知任务已计费。
	Reserved func()
	// DailyLimit 仅在日额度耗尽时通知任务停止。
	DailyLimit func()
	// User 为发起操作的账号，自动监测使用系统账号 0。
	User uint64
	// Kind 区分 SEO 建议、技能试跑和政策调用。
	Kind string
	// Scene 标明调用所属的业务场景。
	Scene string
	// Settings 为本次执行绑定的模型配置。
	Settings model.AISettings
}

// Run 只用于 SEO 建议和试跑，技能版本与页面材料均由 SEO 流程绑定。
type Run struct {
	// Call 为本次生成提供连接配置和额度。
	Call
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
	system, user := seo.Prompt(run.Input, run.Scene, run.Common.Rules, run.Skill.Rules)
	if !safePrompt(user) {
		return seo.Result{}, ErrBlocked
	}
	var result seo.Result
	// 只有 SEO 生成和试跑需要在日志中记录绑定的技能版本。
	logger := slog.With("common_version", run.Common.Version, "skill_version", run.Skill.Version, "draft_revision", run.DraftRevision)
	id, err := s.complete(ctx, run.Call, logger, system, user, func(raw string) (string, error) {
		var err error
		result, err = seo.Parse(run.Input, raw)
		return result.Status, err
	})
	result.RequestID = id
	return result, err
}

// CompletePolicy 直接使用知识库提供的政策提取或核验提示词及响应解析器。
func (s Executor) CompletePolicy(ctx context.Context, call Call, system, user string, parse func(string) (string, error)) (string, error) {
	call.Kind = "policy"
	return s.complete(ctx, call, slog.Default(), system, user, parse)
}

// complete 预占调用额度、发送一次请求，并按场景解析结果和记录用量。
func (s Executor) complete(ctx context.Context, run Call, logger *slog.Logger, system, user string, parse func(string) (string, error)) (string, error) {
	cfg := run.Settings
	if !cfg.Enabled || cfg.Protocol != "chat_completions" || !ValidTimeout(cfg.TimeoutSeconds) {
		return "", ErrDisabled
	}
	// 已移除的服务器预设必须在解密或占用额度之前阻断调用。
	if base, err := s.Gateway.NormalizeTarget(cfg.Provider, cfg.BaseURL, cfg.UseProxy); err != nil || base != cfg.BaseURL {
		return "", ErrDisabled
	}
	token, err := s.Vault.Open(cfg.TokenCipher, Target(cfg))
	if err != nil {
		return "", GatewayError(err)
	}
	if err := CheckVisibleSettings(cfg, token); err != nil {
		return "", ErrDisabled
	}
	release, err := s.Limits.Acquire(run.User, cfg.MaxConcurrent, cfg.PerMinute)
	if err != nil {
		return "", err
	}
	defer release()
	today := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	ok, err := s.Quota.Reserve(run.User, today, cfg.PerDay)
	if err != nil {
		return "", err
	}
	if !ok {
		if run.DailyLimit != nil {
			run.DailyLimit()
		}
		return "", ErrRateLimited
	}
	if run.Reserved != nil {
		run.Reserved()
	}
	id := uuid.NewString()
	start := time.Now()
	out, err := s.Gateway.Complete(ctx, Request(cfg, token, system, user, run.Kind == "policy"))
	status, failure := "", ""
	received := err == nil
	if received {
		status, err = parse(out.Content)
	}
	if err != nil {
		status = "error"
		var reason string
		failure, reason = callFailure(err, received)
		if run.Failed != nil {
			run.Failed(reason)
		}
	}
	logger.Info("AI 模型调用", "request_id", id, "user", run.User, "kind", run.Kind, "scene", run.Scene,
		"provider", cfg.Provider, "model", cfg.Model, "settings_version", cfg.Version,
		"latency_ms", time.Since(start).Milliseconds(),
		"status", status, "failure", failure, "tokens", out.Tokens)
	if err != nil {
		return "", GatewayError(err)
	}
	return id, nil
}
