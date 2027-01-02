package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/service/ai"
)

// 纠错请求长于普通生成。四个联网名额在进程内共享，账号自己的低上限仍然生效。
type correctionWindow struct {
	mu     sync.Mutex
	active int
	resume time.Time
}

func (w *correctionWindow) acquire(now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.active >= 4 || now.Before(w.resume) {
		return false
	}
	w.active++
	return true
}

func (w *correctionWindow) release(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.active--
	if errors.Is(err, aigateway.ErrBusy) {
		w.resume = time.Now().Add(10 * time.Second)
	}
}

// CorrectionCall 按任务读取当前模型连接，与 SEO 共享密钥、并发窗口与日额度。
// reserve 绑定任务租约和请求预算，若任务已撤销则不再外发。
func (s *Service) CorrectionCall(ctx context.Context, userID uint64, system, user string, reserve, charged func() error) ([]byte, int, error) {
	repo := s.repo.ForRequest(ctx)
	cfg, err := repo.Settings(false)
	if err != nil {
		return nil, 0, err
	}
	if !cfg.Enabled || cfg.Protocol != "chat_completions" || !ai.ValidTimeout(cfg.TimeoutSeconds) || cfg.MaxConcurrent < 1 || cfg.PerMinute < 1 || cfg.PerDay < 1 {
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
	var responseErr error
	for {
		if s.corrections.acquire(time.Now()) {
			release, e := s.limits.Acquire(userID, cfg.MaxConcurrent, cfg.PerMinute)
			if e == nil {
				defer release()
				defer func() { s.corrections.release(responseErr) }()
				break
			}
			s.corrections.release(nil)
			if !errors.Is(e, ai.ErrRateLimited) {
				return nil, 0, e
			}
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
	// 先确认任务租约并占用任务预算，日额度不足时保留这次预算记录，但不外发。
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
	// 日额度已登记，即使接下来超时也保留这次用量。
	if err := charged(); err != nil {
		return nil, 0, err
	}
	// 正式任务和技能试跑都使用本次读取的配置，由网关为单次联网请求设置超时。
	req := ai.Request(cfg, secret, system, user, true)
	started := time.Now()
	var tokens int
	raw, err := s.gateway.ResearchResponse(ctx, req)
	responseErr = err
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
	if err == nil && (len(raw) == 0 || len(raw) > 6<<20 || bytes.Contains(raw, []byte(secret)) || tokens < 0 || tokens > 10000000) {
		err = aigateway.ErrResponse
	}
	slog.Info("政策纠错调用", "user", userID, "model", cfg.Model, "ms", time.Since(started).Milliseconds(), "tokens", tokens, "ok", err == nil)
	if err != nil {
		return nil, 0, err
	}
	return raw, tokens, nil
}
