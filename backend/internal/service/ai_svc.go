package service

import (
	"context"
	"sync"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

type AIService struct {
	repo      *repository.AIRepo
	vault     aigateway.Vault
	gateway   ai.Gateway
	limits    ai.Limits
	ticketsMu sync.Mutex
	tickets   map[string]aiTicket
}

func NewAIService(repo *repository.AIRepo) *AIService {
	return newAIService(repo, config.Load())
}

func newAIService(repo *repository.AIRepo, cfg *config.Config) *AIService {
	return &AIService{
		repo:    repo,
		vault:   aigateway.Vault{Directory: "ai-secrets"},
		gateway: aigateway.NewClient(cfg.OpenAIProxyURL, cfg.Sub2APIInternalBaseURL),
		tickets: make(map[string]aiTicket),
	}
}

// AIError 保留现有处理器使用的错误类型。
type AIError = ai.Error

var (
	aiConflict    = ai.ErrConflict
	aiBadRequest  = ai.ErrBadRequest
	aiDisabled    = ai.ErrDisabled
	aiRateLimited = ai.ErrRateLimited
	aiNotFound    = ai.ErrNotFound
	aiBlocked     = ai.ErrBlocked
)

func validateAIInput(in seo.Input, scene string) error {
	if msg, unsafe := seo.Validate(in, scene); msg != "" {
		if unsafe {
			return &AIError{
				Code:    422,
				Message: msg,
			}
		}
		return &AIError{
			Code:    400,
			Message: msg,
		}
	}
	return nil
}

// generate 让正式建议和试跑使用相同的网关、配额与解析规则。
func (s *AIService) generate(ctx context.Context, run ai.Run) (seo.Result, error) {
	system, user := seo.Prompt(run.Input, run.Scene, run.Common.Rules, run.Skill.Rules)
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
func (s *AIService) complete(ctx context.Context, run ai.Run, system, user string, parse func(string) (string, error)) (string, error) {
	executor := ai.Executor{
		Gateway: s.gateway,
		Vault:   s.vault,
		Limits:  &s.limits,
		Quota:   s.repo.ForRequest(ctx),
	}
	return executor.Complete(ctx, run, system, user, parse)
}

// ActiveUser 检查发起请求的账号是否仍然有效。
func (s *AIService) ActiveUser(ctx context.Context, uid uint64) bool {
	active, err := s.repo.ForRequest(ctx).ActiveUser(uid)
	return err == nil && active
}
