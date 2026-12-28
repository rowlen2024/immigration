package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/service/ai"
)

// ResearchGateway 分离可联网的 Responses 能力和普通对话，禁止在缺少工具时静默降级。
type ResearchGateway interface {
	ResearchResponse(context.Context, aigateway.Request) ([]byte, error)
}

// CorrectionCall 每轮重新核对渠道版本，共享写作的密钥、并发窗口与日额度。
// reserve 绑定任务租约和请求预算，若任务已撤销则不再外发。
func (s *Service) CorrectionCall(ctx context.Context, userID, version uint64, system, user string, web bool, reserve func() error) ([]byte, int, error) {
	repo := s.repo.ForRequest(ctx)
	cfg, err := repo.Settings(false)
	if err != nil {
		return nil, 0, err
	}
	if !cfg.Enabled || cfg.Protocol != "chat_completions" || !ai.ValidTimeout(cfg.TimeoutSeconds) || cfg.MaxConcurrent < 1 || cfg.PerMinute < 1 || cfg.PerDay < 1 {
		return nil, 0, ai.ErrDisabled
	}
	if version != cfg.Version {
		return nil, 0, ai.ErrConflict
	}
	client, ok := s.gateway.(ResearchGateway)
	if web && !ok {
		return nil, 0, ai.ErrDisabled
	}
	dest, err := s.gateway.NormalizeTarget(cfg.Provider, cfg.BaseURL, cfg.UseProxy)
	if err != nil || dest != cfg.BaseURL {
		return nil, 0, ai.ErrDisabled
	}
	secret, err := s.vault.Open(cfg.TokenCipher, ai.Target(cfg))
	if err != nil || secret == "" || ai.CheckVisibleSettings(cfg, secret) != nil {
		return nil, 0, ai.ErrDisabled
	}
	for {
		release, e := s.limits.Acquire(userID, cfg.MaxConcurrent, cfg.PerMinute)
		if e == nil {
			defer release()
			break
		}
		if !errors.Is(e, ai.ErrRateLimited) {
			return nil, 0, e
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	if err := reserve(); err != nil {
		return nil, 0, err
	}
	day := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	granted, err := repo.Reserve(userID, day, cfg.PerDay)
	if err != nil {
		return nil, 0, err
	}
	if !granted {
		return nil, 0, ai.ErrRateLimited
	}
	req := ai.Request(cfg, secret, system, user, true)
	ctx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()
	started := time.Now()
	var raw []byte
	var tokens int
	if web {
		raw, err = client.ResearchResponse(ctx, req)
		if err == nil {
			var u struct {
				Usage struct {
					Total int `json:"total_tokens"`
				} `json:"usage"`
			}
			if json.Unmarshal(raw, &u) != nil {
				return nil, 0, aigateway.ErrResponse
			}
			tokens = u.Usage.Total
		}
	} else {
		var out aigateway.Response
		out, err = s.gateway.Complete(ctx, req)
		raw = []byte(out.Content)
		if out.Tokens != nil {
			tokens = *out.Tokens
		}
	}
	if err == nil && (len(raw) == 0 || len(raw) > 6<<20 || bytes.Contains(raw, []byte(secret)) || tokens < 0 || tokens > 10000000) {
		err = aigateway.ErrResponse
	}
	slog.Info("政策纠错调用", "user", userID, "model", cfg.Model, "version", version, "web", web, "ms", time.Since(started).Milliseconds(), "tokens", tokens, "ok", err == nil)
	if err != nil {
		return nil, 0, err
	}
	return raw, tokens, nil
}
