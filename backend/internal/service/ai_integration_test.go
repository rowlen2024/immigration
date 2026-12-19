package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

type fakeAI struct {
	calls []aigateway.Request
	after func()
	err   error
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
		reply = `{"status":"suggested","reason":"明确文中讲解的两种材料。","focus":"如何核对在职证明和工资记录？","basis":[{"source":"excerpt","segment":"E1","quote":"如何核对在职证明和工资记录"}],"warnings":[],"suggestion":{"title":"海岬计划如何核对在职证明和工资记录？","description":"了解在职证明和工资记录的核对方法。"}}`
	case strings.Contains(in.User, "青岚计划"):
		reply = `{"status":"suggested","reason":"区分变动和不变的事项。","focus":"哪个环节延期？","basis":[{"source":"excerpt","segment":"E1","quote":"本次延期仅涉及预约登记"},{"source":"excerpt","segment":"E2","quote":"正式申请仍于 5 月 31 日截止"}],"warnings":[],"suggestion":{"title":"青岚计划预约登记延期","description":"本次延期仅涉及预约登记，正式申请仍于 5 月 31 日截止。"}}`
	case strings.Contains(in.User, "海岛项目"):
		reply = `{"status":"suggested","reason":"列明比较维度。","focus":"如何比较海岛项目？","basis":[{"source":"excerpt","segment":"E1","quote":"可按办理流程和材料要求进行比较"}],"warnings":[],"suggestion":{"title":"海岛项目办理流程与材料要求对比","description":"各项目的申请条件不同，可从办理流程和材料要求入手比较。"}}`
	}
	return aigateway.Response{Content: reply}, g.err
}

func aiRequireCode(t *testing.T, err error, code int) {
	t.Helper()
	var e *AIError
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("expected %d, got %v", code, err)
	}
}
func aiVersionSet(d dto.AISkillDetail) dto.AIVersions {
	return dto.AIVersions{ActiveVersion: d.ActiveVersion, DraftRevision: d.DraftRevision, Dependencies: d.Dependencies,
		ModelSettingsVersion: d.ModelSettingsVersion, SuiteVersion: d.SuiteVersion}
}

func TestAISettingsAndSkillsMySQL(t *testing.T) {
	for _, baseURL := range []string{"https://gateway.example/v1", "http://gateway.example:8080/v1"} {
		t.Run(baseURL, func(t *testing.T) { testAISettingsAndSkills(t, baseURL) })
	}
}

