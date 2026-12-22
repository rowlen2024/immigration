package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

type AIService struct {
	writing writingStore
	repo    *repository.AIRepo
	vault   aigateway.Vault
	gateway interface {
		ProxyAvailable() bool
		InternalBaseURL() string
		NormalizeTarget(provider, rawBase string, useProxy bool) (string, error)
		Complete(context.Context, aigateway.Request) (aigateway.Response, error)
	}
	limits    aiLimits
	ticketsMu sync.Mutex
	tickets   map[string]aiTicket
}

func NewAIService(repo *repository.AIRepo) *AIService {
	return newAIService(repo, config.Load())
}

func newAIService(repo *repository.AIRepo, cfg *config.Config) *AIService {
	return &AIService{repo: repo, vault: aigateway.Vault{Directory: "ai-secrets"},
		gateway: aigateway.NewClient(cfg.OpenAIProxyURL, cfg.Sub2APIInternalBaseURL),
		tickets: make(map[string]aiTicket)}
}

type AIError struct {
	Code    int
	Message string
}

func (e *AIError) Error() string { return e.Message }

var (
	aiConflict    = &AIError{409, "版本已变更，请重新加载并核对修改"}
	aiBadRequest  = &AIError{400, "参数不完整或格式不正确"}
	aiDisabled    = &AIError{503, "文案助手未启用或配置不完整，可继续手动编辑"}
	aiRateLimited = &AIError{429, "调用过于频繁或已达今日上限，请稍后手动重试"}
	aiNotFound    = &AIError{404, "技能或版本不存在"}
	aiBlocked     = &AIError{422, "请移除敏感信息或不安全内容"}
)

func safeGatewayError(err error) error {
	switch {
	case errors.Is(err, aigateway.ErrAuth), errors.Is(err, aigateway.ErrVault):
		return &AIError{503, "模型凭据不可用，请联系管理员检查连接和密钥卷"}
	case errors.Is(err, aigateway.ErrTarget):
		return &AIError{422, "请检查模型渠道和基址。Sub2API 仅支持公网地址或服务器预设的内网地址，OpenAI 仅支持官方 HTTPS 地址"}
	case errors.Is(err, aigateway.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return &AIError{504, "模型响应超时，请稍后重试"}
	case errors.Is(err, aigateway.ErrBusy):
		return aiRateLimited
	default:
		return &AIError{502, "未得到有效的模型结果，请检查模型和协议"}
	}
}

func (s *AIService) ActiveUser(ctx context.Context, uid uint64) bool {
	active, err := s.repo.ForRequest(ctx).ActiveUser(uid)
	return err == nil && active
}

type aiWindow struct {
	starts []time.Time
	busy   int
}
type aiLimitKey struct {
	user           uint64
	connectionTest bool
}
type aiLimits struct {
	mu      sync.Mutex
	windows map[aiLimitKey]*aiWindow
}

func (l *aiLimits) acquire(key aiLimitKey, concurrent, perMinute int) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows == nil {
		l.windows = make(map[aiLimitKey]*aiWindow)
	}
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	for k, w := range l.windows {
		for len(w.starts) > 0 && w.starts[0].Before(cutoff) {
			w.starts = w.starts[1:]
		}
		if len(w.starts) == 0 && w.busy == 0 {
			delete(l.windows, k)
		}
	}
	w := l.windows[key]
	if w == nil {
		w = &aiWindow{}
		l.windows[key] = w
	}
	if w.busy >= concurrent || len(w.starts) >= perMinute {
		return nil, aiRateLimited
	}
	w.starts = append(w.starts, now)
	w.busy++
	return func() { l.mu.Lock(); w.busy--; l.mu.Unlock() }, nil
}

func validateAIInput(in seo.Input, scene string) error {
	if msg, unsafe := seo.Validate(in, scene); msg != "" {
		if unsafe {
			return &AIError{422, msg}
		}
		return &AIError{400, msg}
	}
	return nil
}

type aiRun struct {
	reserved      func()
	dailyLimit    func()
	user          uint64
	kind, scene   string
	settings      model.AISettings
	common, skill model.AISkillVersion
	input         seo.Input
	draftRevision uint64
}

// Formal suggestions and trials share the same gateway, quota and result checks.
func (s *AIService) generate(ctx context.Context, run aiRun) (seo.Result, error) {
	system, user := seo.Prompt(run.input, run.scene, run.common.Rules, run.skill.Rules)
	var result seo.Result
	id, err := s.complete(ctx, run, system, user, func(raw string) (string, error) {
		var err error
		result, err = seo.Parse(run.input, raw)
		return result.Status, err
	})
	result.RequestID = id
	return result, err
}

func (s *AIService) complete(ctx context.Context, run aiRun, system, user string, parse func(string) (string, error)) (string, error) {
	const empty = ""
	cfg := run.settings
	if !cfg.Enabled || cfg.Protocol != "chat_completions" ||
		!validAITimeout(cfg.TimeoutSeconds) || validateAIRules(run.common.Rules) != nil || validateAIRules(run.skill.Rules) != nil {
		return empty, aiDisabled
	}
	// A removed server preset must stop the request before decrypting or reserving quota.
	if base, err := s.gateway.NormalizeTarget(cfg.Provider, cfg.BaseURL, cfg.UseProxy); err != nil || base != cfg.BaseURL {
		return empty, aiDisabled
	}
	token, err := s.vault.Open(cfg.TokenCipher, aiTarget(cfg))
	if err != nil {
		return empty, safeGatewayError(err)
	}
	if err := checkVisibleSettings(cfg, token); err != nil {
		return empty, aiDisabled
	}
	release, err := s.limits.acquire(aiLimitKey{user: run.user}, cfg.MaxConcurrent, cfg.PerMinute)
	if err != nil {
		return empty, err
	}
	defer release()
	today := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	ok, err := s.repo.ForRequest(ctx).Reserve(run.user, today, cfg.PerDay)
	if err != nil {
		return empty, err
	}
	if !ok {
		if run.dailyLimit != nil {
			run.dailyLimit()
		}
		return empty, aiRateLimited
	}
	if run.reserved != nil {
		run.reserved()
	}
	id := uuid.NewString()
	start := time.Now()
	out, err := s.gateway.Complete(ctx, aiGatewayRequest(cfg, token, system, user, run.kind == "body"))
	status := ""
	if err == nil {
		status, err = parse(out.Content)
	}
	if err != nil {
		status = "error"
	}
	slog.Info("AI 文案调用", "request_id", id, "user", run.user, "kind", run.kind, "scene", run.scene,
		"provider", cfg.Provider, "model", cfg.Model, "settings_version", cfg.Version, "common_version", run.common.Version,
		"skill_version", run.skill.Version, "draft_revision", run.draftRevision, "latency_ms", time.Since(start).Milliseconds(),
		"status", status, "tokens", out.Tokens)
	if err != nil {
		return empty, safeGatewayError(err)
	}
	return id, nil
}
