//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策模型的独立额度与运行配置集成测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/automationtest"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/extraction"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/servicetest"
)

func officialTestSources(t *testing.T) []maintenance.Material {
	t.Helper()
	t.Setenv("AI_POLICY_SOURCE_URLS", policytest.OfficialURL)
	return []maintenance.Material{{
		URL:   policytest.OfficialURL,
		Title: "培训报名公告",
		Text:  policytest.OfficialText,
	}}
}

func TestOfficialMinuteLimit(t *testing.T) {
	s := New(servicetest.DryRun(t).AI, config.Load())
	release, err := s.limits.Acquire(0, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	release()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if !errors.Is(s.waitOfficialTurn(ctx, 1), ai.ErrRateLimited) {
		t.Fatal("任务超时前无法继续，应错峰重试")
	}
	if err := s.waitOfficialTurn(ctx, 2); err != nil {
		t.Fatal(err)
	}
}

type fakeOfficialGateway struct {
	aigateway.Client
	requests  []aigateway.Request
	err       error
	onExtract func()
}

func (g *fakeOfficialGateway) Complete(_ context.Context, r aigateway.Request) (aigateway.Response, error) {
	g.requests = append(g.requests, r)
	if r.System == maintenance.ExtractInstruction {
		if g.onExtract != nil {
			g.onExtract()
		}
		return aigateway.Response{Content: policytest.OfficialCreate}, g.err
	}
	return aigateway.Response{Content: policytest.OfficialVerify}, g.err
}

// officialTestGateway 复用模型设置和试连流程，按政策请求类型返回测试响应。
func officialTestGateway(t *testing.T, r *repository.PolicyRepo) (*Service, *fakeOfficialGateway) {
	t.Helper()
	s, _ := seoTestGateway(t, r.AutomationAI())
	g := &fakeOfficialGateway{}
	s.gateway = g
	return s, g
}

// TestPolicyCallsWithoutSkillsMySQL 验证取证和核验无需任何技能记录，仍受模型配置版本约束。
func TestPolicyCallsWithoutSkillsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	sources := officialTestSources(t)
	policies := repository.New(tx).Policies
	s, g := officialTestGateway(t, policies)
	ctx := t.Context()
	// editor 为发起手动提取的账号，和自动监测的系统身份分开计量。
	const editor = 71944
	// 在隔离测试库的回滚事务中移除全部技能，覆盖连技能快照都不存在的场景。
	if err := tx.Exec("DELETE FROM ai_skill_versions").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("DELETE FROM ai_skills").Error; err != nil {
		t.Fatal(err)
	}
	// accept 模拟已成功解析政策提取响应。
	accept := func(string) (string, error) { return "proposal", nil }
	if _, err := s.ExtractPolicy(ctx, editor, extraction.Instruction, "材料", accept); err != nil {
		t.Fatal(err)
	}
	if out, err := s.AssessOfficial(ctx, activeAutomation(t, policies), nil, sources, policytest.OfficialDay); err != nil || out.Action != "create" || len(g.requests) != 3 {
		t.Fatal(out, err, len(g.requests))
	}
	if g.requests[0].System != extraction.Instruction || g.requests[1].System != maintenance.ExtractInstruction || g.requests[2].System != maintenance.VerifyInstruction {
		t.Fatal("手动提取、自动提取和独立核验必须使用各自的政策提示词")
	}
	// 响应返回时配置已经变更，不能将旧配置的结果交给编辑。
	id, err := s.ExtractPolicy(ctx, editor, extraction.Instruction, "材料", func(string) (string, error) {
		if err := tx.Exec("UPDATE ai_model_settings SET version=version+1 WHERE id=1").Error; err != nil {
			t.Fatal(err)
		}
		return "proposal", nil
	})
	if !errors.Is(err, ai.ErrConflict) || id != "" || len(g.requests) != 4 {
		t.Fatal("配置变更后仍采纳旧结果或重复请求", err, id, len(g.requests))
	}
}

func TestOfficialSettingsChangedBetweenCallsMySQL(t *testing.T) {
	r, _ := automationtest.Repo(t)
	sources := officialTestSources(t)
	s, g := officialTestGateway(t, r)
	settings := activeAutomation(t, r)
	next, err := policy.New(r).Settings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	g.onExtract = func() {
		next.AutoReview = false
		if _, err := policy.New(r).SaveSettings(t.Context(), 8, next); err != nil {
			t.Fatal(err)
		}
	}
	out, err := s.AssessOfficial(t.Context(), settings, nil, sources, policytest.OfficialDay)
	if !errors.Is(err, ai.ErrDisabled) || len(g.requests) != 1 || out.Action != "" {
		t.Fatal("关闭复核后仍有后续模型请求或泄露未核实建议", len(g.requests), out, err)
	}
}

func TestOfficialGatewayMySQL(t *testing.T) {
	r, _ := automationtest.Repo(t)
	sources := officialTestSources(t)
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "2")
	s, g := officialTestGateway(t, r)
	assess := func(want error) {
		t.Helper()
		o, e := s.AssessOfficial(t.Context(), activeAutomation(t, r), nil, sources, policytest.OfficialDay)
		if !errors.Is(e, want) || want == nil && o.Action != "create" || want != nil && o.Action != "" {
			t.Fatal(o, e, want)
		}
	}
	assess(nil)
	assess(ai.ErrRateLimited)
	if len(g.requests) != 2 || g.requests[0].System != maintenance.ExtractInstruction || g.requests[1].System != maintenance.VerifyInstruction {
		t.Fatal("未按独立请求核对或未限制系统预算")
	}
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "0")
	assess(ai.ErrDisabled)
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	g.err = aigateway.ErrAuth
	assess(ai.ErrDisabled)
	g.err = aigateway.ErrBusy
	assess(ai.ErrRateLimited)
	s.limits = ai.Limits{}
	assess(ai.ErrRateLimited)
	if len(g.requests) != 4 {
		t.Fatal("超过站点日预算")
	}
}