func testAISettingsAndSkills(t *testing.T, baseURL string) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	repo := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	s := NewAIService(repo.AI)
	s.vault.Directory = t.TempDir()
	g := &fakeAI{}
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
		if role == "admin" && count != 4 || role != "admin" && count != 0 {
			t.Fatalf("%s: %d AI permissions", role, count)
		}
	}
	u := model.User{ID: uid, Username: "ai-active-test", Role: "admin", Status: 1}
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
	sample := aiFixtures[0]
	_, err = s.Suggest(ctx, uid, sample.Scene, sample.Input)
	aiRequireCode(t, err, 503)
	if len(g.calls) != 0 {
		t.Fatal("disabled called model")
	}
	c := dto.AIConnection{Version: &init.Version, Provider: "sub2api", Protocol: "chat_completions", BaseURL: baseURL + "/", Model: "example-a", TokenAction: "replace", Token: "fake-only-token", TimeoutSeconds: 30}
	ticket, err := s.TestSettings(ctx, uid, c)
	if err != nil || len(g.calls) != 1 || !strings.Contains(g.calls[0].User, "图书馆") {
		t.Fatalf("connection test: %v", err)
	}
	enabled := true
	change := dto.AISettingsChange{AIConnection: c, Enabled: &enabled, Action: "apply", MaxConcurrent: 1, PerMinute: 60, PerDay: 60, TestTicket: ticket.TestTicket}
	_, err = s.ChangeSettings(ctx, uid+1, change)
	aiRequireCode(t, err, 422)
	changed := change
	changed.Token = "other"
	_, err = s.ChangeSettings(ctx, uid, changed)
	aiRequireCode(t, err, 422)
	changed = change
	changed.BaseURL = "http://gateway.example:8081/v1"
	_, err = s.ChangeSettings(ctx, uid, changed)
	aiRequireCode(t, err, 422)
	saved, err := s.ChangeSettings(ctx, uid, change)
	if err != nil || saved.Version != 1 || !saved.HasToken || !saved.Enabled || saved.BaseURL != baseURL {
		t.Fatalf("save %+v %v", saved, err)
	}
	if stored, err := s.Settings(ctx); err != nil || stored.BaseURL != baseURL || stored.TimeoutSeconds != 30 {
		t.Fatalf("read back base URL %q timeout %d: %v", stored.BaseURL, stored.TimeoutSeconds, err)
	}
	data, _ := json.Marshal(saved)
	if strings.Contains(string(data), c.Token) || strings.Contains(string(data), "cipher") {
		t.Fatal("secret in settings DTO")
	}
	_, err = s.ChangeSettings(ctx, uid, change)
	aiRequireCode(t, err, 409)
	other := c
	other.Version = &saved.Version
	other.Token, other.TokenAction, other.BaseURL = "", "keep", "https://another.example/v1"
	_, err = s.TestSettings(ctx, uid, other)
	aiRequireCode(t, err, 422)
	_, err = s.Suggest(ctx, uid, "seo-page", seo.Input{PageType: "default", Title: "请联系 13800138000"})
	aiRequireCode(t, err, 422)
	empty, err := s.Suggest(ctx, uid, "seo-page", seo.Input{PageType: "default"})
	if err != nil || empty.Status != "needs_input" || len(g.calls) != 1 {
		t.Fatal("empty or sensitive input was sent")
	}
	list, err := s.ListSkills(ctx)
	if err != nil || len(list) != 4 {
		t.Fatalf("list: %v %v", list, err)
	}
	draft := func(key string) dto.AISkillDetail {
		t.Helper()
		d, err := s.Skill(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		r := d.Active
		r.Steps += "待发布标记"
		req := dto.AIDraftRequest{Action: "save", ActiveVersion: d.ActiveVersion, DraftRevision: &d.DraftRevision, Rules: &r}
		out, err := s.ChangeDraft(ctx, uid, key, req)
		if err != nil || out.Draft == nil {
			t.Fatalf("save draft %s: %v", key, err)
		}
		_, err = s.ChangeDraft(ctx, uid, key, req)
		aiRequireCode(t, err, 409)
		return out
	}
	checkLive := func(want bool) {
		t.Helper()
		out, err := s.Suggest(ctx, uid, sample.Scene, sample.Input)
		if err != nil || out.Status != "suggested" || out.RequestID == "" {
			t.Fatalf("suggestion %+v %v", out, err)
		}
		last := g.calls[len(g.calls)-1]
		if (strings.Contains(last.System, "待发布标记") != want) || strings.Contains(last.System, "seo-news") || last.Token != c.Token {
			t.Fatal("invalid rule or connection snapshot")
		}
	}
	trial := func(d dto.AISkillDetail, f dto.AISample) dto.AISkillTrial {
		return dto.AISkillTrial{AIVersions: aiVersionSet(d), Scene: f.Scene, SampleID: f.ID, Target: "draft"}
	}
	common := draft(commonSkill)
	page := draft(sample.Scene)
	checkLive(false)
	var commonIDs []string
	for i, f := range common.Samples {
		tr, err := s.Trial(ctx, uid, commonSkill, trial(common, f))
		if err != nil || !tr.Passed {
			t.Fatalf("test %s: %+v %v", f.ID, tr, err)
		}
		commonIDs = append(commonIDs, tr.TestID)
		if i == 0 {
			_, err = s.Publish(ctx, uid, commonSkill, dto.AISkillPublish{AIVersions: aiVersionSet(common), TestIDs: commonIDs, Note: "不完整", Reviewed: true})
			aiRequireCode(t, err, 422)
		}
	}
	pageTrial, err := s.Trial(ctx, uid, sample.Scene, trial(page, sample))
	if err != nil || !pageTrial.Passed {
		t.Fatalf("trial %+v %v", pageTrial, err)
	}
	published, err := s.Publish(ctx, uid, commonSkill, dto.AISkillPublish{AIVersions: aiVersionSet(common), TestIDs: commonIDs, Note: "三类均已验证", Reviewed: true})
	if err != nil || published.ActiveVersion != 2 || published.HasDraft {
		t.Fatalf("publish: %+v %v", published, err)
	}
	checkLive(true)
	_, err = s.Publish(ctx, uid, sample.Scene, dto.AISkillPublish{AIVersions: aiVersionSet(page), TestIDs: []string{pageTrial.TestID}, Note: "旧依赖", Reviewed: true})
	aiRequireCode(t, err, 409)
	page, err = s.Skill(ctx, sample.Scene)
	if err != nil || len(page.Tests) != 0 {
		t.Fatal("stale test still valid")
	}
	g.after = func() { draft(sample.Scene) }
	_, err = s.Trial(ctx, uid, sample.Scene, trial(page, sample))
	aiRequireCode(t, err, 409)
	common = draft(commonSkill)
	stop := dto.AISettingsChange{Action: "disable", AIConnection: dto.AIConnection{Version: &saved.Version}}
	disabled, err := s.ChangeSettings(ctx, uid, stop)
	if err != nil || disabled.Enabled || !disabled.HasToken {
		t.Fatalf("disable: %v", err)
	}
	common, err = s.Skill(ctx, commonSkill)
	if err != nil {
		t.Fatal(err)
	}
	calls := len(g.calls)
	back, err := s.Rollback(ctx, uid, commonSkill, dto.AISkillRollback{AIVersions: aiVersionSet(common), Note: "恢复初始规则", Reviewed: true, TargetVersion: 1})
	if err != nil || back.ActiveVersion != 3 || back.BaseVersion != 2 || back.Draft == nil || len(g.calls) != calls || strings.Contains(back.Active.Steps, "待发布标记") {
		t.Fatalf("rollback: %+v %v", back, err)
	}
	history, total, err := s.History(ctx, commonSkill, 1, 2)
	if err != nil || total != 3 || len(history) != 2 || history[0].RollbackFrom != 1 || history[0].Rules != nil {
		t.Fatalf("history %+v %v", history, err)
	}
	v, err := s.HistoryItem(ctx, commonSkill, 2)
	if err != nil || v.Rules == nil || len(v.Tests) != 3 {
		t.Fatalf("version: %+v %v", v, err)
	}
	if err := os.Remove(filepath.Join(s.vault.Directory, "master.key")); err != nil {
		t.Fatal(err)
	}
	other.BaseURL, other.Version = saved.BaseURL, &disabled.Version
	_, err = s.TestSettings(ctx, uid, other)
	aiRequireCode(t, err, 503)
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
		if call.Timeout != 30*time.Second {
			t.Errorf("gateway call %d: timeout %s, want 30s", i, call.Timeout)
		}
		if call.BaseURL != baseURL {
			t.Errorf("gateway call %d: got %q, want %q", i, call.BaseURL, baseURL)
		}
	}
}
