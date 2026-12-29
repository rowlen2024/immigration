//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  模型连接设置、业务错误及授权约束测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/servicetest"
)

func TestAIQuotasAndTickets(t *testing.T) {
	s := New(servicetest.DryRun(t).AI, config.Load())
	digest := candidateHash(model.AISettings{Version: 1}, dto.AIConnection{Token: "dummy"})
	id, _ := s.issueTicket(1, digest)
	if s.consumeTicket(2, id, digest) || !s.consumeTicket(1, id, digest) || s.consumeTicket(1, id, digest) {
		t.Fatal("ticket identity or reuse")
	}
	id, _ = s.issueTicket(1, digest)
	ticket := s.tickets[id]
	ticket.expires = time.Now().Add(-time.Minute)
	s.tickets[id] = ticket
	if s.consumeTicket(1, id, digest) {
		t.Fatal("expired ticket accepted")
	}
	aitest.RequireCode(t, ai.GatewayError(aigateway.ErrAuth), 503)
	aitest.RequireCode(t, ai.GatewayError(aigateway.ErrTimeout), 504)
	aitest.RequireCode(t, ai.GatewayError(aigateway.ErrResponse), 502)
}

func TestAIConnectionTimeout(t *testing.T) {
	s := New(servicetest.DryRun(t).AI, config.Load())
	old := model.AISettings{
		Provider:    "sub2api",
		Protocol:    "chat_completions",
		BaseURL:     "http://gateway.example:8080/v1",
		Model:       "test",
		TokenCipher: []byte("fixture"),
	}
	c := dto.AIConnection{
		Version:     &old.Version,
		Provider:    old.Provider,
		Protocol:    old.Protocol,
		BaseURL:     old.BaseURL,
		Model:       old.Model,
		TokenAction: "keep",
	}
	for _, seconds := range []int{-1, 0, 1, 10, 12, 30, 31, 105, 119, 120, 121} {
		c.TimeoutSeconds = seconds
		next, err := s.candidate(old, c)
		if seconds < 1 || seconds > 120 {
			aitest.RequireCode(t, err, 400)
		} else if err != nil || next.TimeoutSeconds != seconds {
			t.Errorf("timeout %d: got %d, %v", seconds, next.TimeoutSeconds, err)
		}
	}
}

func TestAIConnectionBoundToTarget(t *testing.T) {
	s := New(servicetest.DryRun(t).AI, config.Load())
	for _, base := range []string{"https://gateway.example/v1", "http://gateway.example/v1", "http://gateway.example:8080/v1"} {
		old := model.AISettings{
			Provider:    "sub2api",
			Protocol:    "chat_completions",
			BaseURL:     base,
			Model:       "test",
			TokenCipher: []byte("fixture"),
		}
		c := dto.AIConnection{
			Version:        &old.Version,
			Provider:       old.Provider,
			Protocol:       old.Protocol,
			Model:          old.Model,
			TimeoutSeconds: 8,
		}
		for _, target := range []string{"https://gateway.example/v1", "http://gateway.example/v1", "http://gateway.example:8080/v1"} {
			c.BaseURL, c.TokenAction, c.Token = target+"/", "keep", ""
			_, err := s.candidate(old, c)
			if target == base {
				if err != nil {
					t.Fatalf("same target %q: %v", base, err)
				}
				continue
			}
			aitest.RequireCode(t, err, 422)
			c.TokenAction, c.Token = "replace", "fixture-new-token"
			next, err := s.candidate(old, c)
			if err != nil || next.BaseURL != target || candidateHash(old, c) == candidateHash(next, c) {
				t.Errorf("connection test must be bound to target %q -> %q: %v", base, target, err)
			}
		}
	}
}

func TestAISettingsRejectCredentialsInVisibleFields(t *testing.T) {
	if err := ai.CheckVisibleSettings(model.AISettings{
		Model:   "o3-2025-01-31",
		BaseURL: "https://sub2api-gateway.example/v1",
	}, "dummy-secret"); err != nil {
		t.Fatal("date in model name should be accepted", err)
	}
	for _, m := range []model.AISettings{
		{Model: "dummy-secret"}, {BaseURL: "https://gateway.example/v1/dummy-secret"},
		{Model: "sk-exampleonlytoken"}, {BaseURL: "https://gateway.example/sk-exampleonlytoken/v1"},
	} {
		aitest.RequireCode(t, ai.CheckVisibleSettings(m, "dummy-secret"), 422)
	}
}

