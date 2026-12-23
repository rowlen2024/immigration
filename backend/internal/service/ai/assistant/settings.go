//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  模型运行配置、连接试验和应用凭证
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

func (s *Service) aiSettingsView(m model.AISettings) dto.AISettings {
	return dto.AISettings{
		Version:                m.Version,
		Enabled:                m.Enabled,
		Provider:               m.Provider,
		Protocol:               m.Protocol,
		UseProxy:               m.UseProxy,
		ProxyAvailable:         s.gateway.ProxyAvailable(),
		Sub2APIInternalBaseURL: s.gateway.InternalBaseURL(),
		BaseURL:                m.BaseURL,
		Model:                  m.Model,
		HasToken:               len(m.TokenCipher) > 0,
		TimeoutSeconds:         m.TimeoutSeconds,
		MaxConcurrent:          m.MaxConcurrent,
		PerMinute:              m.PerMinute,
		PerDay:                 m.PerDay,
		UpdatedBy:              m.UpdatedBy,
		UpdatedAt:              m.UpdatedAt,
	}
}
func (s *Service) Settings(ctx context.Context) (dto.AISettings, error) {
	m, err := s.repo.ForRequest(ctx).Settings(false)
	return s.aiSettingsView(m), err
}

var aiModelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:@+-]{0,127}$`)
var aiTokenValue = regexp.MustCompile(`^[!-~]+$`)

func (s *Service) candidate(old model.AISettings, c dto.AIConnection) (model.AISettings, error) {
	if c.Version == nil {
		return old, ai.ErrBadRequest
	}
	if old.Version != *c.Version {
		return old, ai.ErrConflict
	}
	if (c.Provider != "sub2api" && c.Provider != "openai") || c.Protocol != "chat_completions" ||
		!aiModelName.MatchString(c.Model) || !ai.ValidTimeout(c.TimeoutSeconds) {
		return old, ai.ErrBadRequest
	}
	// 未传可选字段时保留先前保存的 OpenAI 代理设置。
	useProxy := c.Provider == old.Provider && old.UseProxy
	if c.UseProxy != nil {
		useProxy = *c.UseProxy
	}
	if useProxy && (c.Provider != "openai" || !s.gateway.ProxyAvailable()) {
		return old, &ai.Error{
			Code:    422,
			Message: "仅 OpenAI 可使用已配置的服务器代理，请检查渠道和代理配置",
		}
	}
	base, err := s.gateway.NormalizeTarget(c.Provider, c.BaseURL, useProxy)
	if err != nil {
		return old, ai.GatewayError(err)
	}
	next := old
	next.UseProxy = useProxy
	next.Provider, next.Protocol, next.BaseURL, next.Model, next.TimeoutSeconds = c.Provider, c.Protocol, base, c.Model, c.TimeoutSeconds
	switch c.TokenAction {
	case "keep":
		if c.Token != "" || len(old.TokenCipher) == 0 || ai.Target(next) != ai.Target(old) {
			return old, &ai.Error{
				Code:    422,
				Message: "连接目标已变化或尚未配置，请提供新 Token",
			}
		}
	case "replace":
		if len(c.Token) > 4096 || !aiTokenValue.MatchString(c.Token) || strings.Contains(c.Token, "*") {
			return old, &ai.Error{
				Code:    422,
				Message: "请提供有效的新 Token",
			}
		}
	default:
		return old, ai.ErrBadRequest
	}
	if err := ai.CheckVisibleSettings(next, c.Token); err != nil {
		return old, err
	}
	return next, nil
}

type aiTicket struct {
	uid     uint64
	hash    [32]byte
	expires time.Time
}

// 只保留短时有效的连接指纹，不保存候选令牌。额度和超时不参与连接身份判定。
func candidateHash(m model.AISettings, c dto.AIConnection) [32]byte {
	b, _ := json.Marshal([]any{m.Version, ai.Target(m), m.UseProxy, m.Model, c.TokenAction, c.Token})
	return sha256.Sum256(b)
}

func (s *Service) issueTicket(uid uint64, hash [32]byte) (string, time.Time) {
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

func (s *Service) consumeTicket(uid uint64, id string, hash [32]byte) bool {
	s.ticketsMu.Lock()
	defer s.ticketsMu.Unlock()
	ticket, ok := s.tickets[id]
	if !ok || ticket.uid != uid || ticket.hash != hash || !time.Now().Before(ticket.expires) {
		return false
	}
	delete(s.tickets, id)
	return true
}

func (s *Service) TestSettings(ctx context.Context, uid uint64, c dto.AIConnection) (dto.AIConnectionTest, error) {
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
		token, err = s.vault.Open(old.TokenCipher, ai.Target(old))
		if err != nil {
			return empty, ai.GatewayError(err)
		}
	}
	if err := ai.CheckVisibleSettings(m, token); err != nil {
		return empty, err
	}
	release, err := s.limits.AcquireTest(uid)
	if err != nil {
		return empty, err
	}
	defer release()
	in := seo.Input{
		PageType:    "default",
		Subject:     "海岛图书馆借阅指南",
		Title:       "海岛图书馆借书方法",
		Description: "本页介绍图书借阅和归还步骤。",
		Excerpt:     "海岛图书馆介绍图书借阅和归还步骤。",
	}
	system, user := seo.Prompt(in, "seo-page", seo.Rules{Steps: "检查文案是否符合原稿。"}, seo.Rules{Requirements: "若原稿清晰，请保留。"})
	start := time.Now()
	out, err := s.gateway.Complete(ctx, ai.Request(m, token, system, user, false))
	if err == nil {
		_, err = seo.Parse(in, out.Content)
	}
	ms := time.Since(start).Milliseconds()
	slog.Info("AI 连接测试", "user", uid, "version", old.Version, "latency_ms", ms, "success", err == nil, "tokens", out.Tokens)
	if err != nil {
		return empty, ai.GatewayError(err)
	}
	ticket, expiry := s.issueTicket(uid, candidateHash(m, c))
	return dto.AIConnectionTest{
		TestTicket: ticket,
		ExpiresAt:  expiry,
		LatencyMS:  ms,
		Message:    "连接和结构化响应测试通过",
	}, nil
}

func (s *Service) applySettings(uid uint64, old model.AISettings, in dto.AISettingsChange) (model.AISettings, error) {
	m, err := s.candidate(old, in.AIConnection)
	if err != nil {
		return old, err
	}
	if in.Enabled == nil || in.MaxConcurrent < 1 || in.MaxConcurrent > 2147483647 || in.PerMinute < 1 ||
		in.PerDay > 2147483647 || in.PerMinute > in.PerDay {
		return old, ai.ErrBadRequest
	}
	if in.TokenAction == "replace" || old.Model != m.Model || old.UseProxy != m.UseProxy || (!old.Enabled && *in.Enabled) {
		if !s.consumeTicket(uid, in.TestTicket, candidateHash(m, in.AIConnection)) {
			return old, &ai.Error{
				Code:    422,
				Message: "请先测试当前连接，测试凭证可能已经过期",
			}
		}
	}
	// 覆盖原凭据前检查密钥卷是否缺失或不匹配。
	if len(old.TokenCipher) > 0 {
		oldToken, err := s.vault.Open(old.TokenCipher, ai.Target(old))
		if err != nil {
			return old, ai.GatewayError(err)
		}
		if err := ai.CheckVisibleSettings(m, oldToken); err != nil {
			return old, err
		}
	}
	if in.TokenAction == "replace" {
		m.TokenCipher, err = s.vault.Seal(in.Token, ai.Target(m), len(old.TokenCipher) == 0)
		if err != nil {
			return old, ai.GatewayError(err)
		}
	}
	m.Enabled, m.MaxConcurrent, m.PerMinute, m.PerDay = *in.Enabled, in.MaxConcurrent, in.PerMinute, in.PerDay
	return m, nil
}

func (s *Service) ChangeSettings(ctx context.Context, uid uint64, in dto.AISettingsChange) (dto.AISettings, error) {
	var view dto.AISettings
	if in.Version == nil {
		return view, ai.ErrBadRequest
	}
	var fields []string
	err := s.repo.ForRequest(ctx).Tx(func(r *repository.AIRepo) error {
		old, err := r.Settings(true)
		if err != nil {
			return err
		}
		if old.Version != *in.Version {
			return ai.ErrConflict
		}
		next := old
		switch in.Action {
		case "disable", "clear_token":
			if in != (dto.AISettingsChange{
				AIConnection: dto.AIConnection{Version: in.Version},
				Action:       in.Action,
			}) {
				return ai.ErrBadRequest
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
			return ai.ErrBadRequest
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
	for name, changed := range map[string]bool{
		"enabled":         a.Enabled != b.Enabled,
		"provider":        a.Provider != b.Provider,
		"protocol":        a.Protocol != b.Protocol,
		"base_url":        a.BaseURL != b.BaseURL,
		"model":           a.Model != b.Model,
		"use_proxy":       a.UseProxy != b.UseProxy,
		"token":           string(a.TokenCipher) != string(b.TokenCipher),
		"timeout_seconds": a.TimeoutSeconds != b.TimeoutSeconds,
		"max_concurrent":  a.MaxConcurrent != b.MaxConcurrent,
		"per_minute":      a.PerMinute != b.PerMinute,
		"per_day":         a.PerDay != b.PerDay,
	} {
		if changed {
			fields = append(fields, name)
		}
	}
	return fields
}
