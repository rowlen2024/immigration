//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  模型服务、编辑身份和生成执行器
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"sync"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

// Service 统一管理模型配置、调用计量和编辑辅助能力。
type Service struct {
	// repo 按请求访问模型设置和用量。
	repo *repository.AIRepo
	// vault 保护已保存的模型访问令牌。
	vault aigateway.Vault
	// gateway 复用进程启动时配置的模型连接。
	gateway ai.Gateway
	// limits 在所有业务场景间共享速率和并发限制。
	limits ai.Limits
	// ticketsMu 串行保护试连凭证的读取与消费。
	ticketsMu sync.Mutex
	// tickets 仅保存当前实例签发的试连凭证。
	tickets map[string]aiTicket
}

// New 绑定应用启动配置和模型仓储，供编辑与政策监测共用。
func New(repo *repository.AIRepo, cfg *config.Config) *Service {
	return &Service{
		repo:    repo,
		vault:   aigateway.Vault{Directory: "ai-secrets"},
		gateway: aigateway.NewClient(cfg.OpenAIProxyURL, cfg.Sub2APIInternalBaseURL),
		tickets: make(map[string]aiTicket),
	}
}

// generate 让正式建议和试跑使用相同的网关、配额与解析规则。
func (s *Service) generate(ctx context.Context, run ai.Run) (seo.Result, error) {
	system, user := seo.Prompt(run.Input, run.Scene, run.Common.Rules, run.Skill.Rules)
	if !ai.SafePrompt(user) {
		return seo.Result{}, ai.ErrBlocked
	}
	var result seo.Result
	id, err := s.complete(ctx, run, system, user, func(raw string) (string, error) {
		var err error
		result, err = seo.Parse(run.Input, raw)
		return result.Status, err
	})
	result.RequestID = id
	return result, err
}

// complete 让所有场景共享启动时配置的网关、并发窗口和每日计量。
func (s *Service) complete(ctx context.Context, run ai.Run, system, user string, parse func(string) (string, error)) (string, error) {
	executor := ai.Executor{
		Gateway: s.gateway,
		Vault:   s.vault,
		Limits:  &s.limits,
		Quota:   s.repo.ForRequest(ctx),
	}
	return executor.Complete(ctx, run, system, user, parse)
}

// ActiveUser 检查发起请求的账号是否仍然有效。
func (s *Service) ActiveUser(ctx context.Context, uid uint64) bool {
	active, err := s.repo.ForRequest(ctx).ActiveUser(uid)
	return err == nil && active
}
