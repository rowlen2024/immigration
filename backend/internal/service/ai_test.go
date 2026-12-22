package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

func TestAIQuotasAndTickets(t *testing.T) {
	s := NewAIService(nil)
	key := aiLimitKey{user: 1}
	finish, err := s.limits.acquire(key, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.limits.acquire(key, 1, 2); err != aiRateLimited {
		t.Fatal("concurrent request allowed")
	}
	finish()
	if _, err := s.limits.acquire(key, 1, 1); err != aiRateLimited {
		t.Fatal("minute cap missed")
	}
	if _, err := s.limits.acquire(aiLimitKey{1, true}, 1, 3); err != nil {
		t.Fatal("connection test should have independent quota")
	}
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
	aiRequireCode(t, safeGatewayError(aigateway.ErrAuth), 503)
	aiRequireCode(t, safeGatewayError(aigateway.ErrTimeout), 504)
	aiRequireCode(t, safeGatewayError(aigateway.ErrResponse), 502)
}

func TestAIConnectionTimeout(t *testing.T) {
	s := NewAIService(nil)
	old := model.AISettings{Provider: "sub2api", Protocol: "chat_completions", BaseURL: "http://gateway.example:8080/v1", Model: "test", TokenCipher: []byte("fixture")}
	c := dto.AIConnection{Version: &old.Version, Provider: old.Provider, Protocol: old.Protocol, BaseURL: old.BaseURL, Model: old.Model, TokenAction: "keep"}
	for _, seconds := range []int{-1, 0, 1, 10, 12, 30, 31, 105, 119, 120, 121} {
		c.TimeoutSeconds = seconds
		next, err := s.candidate(old, c)
		if seconds < 1 || seconds > 120 {
			aiRequireCode(t, err, 400)
		} else if err != nil || next.TimeoutSeconds != seconds {
			t.Errorf("timeout %d: got %d, %v", seconds, next.TimeoutSeconds, err)
		}
	}
}

func TestAIConnectionBoundToTarget(t *testing.T) {
	s := NewAIService(nil)
	for _, base := range []string{"https://gateway.example/v1", "http://gateway.example/v1", "http://gateway.example:8080/v1"} {
		old := model.AISettings{Provider: "sub2api", Protocol: "chat_completions", BaseURL: base, Model: "test", TokenCipher: []byte("fixture")}
		c := dto.AIConnection{Version: &old.Version, Provider: old.Provider, Protocol: old.Protocol, Model: old.Model, TimeoutSeconds: 8}
		for _, target := range []string{"https://gateway.example/v1", "http://gateway.example/v1", "http://gateway.example:8080/v1"} {
			c.BaseURL, c.TokenAction, c.Token = target+"/", "keep", ""
			_, err := s.candidate(old, c)
			if target == base {
				if err != nil {
					t.Fatalf("same target %q: %v", base, err)
				}
				continue
			}
			aiRequireCode(t, err, 422)
			c.TokenAction, c.Token = "replace", "fixture-new-token"
			next, err := s.candidate(old, c)
			if err != nil || next.BaseURL != target || candidateHash(old, c) == candidateHash(next, c) {
				t.Errorf("connection test must be bound to target %q -> %q: %v", base, target, err)
			}
		}
	}
}

func TestAISettingsRejectCredentialsInVisibleFields(t *testing.T) {
	if err := checkVisibleSettings(model.AISettings{Model: "o3-2025-01-31", BaseURL: "https://sub2api-gateway.example/v1"}, "dummy-secret"); err != nil {
		t.Fatal("date in model name should be accepted", err)
	}
	for _, m := range []model.AISettings{
		{Model: "dummy-secret"}, {BaseURL: "https://gateway.example/v1/dummy-secret"},
		{Model: "sk-exampleonlytoken"}, {BaseURL: "https://gateway.example/sk-exampleonlytoken/v1"},
	} {
		aiRequireCode(t, checkVisibleSettings(m, "dummy-secret"), 422)
	}
}

func TestAIRouteSettings(t *testing.T) {
	const internal = "http://10.0.0.1:18080/v1"
	t.Setenv("AI_OPENAI_PROXY_URL", "http://user:fixture-secret@proxy.example:7890")
	t.Setenv("AI_SUB2API_INTERNAL_BASE_URL", internal+"/")
	s := New(&repository.Repository{}, config.Load()).AI
	old := model.AISettings{Provider: "openai", Protocol: "chat_completions", BaseURL: aigateway.OpenAIBase,
		Model: "test", TokenCipher: []byte("fixture"), UseProxy: true}
	view := s.aiSettingsView(old)
	raw, err := json.Marshal(view)
	if err != nil || !view.ProxyAvailable || !view.UseProxy || view.Sub2APIInternalBaseURL != internal ||
		strings.Contains(string(raw), "fixture") || strings.Contains(string(raw), "proxy.example") {
		t.Fatal("invalid public settings or exposed credentials")
	}
	in := dto.AIConnection{Version: &old.Version, Provider: old.Provider, Protocol: old.Protocol, Model: old.Model,
		BaseURL: old.BaseURL, TimeoutSeconds: 30, TokenAction: "keep"}
	kept, err := s.candidate(old, in)
	if err != nil || !kept.UseProxy {
		t.Fatalf("missing field changed saved proxy: %v", err)
	}
	direct := false
	in.UseProxy = &direct
	next, err := s.candidate(old, in)
	if err != nil || next.UseProxy || aiTarget(next) != aiTarget(old) || candidateHash(next, in) == candidateHash(kept, in) {
		t.Fatalf("proxy must bind test ticket but not invalidate stored key: %v", err)
	}
	in.Provider = "sub2api"
	_, err = s.candidate(old, in)
	aiRequireCode(t, err, 422) // Same URL, different provider: do not reuse the credential.
	in.BaseURL, in.TokenAction, in.Token, in.UseProxy = internal, "replace", "test-gateway-token", nil
	next, err = s.candidate(old, in)
	if err != nil || next.UseProxy || next.BaseURL != internal {
		t.Fatalf("switch to internal Sub2API: %v", err)
	}
	in.UseProxy = &old.UseProxy
	_, err = s.candidate(old, in)
	aiRequireCode(t, err, 422)
}

func TestPolicyMonitorRouteSettings(t *testing.T) {
	const internal = "http://10.0.0.1:18080/v1"
	t.Setenv("AI_OPENAI_PROXY_URL", "http://proxy.example:7890")
	t.Setenv("AI_SUB2API_INTERNAL_BASE_URL", internal+"/")
	policies := &repository.PolicyRepo{}
	web := New(&repository.Repository{Policies: policies}, config.Load()).AI
	// 独立运行监测的兼容入口也必须遵循同一套服务端预设。
	monitor := NewAIService(policies.AutomationAI())
	for _, tc := range []struct {
		provider, base string
		proxy          bool
	}{
		{"openai", aigateway.OpenAIBase, false},
		{"openai", aigateway.OpenAIBase, true},
		{"sub2api", "https://gateway.example/v1", false},
		{"sub2api", internal, false},
	} {
		for name, ai := range map[string]*AIService{"web": web, "monitor": monitor} {
			base, err := ai.gateway.NormalizeTarget(tc.provider, tc.base, tc.proxy)
			if err != nil || base != tc.base {
				t.Errorf("%s: %s proxy=%v target rejected: %v", name, tc.provider, tc.proxy, err)
			}
		}
	}
	// 显式传入的服务配置优先，撤销后不得从进程环境重新取得授权。
	disabled := New(&repository.Repository{}, &config.Config{}).AI
	if disabled.gateway.ProxyAvailable() || disabled.gateway.InternalBaseURL() != "" {
		t.Fatal("已撤销的服务端预设仍然生效")
	}
}

func TestAITrialGuards(t *testing.T) {
	st := skillState{
		row: model.AISkill{SkillKey: "writing-revise", ActiveVersion: 2, BaseVersion: 2, DraftRevision: 3,
			Draft: &seo.Rules{Steps: "草稿"},
			Tests: map[string]model.AITest{"writing-revise-revise-seo-news": {
				TestID: "in-progress", ActiveVersion: 2, DraftRevision: 3, SuiteVersion: writingSuiteVersion,
			}, "writing-revise-revise-seo-page": {
				TestID: "page", ActiveVersion: 2, DraftRevision: 3, SuiteVersion: writingSuiteVersion, Passed: true,
			}}},
		settings: model.AISettings{Enabled: true},
	}
	_, err := st.releaseTests([]string{"previous-test", "page"})
	aiRequireCode(t, err, 409)
	_, err = st.releaseTests([]string{"in-progress", "page"})
	aiRequireCode(t, err, 422)
	bad := seo.Result{
		Status: "suggested", Apply: &seo.Apply{Both: seo.Decision{Allowed: true}},
		Suggestion: &seo.Suggestion{Title: "海岛项目流程和材料", Description: "所有申请条件相同。"},
	}
	if passed, _ := checkWritingTrial("seo", "seo-category", bad, ""); passed {
		t.Fatal("contradiction passed the release check")
	}
}