func TestAIRouteSettings(t *testing.T) {
	const internal = "http://10.0.0.1:18080/v1"
	t.Setenv("AI_OPENAI_PROXY_URL", "http://user:fixture-secret@proxy.example:7890")
	t.Setenv("AI_SUB2API_INTERNAL_BASE_URL", internal+"/")
	s := New(servicetest.DryRun(t).AI, config.Load())
	old := model.AISettings{
		Provider:    "openai",
		Protocol:    "chat_completions",
		BaseURL:     aigateway.OpenAIBase,
		Model:       "test",
		TokenCipher: []byte("fixture"),
		UseProxy:    true,
	}
	view := s.aiSettingsView(old)
	raw, err := json.Marshal(view)
	if err != nil || !view.ProxyAvailable || !view.UseProxy || view.Sub2APIInternalBaseURL != internal ||
		strings.Contains(string(raw), "fixture") || strings.Contains(string(raw), "proxy.example") {
		t.Fatal("invalid public settings or exposed credentials")
	}
	in := dto.AIConnection{
		Version:        &old.Version,
		Provider:       old.Provider,
		Protocol:       old.Protocol,
		Model:          old.Model,
		BaseURL:        old.BaseURL,
		TimeoutSeconds: 30,
		TokenAction:    "keep",
	}
	kept, err := s.candidate(old, in)
	if err != nil || !kept.UseProxy {
		t.Fatalf("missing field changed saved proxy: %v", err)
	}
	direct := false
	in.UseProxy = &direct
	next, err := s.candidate(old, in)
	if err != nil || next.UseProxy || ai.Target(next) != ai.Target(old) || candidateHash(next, in) == candidateHash(kept, in) {
		t.Fatalf("proxy must bind test ticket but not invalidate stored key: %v", err)
	}
	in.Provider = "sub2api"
	_, err = s.candidate(old, in)
	aitest.RequireCode(t, err, 422) // 即使模型地址相同，供应商变化后也不能复用旧凭据。
	in.BaseURL, in.TokenAction, in.Token, in.UseProxy = internal, "replace", "test-gateway-token", nil
	next, err = s.candidate(old, in)
	if err != nil || next.UseProxy || next.BaseURL != internal {
		t.Fatalf("switch to internal Sub2API: %v", err)
	}
	in.UseProxy = &old.UseProxy
	_, err = s.candidate(old, in)
	aitest.RequireCode(t, err, 422)
}

// TestAIModelRouteSettings 验证模型连接使用启动时生效的网络预设。
func TestAIModelRouteSettings(t *testing.T) {
	// internal 是试验用的服务器授权基址。
	const internal = "http://10.0.0.1:18080/v1"
	t.Setenv("AI_OPENAI_PROXY_URL", "http://proxy.example:7890")
	t.Setenv("AI_SUB2API_INTERNAL_BASE_URL", internal+"/")
	repos := servicetest.DryRun(t)
	web := New(repos.AI, config.Load())
	for _, tc := range []struct {
		provider, base string
		proxy          bool
	}{
		{"openai", aigateway.OpenAIBase, false},
		{"openai", aigateway.OpenAIBase, true},
		{"sub2api", "https://gateway.example/v1", false},
		{"sub2api", internal, false},
	} {
		base, err := web.gateway.NormalizeTarget(tc.provider, tc.base, tc.proxy)
		if err != nil || base != tc.base {
			t.Errorf("%s proxy=%v target rejected: %v", tc.provider, tc.proxy, err)
		}
	}
	// 显式传入的服务配置优先，撤销后不得从进程环境重新取得授权。
	disabled := New(repos.AI, &config.Config{})
	if disabled.gateway.ProxyAvailable() || disabled.gateway.InternalBaseURL() != "" {
		t.Fatal("已撤销的服务端预设仍然生效")
	}
}

func TestAITrialGuards(t *testing.T) {
	st := skillState{
		row: model.AISkill{
			SkillKey:      "writing-seo",
			ActiveVersion: 2,
			BaseVersion:   2,
			DraftRevision: 3,
			Draft:         &seo.Rules{Steps: "草稿"},
			Tests: map[string]model.AITest{
				"writing-seo-seo-seo-news": {
					TestID:        "in-progress",
					ActiveVersion: 2,
					DraftRevision: 3,
					SuiteVersion:  writingSuiteVersion,
				},
				"writing-seo-seo-seo-category": {
					TestID:        "category",
					ActiveVersion: 2,
					DraftRevision: 3,
					SuiteVersion:  writingSuiteVersion,
					Passed:        true,
				},
				"writing-seo-seo-seo-page": {
					TestID:        "page",
					ActiveVersion: 2,
					DraftRevision: 3,
					SuiteVersion:  writingSuiteVersion,
					Passed:        true,
				},
			},
		},
		settings: model.AISettings{Enabled: true},
	}
	_, err := st.releaseTests([]string{"page", "previous-test", "category"})
	aitest.RequireCode(t, err, 409)
	_, err = st.releaseTests([]string{"page", "in-progress", "category"})
	aitest.RequireCode(t, err, 422)
	bad := seo.Result{
		Status: "suggested",
		Basis:  []seo.Basis{{Source: "body", Quote: "各项目的办理要求可能不同"}},
		Apply: &seo.Apply{
			Both: seo.Decision{
				Allowed: true,
			},
		},
		Suggestion: &seo.Suggestion{
			Title:       "海岛项目流程和材料",
			Description: "所有申请条件相同。",
		},
	}
	if passed, _ := checkSEOTrial("seo-category", bad); passed {
		t.Fatal("contradiction passed the release check")
	}
}
