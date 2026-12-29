//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  模型配置、连接、技能和日额度的集成测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/servicetest"
)

type fakeAI struct {
	aigateway.Client
	calls      []aigateway.Request
	after      func()
	err        error
	trialReply string
}

func (g *fakeAI) Complete(_ context.Context, in aigateway.Request) (aigateway.Response, error) {
	g.calls = append(g.calls, in)
	if g.after != nil {
		after := g.after
		g.after = nil
		after()
	}
	reply := `{"status":"keep","reason":"原文主题明确，无需修改。","focus":"如何准备材料？","basis":[],"warnings":[]}`
	switch {
	case strings.Contains(in.User, "海岬计划"):
		reply = `{"status":"suggested","reason":"明确文中讲解的两种材料。","focus":"如何核对在职证明和工资记录？","basis":[{"source":"body","segment":"E1","quote":"如何核对在职证明和工资记录"}],"warnings":[],"suggestion":{"title":"海岬计划如何核对在职证明和工资记录？","description":"了解在职证明和工资记录的核对方法。"}}`
	case strings.Contains(in.User, "青岚计划"):
		reply = `{"status":"suggested","reason":"区分变动和不变的事项。","focus":"哪个环节延期？","basis":[{"source":"body","segment":"E1","quote":"本次延期仅涉及预约登记"},{"source":"body","segment":"E2","quote":"正式申请仍于 5 月 31 日截止"}],"warnings":[],"suggestion":{"title":"青岚计划预约登记延期","description":"本次延期仅涉及预约登记，正式申请仍于 5 月 31 日截止。"}}`
	case strings.Contains(in.User, "海岛项目"):
		reply = `{"status":"suggested","reason":"列明比较维度。","focus":"如何比较海岛项目？","basis":[{"source":"body","segment":"E1","quote":"可按办理流程和材料要求进行比较"}],"warnings":[],"suggestion":{"title":"海岛项目办理流程与材料要求对比","description":"各项目的申请条件不同，可从办理流程和材料要求入手比较。"}}`
	}
	if g.trialReply != "" {
		reply = g.trialReply
		g.trialReply = ""
	}
	return aigateway.Response{Content: reply}, g.err
}

func generateSkillSEO(ctx context.Context, s *Service, uid uint64, f dto.AISample) (seo.Result, error) {
	rules, err := s.activeWritingSkills(ctx, skills.Writing("seo"))
	if err != nil {
		return seo.Result{}, err
	}
	settings, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return seo.Result{}, err
	}
	return s.generate(ctx, ai.Run{
		User:     uid,
		Kind:     "suggest",
		Scene:    f.Scene,
		Input:    f.Input,
		Settings: settings,
		Common:   rules[writingCommonSkill],
		Skill:    rules["writing-seo"],
	})
}

func aiVersionSet(d dto.AISkillDetail) dto.AIVersions {
	return dto.AIVersions{
		ActiveVersion:        d.ActiveVersion,
		DraftRevision:        d.DraftRevision,
		Dependencies:         d.Dependencies,
		ModelSettingsVersion: d.ModelSettingsVersion,
		SuiteVersion:         d.SuiteVersion,
	}
}

func TestAISettingsAndSkillsMySQL(t *testing.T) {
	for _, tc := range []struct {
		provider, baseURL string
		useProxy          bool
	}{
		{"sub2api", "https://gateway.example/v1", false},
		{"sub2api", "http://gateway.example:8080/v1", false},
		{"sub2api", "http://10.0.0.1:18080/v1", false},
		{"openai", aigateway.OpenAIBase, true},
	} {
		t.Run(tc.baseURL, func(t *testing.T) { testAISettingsAndSkills(t, tc.provider, tc.baseURL, tc.useProxy) })
	}
}

func TestAIProxyChangeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	s := New(repository.New(tx).AI, config.Load())
	s.vault.Directory = t.TempDir()
	g := &fakeAI{Client: aigateway.NewClient("http://proxy.example:7890", "")}
	s.gateway = g
	ctx := t.Context()
	const uid = 72942
	on, off := true, false
	initial, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	change := dto.AISettingsChange{
		Action:        "apply",
		Enabled:       &on,
		MaxConcurrent: 1,
		PerMinute:     1,
		PerDay:        1,
		AIConnection: dto.AIConnection{
			Version:        &initial.Version,
			Provider:       "openai",
			Protocol:       "chat_completions",
			BaseURL:        aigateway.OpenAIBase,
			UseProxy:       &off,
			Model:          "test",
			TimeoutSeconds: 30,
			TokenAction:    "replace",
			Token:          "fixture-key",
		},
	}
	test := func() {
		t.Helper()
		ticket, err := s.TestSettings(ctx, uid, change.AIConnection)
		if err != nil {
			t.Fatal(err)
		}
		change.TestTicket = ticket.TestTicket
	}
	test()
	direct, err := s.ChangeSettings(ctx, uid, change)
	if err != nil || direct.UseProxy || !direct.Enabled {
		t.Fatalf("direct: %v", err)
	}
	change.Version, change.TokenAction, change.Token = &direct.Version, "keep", ""
	test()
	change.UseProxy = &on
	_, err = s.ChangeSettings(ctx, uid, change)
	aitest.RequireCode(t, err, 422) // 直连试验成功不能授权代理连接。
	test()
	proxied, err := s.ChangeSettings(ctx, uid, change)
	if err != nil || !proxied.UseProxy || !proxied.HasToken {
		t.Fatalf("proxy: %v", err)
	}
	client := g.Client
	g.Client = aigateway.Client{}
	sample := aiSamples("writing-seo")[0]
	g.trialReply = sampleWritingReply(t, sample)
	_, err = generateSkillSEO(ctx, s, uid, sample)
	aitest.RequireCode(t, err, 503)
	if len(g.calls) != 3 {
		t.Fatal("missing proxy sent a request")
	}
	g.Client = client
	g.trialReply = sampleWritingReply(t, sample)
	_, err = generateSkillSEO(ctx, s, uid, sample)
	if err != nil || len(g.calls) != 4 || !g.calls[3].UseProxy || g.calls[3].Token != "fixture-key" {
		t.Fatalf("proxy restoration should reuse the key and remaining quota: %v", err)
	}
}

