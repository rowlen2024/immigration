package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

type AIService struct {
	repo    *repository.AIRepo
	vault   aigateway.Vault
	gateway interface {
		Complete(context.Context, aigateway.Request) (aigateway.Response, error)
	}
	limits    aiLimits
	ticketsMu sync.Mutex
	tickets   map[string]aiTicket
}

func NewAIService(repo *repository.AIRepo) *AIService {
	return &AIService{repo: repo, vault: aigateway.Vault{Directory: "ai-secrets"}, gateway: aigateway.Client{},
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
		return &AIError{422, "请使用有效的公网 HTTP 或 HTTPS 地址，端口范围为 1–65535"}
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
	user          uint64
	kind, scene   string
	settings      model.AISettings
	common, skill model.AISkillVersion
	input         seo.Input
	draftRevision uint64
}

func (s *AIService) Suggest(ctx context.Context, uid uint64, scene string, in seo.Input) (seo.Result, error) {
	var empty seo.Result
	if err := validateAIInput(in, scene); err != nil {
		return empty, err
	}
	run := aiRun{user: uid, kind: "suggest", scene: scene, input: in}
	err := s.repo.ForRequest(ctx).Tx(func(r *repository.AIRepo) error {
		settings, err := r.Settings(false)
		if err != nil {
			return err
		}
		if !settings.Enabled {
			return aiDisabled
		}
		run.settings = settings
		rules, err := r.ActiveRules(scene)
		if err != nil {
			return err
		}
		for _, row := range rules {
			if row.SkillKey == commonSkill {
				run.common = row
			} else {
				run.skill = row
			}
		}
		if run.common.Version == 0 || run.skill.Version == 0 {
			return aiDisabled
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	if seo.Empty(in) {
		return seo.Result{RequestID: uuid.NewString(), Status: "needs_input", Reason: "请补充本页要解决的问题或一段相关内容。", Warnings: []string{}, Basis: []seo.Basis{}}, nil
	}
	return s.generate(ctx, run)
}

// Formal suggestions and trials share the same gateway, quota and result checks.
func (s *AIService) generate(ctx context.Context, run aiRun) (seo.Result, error) {
	var empty seo.Result
	cfg := run.settings
	if !cfg.Enabled || cfg.Provider != "sub2api" || cfg.Protocol != "chat_completions" ||
		!validAITimeout(cfg.TimeoutSeconds) || validateAIRules(run.common.Rules) != nil || validateAIRules(run.skill.Rules) != nil {
		return empty, aiDisabled
	}
	token, err := s.vault.Open(cfg.TokenCipher, aiTarget(cfg))
	if err != nil {
		return empty, safeGatewayError(err)
	}
	if err := checkVisibleSettings(cfg, token); err != nil {
		return empty, aiDisabled
	}
	system, user := seo.Prompt(run.input, run.scene, run.common.Rules, run.skill.Rules)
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
		return empty, aiRateLimited
	}
	id := uuid.NewString()
	start := time.Now()
	out, err := s.gateway.Complete(ctx, aigateway.Request{BaseURL: cfg.BaseURL, Model: cfg.Model, Token: token, System: system, User: user, Timeout: time.Duration(cfg.TimeoutSeconds) * time.Second})
	var result seo.Result
	if err == nil {
		result, err = seo.Parse(run.input, out.Content)
	}
	status := result.Status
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
	result.RequestID = id
	return result, nil
}