type monitorGateway struct{ fakeAI }

func (g *monitorGateway) Complete(ctx context.Context, req aigateway.Request) (aigateway.Response, error) {
	switch req.System {
	case maintenance.ExtractInstruction:
		g.trialReply = `{"action":"irrelevant"}`
	case maintenance.VerifyInstruction:
		g.trialReply = strings.NewReplacer("create", "irrelevant", "bounded", "none").Replace(policytest.OfficialVerify)
	}
	return g.fakeAI.Complete(ctx, req)
}

func TestPolicyMonitorGatewayMySQL(t *testing.T) {
	const internal = "http://10.0.0.1:18080/v1"
	const editor = 71944
	db := servicetest.Open(t)
	t.Setenv("AI_POLICY_SOURCE_URLS", automationtest.URL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "2")
	cfg := &config.Config{
		OpenAIProxyURL:         "http://proxy.example:7890",
		Sub2APIInternalBaseURL: internal,
	}
	for _, tc := range []struct {
		name, provider, base string
		proxy                bool
	}{
		{"direct", "openai", aigateway.OpenAIBase, false},
		{"proxy", "openai", aigateway.OpenAIBase, true},
		{"public", "sub2api", "https://gateway.example/v1", false},
		{"internal", "sub2api", internal, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			tx := db.Begin()
			defer tx.Rollback()
			defer repository.SetDefaultDB(nil)
			repo := repository.New(tx)
			models := New(repo.AI, cfg)
			policies := policy.New(repo.Policies)
			models.vault.Directory = t.TempDir()
			// 保留服务启动时的目标校验和预设，只替代向上游发请求的步骤。
			g := &monitorGateway{fakeAI{Client: models.gateway.(aigateway.Client)}}
			models.gateway = g
			initial, err := models.Settings(ctx)
			if err != nil {
				t.Fatal(err)
			}
			c := dto.AIConnection{
				Version:        &initial.Version,
				Provider:       tc.provider,
				BaseURL:        tc.base,
				Protocol:       "chat_completions",
				Model:          "fixture",
				TokenAction:    "replace",
				Token:          "fixture-only-token",
				TimeoutSeconds: 30,
			}
			if tc.provider == "openai" {
				c.UseProxy = &tc.proxy
			}
			ticket, err := models.TestSettings(ctx, editor, c)
			if err != nil {
				t.Fatal(err)
			}
			on := true
			_, err = models.ChangeSettings(ctx, editor, dto.AISettingsChange{
				AIConnection:  c,
				Action:        "apply",
				Enabled:       &on,
				MaxConcurrent: 1,
				PerMinute:     2,
				PerDay:        2,
				TestTicket:    ticket.TestTicket,
			})
			if err != nil {
				t.Fatal(err)
			}
			sample := aiSamples("writing-seo")[0]
			g.trialReply = sampleWritingReply(t, sample)
			if _, err := generateSkillSEO(ctx, models, editor, sample); err != nil {
				t.Fatal(err)
			}
			if _, err := models.ExtractPolicy(ctx, editor, "test", "test", func(string) (string, error) { return "ok", nil }); err != nil {
				t.Fatal(err)
			}
			// 编辑的两次额度已满，自动维护仍可用系统身份独立完成提取和核对。
			row := automationtest.AddSource(t, repo.Policies, time.Now(), "", "今日平台维护，打印功能暂时停用。", false)
			if tc.proxy || tc.base == internal {
				client := g.Client
				g.Client = aigateway.Client{}
				_, err = models.AssessOfficial(ctx, activeAutomation(t, repo.Policies), nil, []maintenance.Material{{
					URL:   row.URL,
					Title: row.Title,
					Text:  row.Material,
				}}, evidence.Day(time.Now()))
				if !errors.Is(err, ai.ErrDisabled) || len(g.calls) != 3 {
					t.Fatal("移除预设后未在调用前停止", err, len(g.calls))
				}
				g.Client = client
			}
			policies.MonitorOnce(ctx, models.AssessOfficial)
			run, err := repo.Policies.Intake(row.ID)
			if err != nil || run.Status != "irrelevant" || len(g.calls) != 5 {
				t.Fatal("自动核验未完成", run.Status, err, len(g.calls))
			}
			for i, req := range g.calls {
				// 前两次是试连和 SEO，随后依次为手动提取、系统提取和系统复核。
				if req.PolicyOutput != (i >= 2) {
					t.Errorf("第 %d 次调用使用的输出上限不符", i+1)
				}
				if req.Provider != tc.provider || req.BaseURL != tc.base || req.UseProxy != tc.proxy {
					t.Errorf("第 %d 次调用未使用预期模型路径", i+1)
				}
			}
			for _, uid := range []uint64{0, editor} {
				var count int
				if err := tx.Table("ai_daily_usage").Select("COALESCE(SUM(calls),0)").Where("user_id=?", uid).Scan(&count).Error; err != nil || count != 2 {
					t.Fatalf("用户 %d 的调用数为 %d，预期 2，错误 %v", uid, count, err)
				}
			}
		})
	}
}

// activeAutomation 通过实际设置读取路径取得模型调用授权。
func activeAutomation(t *testing.T, r *repository.PolicyRepo) maintenance.Authorization {
	t.Helper()
	cfg, err := policy.ActiveAutomation(r)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}