func testAISettingsAndSkills(t *testing.T, provider, baseURL string, useProxy bool) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repo := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	s := New(repo.AI, config.Load())
	s.vault.Directory = t.TempDir()
	g := &fakeAI{Client: aigateway.NewClient("http://proxy.example:7890", "http://10.0.0.1:18080/v1")}
	s.gateway = g
	const uid = uint64(72890)
	for _, role := range []string{"admin", "editor", "viewer"} {
		r, err := repo.RBAC.FindRoleByCode(role)
		if err != nil {
			t.Fatal(err)
		}
		codes, err := repo.RBAC.FindRolePermissionCodes(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, code := range codes {
			if strings.HasPrefix(code, "ai:") {
				count++
			}
		}
		if role == "admin" && count != 7 || role != "admin" && count != 0 {
			t.Fatalf("%s: %d AI permissions", role, count)
		}
	}
	u := model.User{
		ID:       uid,
		Username: "ai-active-test",
		Role:     "admin",
		Status:   1,
	}
	if err := tx.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	if !s.ActiveUser(ctx, uid) {
		t.Fatal("active admin rejected")
	}
	if err := tx.Model(&u).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if s.ActiveUser(ctx, uid) {
		t.Fatal("suspended admin accepted")
	}
	tx.Model(&u).Update("status", 1)
	tx.Model(&model.Role{}).Where("code = ?", "admin").Update("status", 0)
	if s.ActiveUser(ctx, uid) {
		t.Fatal("suspended role accepted")
	}
	tx.Model(&model.Role{}).Where("code = ?", "admin").Update("status", 1)

	init, err := s.Settings(ctx)
	if err != nil || init.Version != 0 || init.HasToken || init.Enabled || init.PerDay != 30 || init.TimeoutSeconds != 10 {
		t.Fatalf("defaults %+v %v", init, err)
	}
	sample := aiSamples("writing-seo")[0]
	g.trialReply = sampleWritingReply(t, sample)
	_, err = generateSkillSEO(ctx, s, uid, sample)
	aitest.RequireCode(t, err, 503)
	g.trialReply = ""
	if len(g.calls) != 0 {
		t.Fatal("disabled called model")
	}
	c := dto.AIConnection{
		Version:        &init.Version,
		Provider:       provider,
		Protocol:       "chat_completions",
		BaseURL:        baseURL + "/",
		Model:          "example-a",
		TokenAction:    "replace",
		Token:          "fake-only-token",
		TimeoutSeconds: 120,
	}
	if provider == "openai" {
		c.UseProxy = &useProxy
	}
	ticket, err := s.TestSettings(ctx, uid, c)
	if err != nil || len(g.calls) != 1 || !strings.Contains(g.calls[0].User, "图书馆") {
		t.Fatalf("connection test: %v", err)
	}
	enabled := true
	change := dto.AISettingsChange{
		AIConnection:  c,
		Enabled:       &enabled,
		Action:        "apply",
		MaxConcurrent: 1,
		PerMinute:     60,
		PerDay:        60,
		TestTicket:    ticket.TestTicket,
	}
	_, err = s.ChangeSettings(ctx, uid+1, change)
	aitest.RequireCode(t, err, 422)
	changed := change
	changed.Token = "other"
	_, err = s.ChangeSettings(ctx, uid, changed)
	aitest.RequireCode(t, err, 422)
	changed = change
	changed.BaseURL = "http://gateway.example:8081/v1"
	_, err = s.ChangeSettings(ctx, uid, changed)
	aitest.RequireCode(t, err, 422)
	saved, err := s.ChangeSettings(ctx, uid, change)
	if err != nil || saved.Version != 1 || !saved.HasToken || !saved.Enabled || saved.BaseURL != baseURL {
		t.Fatalf("save %+v %v", saved, err)
	}
	if stored, err := s.Settings(ctx); err != nil || stored.BaseURL != baseURL || stored.TimeoutSeconds != 120 ||
		stored.Provider != provider || stored.UseProxy != useProxy || !stored.ProxyAvailable {
		t.Fatalf("read back base URL %q timeout %d: %v", stored.BaseURL, stored.TimeoutSeconds, err)
	}
	data, _ := json.Marshal(saved)
	if strings.Contains(string(data), c.Token) || strings.Contains(string(data), "cipher") {
		t.Fatal("secret in settings DTO")
	}
	_, err = s.ChangeSettings(ctx, uid, change)
	aitest.RequireCode(t, err, 409)
	other := c
	other.Version = &saved.Version
	other.Token, other.TokenAction, other.BaseURL = "", "keep", "https://another.example/v1"
	_, err = s.TestSettings(ctx, uid, other)
	aitest.RequireCode(t, err, 422)
	custom := dto.AIWritingTrial{
		Stage:  "seo",
		Scene:  "seo-page",
		Target: "active",
		Sample: &seo.Input{
			PageType: "default",
			Title:    "请联系 13800138000",
		},
	}
	_, err = s.WritingTrial(ctx, uid, "writing-seo", custom)
	aitest.RequireCode(t, err, 422)
	custom.Sample.Title = ""
	_, err = s.WritingTrial(ctx, uid, "writing-seo", custom)
	aitest.RequireCode(t, err, 422)
	if len(g.calls) != 1 {
		t.Fatal("empty or sensitive input was sent")
	}
	list, err := s.ListWritingSkills(ctx)
	if err != nil || len(list) != 5 {
		t.Fatalf("list: %v %v", list, err)
	}
	snapshot, err := s.activeWritingSkills(ctx, writingSkillOrder)
	if err != nil {
		t.Fatal(err)
	}
	for i, seed := range writingSkillSeeds() {
		v := snapshot[seed.key]
		if list[i].Key != seed.key || list[i].Name != seed.name || v.Version != seed.version || v.Rules != seed.rules {
			t.Fatalf("migration seed differs for %s", seed.key)
		}
	}
	for _, key := range []string{"seo-common", "seo-page", "seo-news", "seo-category", "writing-optimize"} {
		_, err = s.Skill(ctx, key)
		aitest.RequireCode(t, err, 404)
		_, _, err = s.History(ctx, key, 1, 20)
		aitest.RequireCode(t, err, 404)
	}
	draft := func(key string) dto.AISkillDetail {
		t.Helper()
		d, err := s.Skill(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		r := d.Active
		r.Steps += "待发布标记"
		req := dto.AIDraftRequest{
			Action:        "save",
			ActiveVersion: d.ActiveVersion,
			DraftRevision: &d.DraftRevision,
			Rules:         &r,
		}
		out, err := s.ChangeDraft(ctx, uid, key, req)
		if err != nil || out.Draft == nil {
			t.Fatalf("save draft %s: %v", key, err)
		}
		_, err = s.ChangeDraft(ctx, uid, key, req)
		aitest.RequireCode(t, err, 409)
		return out
	}
	checkLive := func(want bool) {
		t.Helper()
		g.trialReply = sampleWritingReply(t, sample)
		out, err := generateSkillSEO(ctx, s, uid, sample)
		if err != nil || out.Status != "suggested" || out.RequestID == "" {
			t.Fatalf("suggestion %+v %v", out, err)
		}
		last := g.calls[len(g.calls)-1]
		if (strings.Contains(last.System, "待发布标记") != want) || strings.Contains(last.System, "seo-news") || last.Token != c.Token {
			t.Fatal("invalid rule or connection snapshot")
		}
	}
	trial := func(d dto.AISkillDetail, f dto.AISample) dto.AIWritingTrial {
		return dto.AIWritingTrial{
			Stage:      f.Stage,
			AIVersions: aiVersionSet(d),
			Scene:      f.Scene,
			SampleID:   f.ID,
			Target:     "draft",
		}
	}
	common := draft(writingCommonSkill)
	page := draft("writing-seo")
	checkLive(false)
	var commonIDs []string
	for i, f := range common.Samples {
		g.trialReply = sampleWritingReply(t, f)
		tr, err := s.WritingTrial(ctx, uid, writingCommonSkill, trial(common, f))
		if err != nil || !tr.Passed || tr.Stage != f.Stage || (f.Stage != "seo" && tr.Preview == "") {
			t.Fatalf("test %s: %+v %v", f.ID, tr, err)
		}
		commonIDs = append(commonIDs, tr.TestID)
		if i == 0 {
			_, err = s.Publish(ctx, uid, writingCommonSkill, dto.AISkillPublish{
				AIVersions: aiVersionSet(common),
				TestIDs:    commonIDs,
				Note:       "不完整",
				Reviewed:   true,
			})
			aitest.RequireCode(t, err, 422)
		}
	}
	g.trialReply = sampleWritingReply(t, sample)
	pageTrial, err := s.WritingTrial(ctx, uid, "writing-seo", trial(page, sample))
	if err != nil || !pageTrial.Passed || pageTrial.SampleKind != "required" {
		t.Fatalf("trial %+v %v", pageTrial, err)
	}
	if len(page.Samples) != 3 || len(common.Samples) != 5 {
		t.Fatal("unexpected number of required samples")
	}
	before := len(g.calls)
	unknown := trial(page, sample)
	unknown.SampleID = "retired-sample"
	_, err = s.WritingTrial(ctx, uid, "writing-seo", unknown)
	aitest.RequireCode(t, err, 400)
	custom = trial(page, sample)
	custom.SampleID, custom.Sample = "", &sample.Input
	previousSuite := custom
	previousSuite.SuiteVersion--
	_, err = s.WritingTrial(ctx, uid, "writing-seo", previousSuite)
	aitest.RequireCode(t, err, 409)
	if len(g.calls) != before {
		t.Fatal("unknown sample or old suite called model")
	}
	g.trialReply = sampleWritingReply(t, sample)
	preview, err := s.WritingTrial(ctx, uid, "writing-seo", custom)
	if err != nil || preview.SampleKind != "custom" || preview.Passed || preview.Result.Status != "suggested" || len(g.calls) != before+1 {
		t.Fatalf("custom trial: %v, %+v", err, preview)
	}
	if len(preview.Tests) != 1 || preview.Tests[sample.ID].TestID != pageTrial.TestID {
		t.Fatal("custom trial changed release receipts")
	}
	_, err = s.Publish(ctx, uid, "writing-seo", dto.AISkillPublish{
		AIVersions: aiVersionSet(page),
		TestIDs:    []string{preview.TestID, "other", "more"},
		Note:       "自定义试跑不能发布",
		Reviewed:   true,
	})
	aitest.RequireCode(t, err, 409)
	published, err := s.Publish(ctx, uid, writingCommonSkill, dto.AISkillPublish{
		AIVersions: aiVersionSet(common),
		TestIDs:    commonIDs,
		Note:       "各阶段均已验证",
		Reviewed:   true,
	})
	if err != nil || published.ActiveVersion != 2 || published.HasDraft {
		t.Fatalf("publish: %+v %v", published, err)
	}
	checkLive(true)
	_, err = s.Publish(ctx, uid, "writing-seo", dto.AISkillPublish{
		AIVersions: aiVersionSet(page),
		TestIDs:    []string{pageTrial.TestID},
		Note:       "旧依赖",
		Reviewed:   true,
	})
	aitest.RequireCode(t, err, 409)
	page, err = s.Skill(ctx, "writing-seo")
	if err != nil || len(page.Tests) != 0 {
		t.Fatal("stale test still valid")
	}
	g.after = func() { draft("writing-seo") }
	g.trialReply = sampleWritingReply(t, sample)
	_, err = s.WritingTrial(ctx, uid, "writing-seo", trial(page, sample))
	aitest.RequireCode(t, err, 409)
	common = draft(writingCommonSkill)
	stop := dto.AISettingsChange{
		Action:       "disable",
		AIConnection: dto.AIConnection{Version: &saved.Version},
	}
	disabled, err := s.ChangeSettings(ctx, uid, stop)
	if err != nil || disabled.Enabled || !disabled.HasToken {
		t.Fatalf("disable: %v", err)
	}
	common, err = s.Skill(ctx, writingCommonSkill)
	if err != nil {
		t.Fatal(err)
	}
	calls := len(g.calls)
	back, err := s.Rollback(ctx, uid, writingCommonSkill, dto.AISkillRollback{
		AIVersions:    aiVersionSet(common),
		Note:          "恢复初始规则",
		Reviewed:      true,
		TargetVersion: 1,
	})
	if err != nil || back.ActiveVersion != 3 || back.BaseVersion != 2 || back.Draft == nil || len(g.calls) != calls || strings.Contains(back.Active.Steps, "待发布标记") {
		t.Fatalf("rollback: %+v %v", back, err)
	}
	history, total, err := s.History(ctx, writingCommonSkill, 1, 2)
	if err != nil || total != 3 || len(history) != 2 || history[0].RollbackFrom != 1 || history[0].Rules != nil {
		t.Fatalf("history %+v %v", history, err)
	}
	v, err := s.HistoryItem(ctx, writingCommonSkill, 2)
	if err != nil || v.Rules == nil || len(v.Tests) != 5 {
		t.Fatalf("version: %+v %v", v, err)
	}
	if err := os.Remove(filepath.Join(s.vault.Directory, "master.key")); err != nil {
		t.Fatal(err)
	}
	other.BaseURL, other.Version = saved.BaseURL, &disabled.Version
	_, err = s.TestSettings(ctx, uid, other)
	aitest.RequireCode(t, err, 503)
	stop.Action, stop.Version = "clear_token", &disabled.Version
	cleared, err := s.ChangeSettings(ctx, uid, stop)
	if err != nil || cleared.HasToken || cleared.Enabled {
		t.Fatalf("clear %v", err)
	}
	var n int
	if err := tx.Table("ai_daily_usage").Where("user_id = ?", uid).Select("SUM(calls)").Scan(&n).Error; err != nil || n != calls-1 {
		t.Fatalf("daily=%d, calls=%d err=%v", n, calls, err)
	}
	for i, call := range g.calls {
		if call.Timeout != 120*time.Second {
			t.Errorf("gateway call %d: timeout %s, want 120s", i, call.Timeout)
		}
		if call.BaseURL != baseURL || call.Provider != provider || call.UseProxy != useProxy {
			t.Errorf("gateway call %d: provider, URL or network differs from tested configuration", i)
		}
	}
}
