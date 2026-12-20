package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

const AIMaxTimeoutSeconds = 120

func validAITimeout(seconds int) bool {
	return seconds >= 1 && seconds <= AIMaxTimeoutSeconds
}

func (s *AIService) aiSettingsView(m model.AISettings) dto.AISettings {
	return dto.AISettings{Version: m.Version, Enabled: m.Enabled, Provider: m.Provider, Protocol: m.Protocol,
		UseProxy: m.UseProxy, ProxyAvailable: s.gateway.ProxyAvailable(), Sub2APIInternalBaseURL: s.gateway.InternalBaseURL(),
		BaseURL: m.BaseURL, Model: m.Model, HasToken: len(m.TokenCipher) > 0, TimeoutSeconds: m.TimeoutSeconds,
		MaxConcurrent: m.MaxConcurrent, PerMinute: m.PerMinute, PerDay: m.PerDay, UpdatedBy: m.UpdatedBy, UpdatedAt: m.UpdatedAt}
}
func (s *AIService) Settings(ctx context.Context) (dto.AISettings, error) {
	m, err := s.repo.ForRequest(ctx).Settings(false)
	return s.aiSettingsView(m), err
}

func aiTarget(m model.AISettings) string { return m.Provider + "|" + m.Protocol + "|" + m.BaseURL }

func aiGatewayRequest(m model.AISettings, token, system, user string, bodyReview bool) aigateway.Request {
	return aigateway.Request{
		Provider: m.Provider, BaseURL: m.BaseURL, UseProxy: m.UseProxy, Model: m.Model, Token: token,
		System: system, User: user, BodyReview: bodyReview, Timeout: time.Duration(m.TimeoutSeconds) * time.Second,
	}
}

var aiModelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:@+-]{0,127}$`)
var aiTokenValue = regexp.MustCompile(`^[!-~]+$`)

// Model version dates (e.g. o3-2025-01-31) are not phone numbers.
// These two fields have a separate syntax check and are never editorial text.
var aiCredentialPattern = regexp.MustCompile(`(?i)(?:^|[./:@])(?:(?:sk|rk|pk|ghp|gho|glpat)[_-][a-z0-9_-]{8,}|bearer[a-z0-9._~-]{8,}|eyJ[\w-]+\.[\w-]+\.[\w-]+)`)

func checkVisibleSettings(m model.AISettings, token string) error {
	if aiCredentialPattern.MatchString(m.Model) || aiCredentialPattern.MatchString(m.BaseURL) ||
		(token != "" && (strings.Contains(m.Model, token) || strings.Contains(m.BaseURL, token))) {
		return &AIError{422, "请从模型 ID 和地址中移除凭据"}
	}
	return nil
}

func (s *AIService) candidate(old model.AISettings, c dto.AIConnection) (model.AISettings, error) {
	if c.Version == nil {
		return old, aiBadRequest
	}
	if old.Version != *c.Version {
		return old, aiConflict
	}
	if (c.Provider != "sub2api" && c.Provider != "openai") || c.Protocol != "chat_completions" ||
		!aiModelName.MatchString(c.Model) || !validAITimeout(c.TimeoutSeconds) {
		return old, aiBadRequest
	}
	// Omitting the optional field must not silently disable a saved OpenAI proxy.
	useProxy := c.Provider == old.Provider && old.UseProxy
	if c.UseProxy != nil {
		useProxy = *c.UseProxy
	}
	if useProxy && (c.Provider != "openai" || !s.gateway.ProxyAvailable()) {
		return old, &AIError{422, "仅 OpenAI 可使用已配置的服务器代理，请检查渠道和代理配置"}
	}
	base, err := s.gateway.NormalizeTarget(c.Provider, c.BaseURL, useProxy)
	if err != nil {
		return old, safeGatewayError(err)
	}
	next := old
	next.UseProxy = useProxy
	next.Provider, next.Protocol, next.BaseURL, next.Model, next.TimeoutSeconds = c.Provider, c.Protocol, base, c.Model, c.TimeoutSeconds
	switch c.TokenAction {
	case "keep":
		if c.Token != "" || len(old.TokenCipher) == 0 || aiTarget(next) != aiTarget(old) {
			return old, &AIError{422, "连接目标已变化或尚未配置，请提供新 Token"}
		}
	case "replace":
		if len(c.Token) > 4096 || !aiTokenValue.MatchString(c.Token) || strings.Contains(c.Token, "*") {
			return old, &AIError{422, "请提供有效的新 Token"}
		}
	default:
		return old, aiBadRequest
	}
	if err := checkVisibleSettings(next, c.Token); err != nil {
		return old, err
	}
	return next, nil
}

type aiTicket struct {
	uid     uint64
	hash    [32]byte
	expires time.Time
}

// Keep only a short-lived fingerprint, never the candidate Token. Changing
// limits or timeout does not affect the identity of a tested connection.
func candidateHash(m model.AISettings, c dto.AIConnection) [32]byte {
	b, _ := json.Marshal([]any{m.Version, aiTarget(m), m.UseProxy, m.Model, c.TokenAction, c.Token})
	return sha256.Sum256(b)
}

func (s *AIService) issueTicket(uid uint64, hash [32]byte) (string, time.Time) {
	s.ticketsMu.Lock()
	defer s.ticketsMu.Unlock()
	now := time.Now()
	for id, t := range s.tickets {
		if !now.Before(t.expires) {
			delete(s.tickets, id)
		}
	}
	id := uuid.NewString()
	expiry := now.Add(5 * time.Minute)
	s.tickets[id] = aiTicket{uid, hash, expiry}
	return id, expiry
}

func (s *AIService) consumeTicket(uid uint64, id string, hash [32]byte) bool {
	s.ticketsMu.Lock()
	defer s.ticketsMu.Unlock()
	ticket, ok := s.tickets[id]
	if !ok || ticket.uid != uid || ticket.hash != hash || !time.Now().Before(ticket.expires) {
		return false
	}
	delete(s.tickets, id)
	return true
}

func (s *AIService) TestSettings(ctx context.Context, uid uint64, c dto.AIConnection) (dto.AIConnectionTest, error) {
	var empty dto.AIConnectionTest
	old, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return empty, err
	}
	m, err := s.candidate(old, c)
	if err != nil {
		return empty, err
	}
	token := c.Token
	if c.TokenAction == "keep" {
		token, err = s.vault.Open(old.TokenCipher, aiTarget(old))
		if err != nil {
			return empty, safeGatewayError(err)
		}
	}
	if err := checkVisibleSettings(m, token); err != nil {
		return empty, err
	}
	release, err := s.limits.acquire(aiLimitKey{uid, true}, 1, 3)
	if err != nil {
		return empty, err
	}
	defer release()
	in := seo.Input{PageType: "default", Subject: "海岛图书馆借阅指南", Title: "海岛图书馆借书方法", Description: "本页介绍图书借阅和归还步骤。", Excerpt: "海岛图书馆介绍图书借阅和归还步骤。"}
	system, user := seo.Prompt(in, "seo-page", seo.Rules{Steps: "检查文案是否符合原稿。"}, seo.Rules{Requirements: "若原稿清晰，请保留。"})
	start := time.Now()
	out, err := s.gateway.Complete(ctx, aiGatewayRequest(m, token, system, user, false))
	if err == nil {
		_, err = seo.Parse(in, out.Content)
	}
	ms := time.Since(start).Milliseconds()
	slog.Info("AI 连接测试", "user", uid, "version", old.Version, "latency_ms", ms, "success", err == nil, "tokens", out.Tokens)
	if err != nil {
		return empty, safeGatewayError(err)
	}
	ticket, expiry := s.issueTicket(uid, candidateHash(m, c))
	return dto.AIConnectionTest{TestTicket: ticket, ExpiresAt: expiry, LatencyMS: ms, Message: "连接和结构化响应测试通过"}, nil
}

func (s *AIService) applySettings(uid uint64, old model.AISettings, in dto.AISettingsChange) (model.AISettings, error) {
	m, err := s.candidate(old, in.AIConnection)
	if err != nil {
		return old, err
	}
	if in.Enabled == nil || in.MaxConcurrent < 1 || in.MaxConcurrent > 2147483647 || in.PerMinute < 1 ||
		in.PerDay > 2147483647 || in.PerMinute > in.PerDay {
		return old, aiBadRequest
	}
	if in.TokenAction == "replace" || old.Model != m.Model || old.UseProxy != m.UseProxy || (!old.Enabled && *in.Enabled) {
		if !s.consumeTicket(uid, in.TestTicket, candidateHash(m, in.AIConnection)) {
			return old, &AIError{422, "请先测试当前连接，测试凭证可能已经过期"}
		}
	}
	// Detect a lost or mismatched volume before overwriting an existing credential.
	if len(old.TokenCipher) > 0 {
		oldToken, err := s.vault.Open(old.TokenCipher, aiTarget(old))
		if err != nil {
			return old, safeGatewayError(err)
		}
		if err := checkVisibleSettings(m, oldToken); err != nil {
			return old, err
		}
	}
	if in.TokenAction == "replace" {
		m.TokenCipher, err = s.vault.Seal(in.Token, aiTarget(m), len(old.TokenCipher) == 0)
		if err != nil {
			return old, safeGatewayError(err)
		}
	}
	m.Enabled, m.MaxConcurrent, m.PerMinute, m.PerDay = *in.Enabled, in.MaxConcurrent, in.PerMinute, in.PerDay
	return m, nil
}

func (s *AIService) ChangeSettings(ctx context.Context, uid uint64, in dto.AISettingsChange) (dto.AISettings, error) {
	var view dto.AISettings
	if in.Version == nil {
		return view, aiBadRequest
	}
	var fields []string
	err := s.repo.ForRequest(ctx).Tx(func(r *repository.AIRepo) error {
		old, err := r.Settings(true)
		if err != nil {
			return err
		}
		if old.Version != *in.Version {
			return aiConflict
		}
		next := old
		switch in.Action {
		case "disable", "clear_token":
			if in != (dto.AISettingsChange{AIConnection: dto.AIConnection{Version: in.Version}, Action: in.Action}) {
				return aiBadRequest
			}
			next.Enabled = false
			if in.Action == "clear_token" {
				next.TokenCipher = nil
			}
		case "apply":
			next, err = s.applySettings(uid, old, in)
			if err != nil {
				return err
			}
		default:
			return aiBadRequest
		}
		fields = aiChangedFields(old, next)
		next.Version++
		now := time.Now()
		next.UpdatedBy, next.UpdatedAt = uid, &now
		if err := r.UpdateSettings(&next); err != nil {
			return err
		}
		view = s.aiSettingsView(next)
		return nil
	})
	slog.Info("AI 设置操作", "user", uid, "version", *in.Version, "fields", fields, "success", err == nil)
	return view, err
}

func aiChangedFields(a, b model.AISettings) []string {
	var fields []string
	for name, changed := range map[string]bool{"enabled": a.Enabled != b.Enabled, "provider": a.Provider != b.Provider,
		"protocol": a.Protocol != b.Protocol, "base_url": a.BaseURL != b.BaseURL, "model": a.Model != b.Model,
		"use_proxy": a.UseProxy != b.UseProxy,
		"token":     string(a.TokenCipher) != string(b.TokenCipher), "timeout_seconds": a.TimeoutSeconds != b.TimeoutSeconds,
		"max_concurrent": a.MaxConcurrent != b.MaxConcurrent, "per_minute": a.PerMinute != b.PerMinute, "per_day": a.PerDay != b.PerDay} {
		if changed {
			fields = append(fields, name)
		}
	}
	return fields
}
