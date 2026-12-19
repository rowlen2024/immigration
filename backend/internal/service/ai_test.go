package service

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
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
	old := model.AISettings{Provider: "sub2api", Protocol: "chat_completions", BaseURL: "http://gateway.example:8080/v1", Model: "test", TokenCipher: []byte("fixture")}
	c := dto.AIConnection{Version: &old.Version, Provider: old.Provider, Protocol: old.Protocol, BaseURL: old.BaseURL, Model: old.Model, TokenAction: "keep"}
	for _, seconds := range []int{-1, 0, 1, 12, 13, 30, 31} {
		c.TimeoutSeconds = seconds
		next, err := candidate(old, c)
		if seconds < 1 || seconds > 30 {
			aiRequireCode(t, err, 400)
		} else if err != nil || next.TimeoutSeconds != seconds {
			t.Errorf("timeout %d: got %d, %v", seconds, next.TimeoutSeconds, err)
		}
	}
}

func TestAIConnectionBoundToTarget(t *testing.T) {
	for _, base := range []string{"https://gateway.example/v1", "http://gateway.example/v1", "http://gateway.example:8080/v1"} {
		old := model.AISettings{Provider: "sub2api", Protocol: "chat_completions", BaseURL: base, Model: "test", TokenCipher: []byte("fixture")}
		c := dto.AIConnection{Version: &old.Version, Provider: old.Provider, Protocol: old.Protocol, Model: old.Model, TimeoutSeconds: 8}
		for _, target := range []string{"https://gateway.example/v1", "http://gateway.example/v1", "http://gateway.example:8080/v1"} {
			c.BaseURL, c.TokenAction, c.Token = target+"/", "keep", ""
			_, err := candidate(old, c)
			if target == base {
				if err != nil {
					t.Fatalf("same target %q: %v", base, err)
				}
				continue
			}
			aiRequireCode(t, err, 422)
			c.TokenAction, c.Token = "replace", "fixture-new-token"
			next, err := candidate(old, c)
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

func TestAITrialGuards(t *testing.T) {
	st := skillState{
		row: model.AISkill{SkillKey: "seo-news", ActiveVersion: 2, BaseVersion: 2, DraftRevision: 3,
			Draft: &seo.Rules{Steps: "草稿"},
			Tests: map[string]model.AITest{"news-deadline": {
				TestID: "in-progress", ActiveVersion: 2, DraftRevision: 3, SuiteVersion: aiSuiteVersion,
			}}},
		settings: model.AISettings{Enabled: true},
	}
	_, err := st.releaseTests([]string{"previous-test"})
	aiRequireCode(t, err, 409)
	_, err = st.releaseTests([]string{"in-progress"})
	aiRequireCode(t, err, 422)
	bad := seo.Result{
		Status: "suggested", Apply: &seo.Apply{Both: seo.Decision{Allowed: true}},
		Suggestion: &seo.Suggestion{Title: "海岛项目流程和材料", Description: "所有申请条件相同。"},
	}
	if passed, _ := checkAITrial("seo-category", bad); passed {
		t.Fatal("contradiction passed the release check")
	}
}
