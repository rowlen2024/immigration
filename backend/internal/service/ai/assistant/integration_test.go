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
	"slices"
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
	calls         []aigateway.Request
	researchCalls int
	after         func()
	err           error
	trialReply    string
}

// ResearchResponse 拦截联网请求，使用固定用量验证纠错计量，避免测试访问真实站点。
func (g *fakeAI) ResearchResponse(_ context.Context, in aigateway.Request) ([]byte, error) {
	g.calls = append(g.calls, in)
	g.researchCalls++
	return []byte(`{"usage":{"total_tokens":12}}`), g.err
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

// seoTestGateway 在独立测试事务内启用模型连接，只替换请求发送并隔离试连计数。
func seoTestGateway(t *testing.T, repo *repository.AIRepo) (*Service, *fakeAI) {
	t.Helper()
	s := New(repo, &config.Config{})
	s.vault.Directory = t.TempDir()
	g := &fakeAI{Client: aigateway.NewClient("", "")}
	s.gateway = g
	ctx := t.Context()
	conn := dto.AIConnection{
		Provider:       "sub2api",
		Protocol:       "chat_completions",
		BaseURL:        "https://gateway.example/v1",
		Model:          "fixture",
		TokenAction:    "replace",
		Token:          "fixture-only-token",
		TimeoutSeconds: 120,
	}
	// uid 是用于配置测试模型的操作账号。
	const uid = 71944
	ticket, err := s.TestSettings(ctx, uid, conn)
	if err != nil {
		t.Fatal(err)
	}
	on := true
	_, err = s.ChangeSettings(ctx, uid, dto.AISettingsChange{
		AIConnection:  conn,
		Enabled:       &on,
		Action:        "apply",
		MaxConcurrent: 1,
		PerMinute:     4,
		PerDay:        4,
		TestTicket:    ticket.TestTicket,
	})
	if err != nil {
		t.Fatal(err)
	}
	g.calls = nil
	return s, g
}

// TestModelConnectionChangesMySQL 只改限额不影响待处理任务。换凭据后不能继续旧试跑或复用旧试连。
func TestModelConnectionChangesMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	s, _ := seoTestGateway(t, repository.New(tx).AI)
	ctx := t.Context()
	const uid = 72940
	page := model.Page{Title: "连接变更", Slug: "connection-change", PageType: "default"}
	if err := tx.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"queued", "running", "completed"} {
		task := model.CorrectionTask{UserID: uid, PageID: page.ID, RequestID: status, Status: status}
		if status == "running" {
			task.Owner, task.LeaseUntil, task.Checkpoint = "owner", time.Now().Unix()+60, []byte("fixture")
		}
		if err := tx.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Exec("UPDATE ai_skills SET tests=JSON_OBJECT('sample',JSON_OBJECT('test_id','one')) WHERE skill_key='writing-seo'").Error; err != nil {
		t.Fatal(err)
	}
	on := true
	change := dto.AISettingsChange{
		Action: "apply", Enabled: &on, MaxConcurrent: 2, PerMinute: 4, PerDay: 5,
		AIConnection: dto.AIConnection{
			Provider: "sub2api", Protocol: "chat_completions", Model: "fixture",
			BaseURL: "https://gateway.example/v1", TokenAction: "keep", TimeoutSeconds: 90,
		},
	}
	check := func(query string, want int) {
		t.Helper()
		var count int
		if err := tx.Raw(query).Scan(&count).Error; err != nil || count != want {
			t.Fatal(query, count, err)
		}
	}
	if _, err := s.ChangeSettings(ctx, uid, change); err != nil {
		t.Fatal(err)
	}
	const receipts = "SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-seo' AND tests IS NOT NULL"
	check(receipts, 1)
	check("SELECT COUNT(*) FROM ai_correction_tasks WHERE user_id=72940 AND status IN ('queued','running')", 2)

	other := change
	other.Model = "candidate"
	prior, err := s.TestSettings(ctx, uid, other.AIConnection)
	if err != nil {
		t.Fatal(err)
	}
	change.TokenAction, change.Token = "replace", "fixture-next-key"
	ticket, err := s.TestSettings(ctx, uid, change.AIConnection)
	if err != nil {
		t.Fatal(err)
	}
	change.TestTicket = ticket.TestTicket
	if _, err := s.ChangeSettings(ctx, uid, change); err != nil {
		t.Fatal(err)
	}
	check(receipts, 0)
	check("SELECT COUNT(*) FROM ai_correction_tasks WHERE user_id=72940 AND status='expired' AND owner='' AND lease_until=0 AND checkpoint IS NULL", 2)
	check("SELECT COUNT(*) FROM ai_correction_tasks WHERE user_id=72940 AND status='completed'", 1)
	other.TestTicket = prior.TestTicket
	_, err = s.ChangeSettings(ctx, uid, other)
	aitest.RequireCode(t, err, 422)
}

