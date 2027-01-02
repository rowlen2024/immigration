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
	// 正式纠错与各账号的试跑共用上游联网名额。
	corrections correctionWindow
	// ticketsMu 串行保护试连凭证的读取与消费。
	ticketsMu sync.Mutex
	// tickets 仅保存当前实例签发的试连凭证。
	tickets map[string]aiTicket
}

// New 绑定应用启动配置和模型仓储，供 SEO 优化、政策纠错、知识库提取和自动监测共用。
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
	return s.executor(ctx).Generate(ctx, run)
}

// executor 为当前请求绑定数据库会话，所有场景共享模型网关和进程内额度。
func (s *Service) executor(ctx context.Context) ai.Executor {
	return ai.Executor{
		Gateway: s.gateway,
		Vault:   s.vault,
		Limits:  &s.limits,
		Quota:   s.repo.ForRequest(ctx),
	}
}

// ActiveUser 检查发起请求的账号是否仍然有效。
func (s *Service) ActiveUser(ctx context.Context, uid uint64) bool {
	active, err := s.repo.ForRequest(ctx).ActiveUser(uid)
	return err == nil && active
}