func generateSkillSEO(ctx context.Context, s *Service, uid uint64, f dto.AISample) (seo.Result, error) {
	rules, err := s.activeWritingSkills(ctx, skills.SEO())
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
		Settings: settings,
		Input:    f.Input,
		Common:   rules[skills.Common],
		Skill:    rules["writing-seo"],
	})
}

func aiVersionSet(d dto.AISkillDetail) dto.AIVersions {
	return dto.AIVersions{
		ActiveVersion: d.ActiveVersion,
		DraftRevision: d.DraftRevision,
		Dependencies:  d.Dependencies,
		SuiteVersion:  d.SuiteVersion,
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
	s := New(repository.New(tx).AI, config.Load())
	s.vault.Directory = t.TempDir()
	g := &fakeAI{Client: aigateway.NewClient("http://proxy.example:7890", "")}
	s.gateway = g
	ctx := t.Context()
	const uid = 72942
	on, off := true, false
	change := dto.AISettingsChange{
		Action:        "apply",
		Enabled:       &on,
		MaxConcurrent: 1,
		PerMinute:     1,
		PerDay:        1,
		AIConnection: dto.AIConnection{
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
	change.TokenAction, change.Token = "keep", ""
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
		var got, want []string
		for _, code := range codes {
			if strings.HasPrefix(code, "ai:") {
				got = append(got, code)
			}
		}
		if role == "admin" {
			want = []string{"ai:body", "ai:manage", "ai:publish", "ai:seo", "ai:skills"}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: AI permissions %v, want %v", role, got, want)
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
	if err != nil || init.HasToken || init.Enabled || init.PerDay != 30 || init.TimeoutSeconds != 10 {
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
		Provider:       provider,
		Protocol:       "chat_completions",
		BaseURL:        baseURL + "/",
		Model:          "example-a",
		TokenAction:    "replace",
		Token:          "fake-only-token",
		TimeoutSeconds: 480,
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
	if err != nil || !saved.HasToken || !saved.Enabled || saved.BaseURL != baseURL {
		t.Fatalf("save %+v %v", saved, err)
	}
	if stored, err := s.Settings(ctx); err != nil || stored.BaseURL != baseURL || stored.TimeoutSeconds != 480 ||
		stored.Provider != provider || stored.UseProxy != useProxy || !stored.ProxyAvailable {
		t.Fatalf("read back base URL %q timeout %d: %v", stored.BaseURL, stored.TimeoutSeconds, err)
	}
	data, _ := json.Marshal(saved)
	if strings.Contains(string(data), c.Token) || strings.Contains(string(data), "cipher") || strings.Contains(string(data), "version") {
		t.Fatal("unexpected field in settings DTO")
	}
	_, err = s.ChangeSettings(ctx, uid, change)
	aitest.RequireCode(t, err, 422) // 已使用的试连凭证不得重放。
	other := c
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
	if err != nil || len(list) != 3 || list[2].Key != skills.Correction || !list[2].HasDraft {
		t.Fatalf("list: %v %v", list, err)
	}
	snapshot, err := s.activeWritingSkills(ctx, writingSkillOrder)
	if err != nil {
		t.Fatal(err)
	}
	for i, key := range writingSkillOrder {
		v := snapshot[key]
		seed := writingTemplates[key]
		if list[i].Key != key || list[i].Name != seed.name || v.Version != installedSkillVersions[key] || v.LegacyInstructions == nil || ai.ValidateRules(v.Rules) != nil {
			t.Fatalf("数据库安装的 %s 技能与内置规则不一致", key)
		}
		detail, err := s.Skill(ctx, key)
		if err != nil || detail.Initial != detail.Active || detail.Active != ai.ExecutionRules(v).Document() || !strings.Contains(detail.Active.Markdown, *v.LegacyInstructions) {
			t.Fatalf("编辑器与执行规则不一致 %s %v", key, err)
		}
	}
	for _, key := range []string{"seo-page", "writing-create", "writing-review", "writing-revise"} {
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
		r.Markdown += "待发布标记"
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
		if strings.Count(last.System, "## 事实和措辞") != 1 || strings.Count(last.System, "## 搜索意图与标题、描述") != 1 {
			t.Fatal("生效技能的原编辑规则遗漏或重复")
		}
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
	common := draft(skills.Common)
	page := draft("writing-seo")
	checkLive(false)
	var commonIDs []string
	for i, f := range common.Samples {
		g.trialReply = sampleWritingReply(t, f)
		tr, err := s.WritingTrial(ctx, uid, skills.Common, trial(common, f))
		if err != nil || !tr.Passed || tr.Stage != f.Stage || tr.Result.Status != "suggested" {
			t.Fatalf("test %s: %+v %v", f.ID, tr, err)
		}
		if strings.Count(g.calls[len(g.calls)-1].System, "## 事实和措辞") != 1 {
			t.Fatal("试跑对整份草稿重复附加了历史规则")
		}
		commonIDs = append(commonIDs, tr.TestID)
		if i == 0 {
			_, err = s.Publish(ctx, uid, skills.Common, dto.AISkillPublish{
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
	if len(page.Dependencies) != 1 || page.Dependencies[skills.Common] != common.ActiveVersion ||
		len(common.Dependencies) != 1 || common.Dependencies[skills.Optimization] != page.ActiveVersion {
		t.Fatal("发布快照必须且只需绑定另一项技能", common.Dependencies, page.Dependencies)
	}
	if len(page.Samples) != 3 || len(common.Samples) != 3 {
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
	policy, err := s.Skill(ctx, skills.Correction)
	if err != nil || len(policy.Dependencies) != 0 || len(policy.Samples) != 0 || policy.Draft == nil || policy.Active != policy.Initial ||
		policy.DraftRevision != 2 || ai.ValidateRules(*policy.Draft) != nil || !strings.Contains(policy.Draft.Markdown, "划定核查对象") {
		t.Fatal("纠错初始化错误", err)
	}
	policy, err = s.Publish(ctx, uid, skills.Correction, dto.AISkillPublish{
		AIVersions: aiVersionSet(policy),
		Reviewed:   true,
		Note:       "人工核对首份优化",
	})
	if err != nil || policy.ActiveVersion != 2 {
		t.Fatal("完全独立发布失败", err)
	}
	policy, err = s.Rollback(ctx, uid, skills.Correction, dto.AISkillRollback{
		AIVersions:    aiVersionSet(policy),
		Reviewed:      true,
		Note:          "恢复原始文档",
		TargetVersion: 1,
	})
	if err != nil || policy.ActiveVersion != 3 || policy.Active != policy.Initial {
		t.Fatal("纠错回滚失败", err)
	}
	checkPage, err := s.Skill(ctx, skills.Optimization)
	if err != nil || checkPage.Tests[sample.ID].TestID != pageTrial.TestID {
		t.Fatal("纠错变更使 SEO 凭证失效")
	}
	_, err = s.Publish(ctx, uid, "writing-seo", dto.AISkillPublish{
		AIVersions: aiVersionSet(page),
		TestIDs:    []string{preview.TestID, "other", "more"},
		Note:       "自定义试跑不能发布",
		Reviewed:   true,
	})
	aitest.RequireCode(t, err, 409)
	published, err := s.Publish(ctx, uid, skills.Common, dto.AISkillPublish{
		AIVersions: aiVersionSet(common),
		TestIDs:    commonIDs,
		Note:       "各场景均已验证",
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
	common = draft(skills.Common)
	stop := dto.AISettingsChange{Action: "disable"}
	disabled, err := s.ChangeSettings(ctx, uid, stop)
	if err != nil || disabled.Enabled || !disabled.HasToken {
		t.Fatalf("disable: %v", err)
	}
	common, err = s.Skill(ctx, skills.Common)
	if err != nil {
		t.Fatal(err)
	}
	calls := len(g.calls)
	back, err := s.Rollback(ctx, uid, skills.Common, dto.AISkillRollback{
		AIVersions:    aiVersionSet(common),
		Note:          "恢复初始规则",
		Reviewed:      true,
		TargetVersion: 1,
	})
	if err != nil || back.ActiveVersion != 3 || back.BaseVersion != 2 || back.Draft == nil || len(g.calls) != calls || strings.Contains(back.Active.Markdown, "待发布标记") {
		t.Fatalf("rollback: %+v %v", back, err)
	}
	history, total, err := s.History(ctx, skills.Common, 1, 2)
	var restored model.AISkillVersion
	if e := tx.Where("skill_key=? AND version=?", skills.Common, 3).Take(&restored).Error; e != nil || restored.Rules != snapshot[skills.Common].Rules || ai.ExecutionRules(restored) != ai.ExecutionRules(snapshot[skills.Common]) {
		t.Fatal("回滚没有按原格式恢复旧规则", e)
	}
	if err != nil || total != 3 || len(history) != 2 || history[0].RollbackFrom != 1 || history[0].Rules != nil {
		t.Fatalf("history %+v %v", history, err)
	}
	v, err := s.HistoryItem(ctx, skills.Common, 2)
	if err != nil || v.Rules == nil || len(v.Tests) != 3 {
		t.Fatalf("version: %+v %v", v, err)
	}
	if err := os.Remove(filepath.Join(s.vault.Directory, "master.key")); err != nil {
		t.Fatal(err)
	}
	other.BaseURL = saved.BaseURL
	_, err = s.TestSettings(ctx, uid, other)
	aitest.RequireCode(t, err, 503)
	stop.Action = "clear_token"
	cleared, err := s.ChangeSettings(ctx, uid, stop)
	if err != nil || cleared.HasToken || cleared.Enabled {
		t.Fatalf("clear %v", err)
	}
	var n int
	if err := tx.Table("ai_daily_usage").Where("user_id = ?", uid).Select("SUM(calls)").Scan(&n).Error; err != nil || n != calls-1 {
		t.Fatalf("daily=%d, calls=%d err=%v", n, calls, err)
	}
	for i, call := range g.calls {
		if call.Timeout != 480*time.Second {
			t.Errorf("gateway call %d: timeout %s, want 480s", i, call.Timeout)
		}
		if call.BaseURL != baseURL || call.Provider != provider || call.UseProxy != useProxy {
			t.Errorf("gateway call %d: provider, URL or network differs from tested configuration", i)
		}
	}
}

func TestReasoningEffortMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	ctx := t.Context()
	s, g := seoTestGateway(t, repository.New(tx).AI)
	const uid = 79020
	on := true
	value := "wrong"
	change := dto.AISettingsChange{
		Action: "apply", Enabled: &on, MaxConcurrent: 1, PerMinute: 5, PerDay: 8,
		AIConnection: dto.AIConnection{Provider: "sub2api", Protocol: "chat_completions", Model: "fixture",
			BaseURL: "https://gateway.example/v1", TokenAction: "keep", TimeoutSeconds: 120, ReasoningEffort: &value},
	}
	if _, err := s.TestSettings(ctx, uid, change.AIConnection); err == nil || len(g.calls) != 0 {
		t.Fatal("无效推理档位不能发到模型")
	}
	value = "medium"
	ticket, err := s.TestSettings(ctx, uid, change.AIConnection)
	if err != nil || g.calls[0].ReasoningEffort != value {
		t.Fatal("试连未使用指定档位", err)
	}
	change.TestTicket = ticket.TestTicket
	value = "high"
	if _, err := s.ChangeSettings(ctx, uid, change); err == nil {
		t.Fatal("跨推理强度复用试连")
	}
	apply := func() {
		t.Helper()
		ticket, err := s.TestSettings(ctx, uid, change.AIConnection)
		if err != nil {
			t.Fatal(err)
		}
		change.TestTicket = ticket.TestTicket
		saved, err := s.ChangeSettings(ctx, uid, change)
		if err != nil || saved.ReasoningEffort != value {
			t.Fatalf("保存推理配置 %q %v", saved.ReasoningEffort, err)
		}
		got, err := s.Settings(ctx)
		if err != nil || got.ReasoningEffort != value {
			t.Fatal("重新读取推理配置失败", err)
		}
	}
	apply()
	legacy := change
	legacy.ReasoningEffort, legacy.TestTicket = nil, ""
	legacy.TimeoutSeconds = 90
	if got, err := s.ChangeSettings(ctx, uid, legacy); err != nil || got.ReasoningEffort != value {
		t.Fatal("旧客户端覆盖了配置", err)
	}
	sample := aiSamples("writing-seo")[0]
	g.trialReply = sampleWritingReply(t, sample)
	if _, err := generateSkillSEO(ctx, s, uid, sample); err != nil || g.calls[len(g.calls)-1].ReasoningEffort != value {
		t.Fatal("生成未使用保存的配置", err)
	}
	value = ""
	apply()
}

// 修改技能即可替换编辑方法。试跑的新规则不会改变正式调用，也不会叠加已删的历史方法。
func TestSEOTrialUsesOnlySelectedRulesMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	s, g := seoTestGateway(t, repository.New(tx).AI)
	ctx := t.Context()
	const uid = 72995
	detail, err := s.Skill(ctx, skills.Optimization)
	if err != nil {
		t.Fatal(err)
	}
	rules := seo.Rules{Markdown: strings.Repeat("先核对本页材料。", 3200) + "标题使用读者提问的语气，保留材料原意。"}
	draft, err := s.ChangeDraft(ctx, uid, skills.Optimization, dto.AIDraftRequest{
		Action: "save", ActiveVersion: detail.ActiveVersion, DraftRevision: &detail.DraftRevision, Rules: &rules,
	})
	if err != nil {
		t.Fatal(err)
	}
	sample := draft.Samples[1]
	for _, target := range []string{"draft", "active"} {
		g.trialReply = sampleWritingReply(t, sample)
		_, err = s.WritingTrial(ctx, uid, skills.Optimization, dto.AIWritingTrial{
			Stage: sample.Stage, AIVersions: aiVersionSet(draft), Scene: sample.Scene, SampleID: sample.ID, Target: target,
		})
		if err != nil {
			t.Fatal(err)
		}
		system := g.calls[len(g.calls)-1].System
		if strings.Contains(system, rules.Markdown) != (target == "draft") || strings.Contains(system, "## 搜索意图与标题、描述") != (target == "active") || strings.Count(system, "## 事实和措辞") != 1 {
			t.Fatalf("%s 执行了错误的技能或依赖", target)
		}
	}
}
