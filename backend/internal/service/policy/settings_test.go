//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策监测配置、权限与应用服务隔离测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/internal/automationtest"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	policysource "mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/service/publicversion"
	"mygo-immigration/backend/internal/service/site"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPolicySettingsValidation(t *testing.T) {
	for _, key := range []string{"SOURCE_URLS", "SOURCE_PREFIXES", "MONITOR_ENABLED", "AUTO_REVIEW", "MODEL_DAILY_LIMIT", "EMBED_MODEL"} {
		t.Setenv("AI_POLICY_"+key, "")
	}
	in := envPolicySettings().PolicySettings
	if in.Revision != 0 || in.MonitorEnabled || !in.AutoReview || in.ModelDailyLimit != 10 || in.EmbedModel != "" || in.SourceURLs == nil || in.SourcePrefixes == nil {
		t.Fatal(in)
	}
	test := func(raw dto.PolicySettings) {
		t.Helper()
		_, err := parsePolicySettings(raw, true)
		aitest.RequireCode(t, err, 422)
	}
	for _, raw := range []string{"", "http://www.gov.hk/a", "https://invalid.example/a", "https://127.0.0.1/a", testPolicyURL + "../", testPolicyURL + "a?q=1", testPolicyURL + "a%2Fb/"} {
		test(dto.PolicySettings{SourceURLs: []string{raw}})
		test(dto.PolicySettings{SourcePrefixes: []string{raw}})
	}
	for _, raw := range []string{"https://www.gov.hk/", testPolicyURL + "news", testPolicyURL + "%20/", testPolicyURL + "news//"} {
		test(dto.PolicySettings{SourcePrefixes: []string{raw}})
	}
	for _, name := range []string{"https://invalid.example", "local:cloud", "../model", "test model"} {
		test(dto.PolicySettings{EmbedModel: name})
	}
	test(dto.PolicySettings{ModelDailyLimit: -1})
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL+" https://user:pass@invalid.example/a")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "https://www.gov.hk/")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "-1")
	cfg := envPolicySettings()
	if cfg.ModelDailyLimit != 0 || !slices.Equal(cfg.SourceURLs, []string{testPolicyURL}) || len(cfg.SourcePrefixes) != 0 {
		t.Fatal("环境值未按原有规则过滤")
	}
}

func TestPolicySettingsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	s := New(repos.Policies)
	home := homepage.New(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
	siteService := site.New(repos.HomeConfig, repos.PublicVersion)
	registry := publicversion.New(home, siteService)
	ctx := t.Context()
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "false")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "45")
	t.Setenv("AI_POLICY_EMBED_MODEL", "old-local")
	cfg, err := s.Settings(ctx)
	if err != nil || cfg.Revision != 0 || cfg.MonitorEnabled || cfg.ModelDailyLimit != 45 || cfg.EmbedModel != "old-local" {
		t.Fatal(cfg, err)
	}
	versions := func() map[string]string {
		t.Helper()
		v, err := registry.Resolve([]string{"public:home", "public:site-config"})
		if err != nil || len(v) != 2 {
			t.Fatal(v, err)
		}
		return v
	}
	before := versions()
	const resource = testPolicyURL + "private-test.pdf"
	const prefix = testPolicyURL + "news/"
	cfg.SourceURLs = []string{resource + "#page=2", resource}
	cfg.SourcePrefixes = []string{prefix, prefix}
	cfg.MonitorEnabled, cfg.EmbedModel, cfg.ModelDailyLimit = true, "local-test:v1", 20
	saved, err := s.SaveSettings(ctx, 42, cfg)
	if err != nil || saved.Revision != 1 || !slices.Equal(saved.SourceURLs, []string{resource}) || !slices.Equal(saved.SourcePrefixes, []string{prefix}) {
		t.Fatal(saved, err)
	}
	_, err = s.SaveSettings(ctx, 43, cfg)
	aitest.RequireCode(t, err, 409)
	if !maps.Equal(before, versions()) {
		t.Fatal("政策设置不应刷新官网缓存")
	}
	row, err := repos.Policies.PolicySettings(false)
	if err != nil || row.UpdatedBy != 42 || !reflect.DeepEqual(row.PolicySettings, saved) {
		t.Fatal("监测快照或操作人未独立保存", err)
	}
	var legacy int64
	if err := tx.Table("home_configs").Where("config_key = 'ai_policy_settings'").Count(&legacy).Error; err != nil || legacy != 0 {
		t.Fatal("正常保存不应写旧键", err)
	}
	siteConfig := site.DefaultConfig()
	siteConfig.NotificationEmail = "private@example.com"
	if err := siteService.UpdateSiteConfig(siteConfig, 42); err != nil {
		t.Fatal(err)
	}
	assertPrivate := func(data any, err error) {
		t.Helper()
		b, marshalErr := json.Marshal(data)
		if err != nil || marshalErr != nil || strings.Contains(string(b), resource) || strings.Contains(string(b), "local-test") {
			t.Fatal("监测配置不能通过站点或首页设置返回", err, marshalErr)
		}
	}
	public, _, err := siteService.GetPublicSiteConfig()
	assertPrivate(public, err)
	assertPrivate(siteService.GetSiteConfig())
	assertPrivate(home.Get())
	assertPrivate(home.GetAdmin())
	other := New(repos.Policies)
	got, err := other.Settings(ctx)
	if err != nil || !reflect.DeepEqual(got, saved) {
		t.Fatal("站点保存不应覆盖后台配置", got, err)
	}
	in := dto.PolicySourceEdit{
		Title:         "示例公告",
		URL:           testPolicyURL,
		Enabled:       true,
		IntervalHours: 24,
	}
	_, err = s.SaveSource(ctx, 42, 0, in)
	aitest.RequireCode(t, err, 422)
	in.URL = prefix + "notice.html"
	source, err := s.SaveSource(ctx, 42, 0, in)
	if err != nil || !source.Monitoring {
		t.Fatal(source, err)
	}
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", prefix)
	zero := dto.PolicySettings{
		Revision:       saved.Revision,
		SourceURLs:     []string{},
		SourcePrefixes: []string{},
	}
	_, err = s.checkSource(ctx, 42, source.ID, source.Revision, func(context.Context, string) (string, error) {
		var saveErr error
		zero, saveErr = other.SaveSettings(ctx, 43, zero)
		if saveErr != nil {
			t.Fatal(saveErr)
		}
		return "撤销授权之前取得的原文", nil
	})
	aitest.RequireCode(t, err, 409)
	_, err = s.SaveSettings(ctx, 42, saved)
	aitest.RequireCode(t, err, 409)
	got, err = s.Settings(ctx)
	if err != nil || got.Revision != 2 || !reflect.DeepEqual(got, zero) {
		t.Fatal("显式清空后不得重新使用环境值", got, err)
	}
	stored, err := repos.Policies.Source(source.ID)
	if err != nil || stored.Material != "" || stored.AttemptedAt == nil || stored.NextCheckAt.Sub(*stored.AttemptedAt) > policysource.CheckGap+time.Second {
		t.Fatal("撤销授权后写入了原文", err)
	}
	list, err := s.Sources(ctx, 1, 20)
	if err != nil || len(list.Items) != 1 || list.Items[0].Monitoring || list.Items[0].Trusted {
		t.Fatal("来源授权仍使用旧配置", list, err)
	}
	if err := home.Update(map[string]json.RawMessage{
		"ai_policy_settings": json.RawMessage("{}"),
	}); err == nil {
		t.Fatal("首页设置不能写入监测配置")
	}
	if current, err := s.Settings(ctx); err != nil || !reflect.DeepEqual(current, zero) {
		t.Fatal("拒绝写入后监测配置必须保持原样", err)
	}
	for _, raw := range []string{"{}", `{"revision":2,"source_urls":[],"source_prefixes":[],"monitor_enabled":true}`,
		`{"revision":3,"source_urls":[],"source_prefixes":[],"monitor_enabled":true,"auto_review":true,"model_daily_limit":1,"embed_model":""}`} {
		// 仅隔离库直接制造损坏记录，正常写入入口均应拒绝这些值。
		if err := tx.Table("ai_policy_settings").Where("id = 1").Update("config_value", raw).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := s.Settings(ctx); err == nil {
			t.Fatal("损坏的配置不能回退环境授权")
		}
		if _, err := s.SaveSettings(ctx, 43, zero); err == nil {
			t.Fatal("旧表单不能覆盖损坏的快照")
		}
	}
	if err := tx.Exec("DELETE FROM ai_policy_settings WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Settings(ctx); err == nil {
		t.Fatal("配置丢失不能重新启用环境授权")
	}
	if _, err := s.SaveSettings(ctx, 43, cfg); err == nil {
		t.Fatal("不能重新创建丢失的配置")
	}
}

func TestPolicyMonitorReloadMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	ctx := t.Context()
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "false")
	src := automationtest.AddSource(t, r, now, "", "本地测试原文", false)
	s.MonitorOnce(ctx, func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		t.Fatal("监测关闭时不应调用模型")
		return maintenance.Decision{}, ai.ErrDisabled
	})
	if run, err := r.Intake(src.ID); err != nil || run.Status != "" {
		t.Fatal("关闭监测时领取了任务", run, err)
	}
	cfg := envPolicySettings().PolicySettings
	cfg.MonitorEnabled = true
	if _, err := s.SaveSettings(ctx, 7, cfg); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.MonitorOnce(ctx, func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		calls++
		return maintenance.Decision{Action: "irrelevant"}, nil
	})
	if calls != 1 {
		t.Fatal("未在下一轮启用监测", calls)
	}
}

func TestPolicyCheckDuringSettingsChangeMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	ctx := t.Context()
	src := automationtest.AddSource(t, r, now, "", "初始原文", false)
	_, err := s.checkSource(ctx, 7, src.ID, src.Revision, func(context.Context, string) (string, error) {
		cfg := envPolicySettings().PolicySettings
		for _, enabled := range []bool{false, true} {
			cfg.MonitorEnabled = enabled
			saved, err := s.SaveSettings(ctx, 7, cfg)
			if err != nil {
				t.Fatal(err)
			}
			cfg = saved
		}
		return "过期的原文", nil
	})
	aitest.RequireCode(t, err, 409)
	row, err := r.Source(src.ID)
	if err != nil || row.Material != src.Material || row.AttemptedAt == nil || row.NextCheckAt.Sub(*row.AttemptedAt) != policysource.CheckGap {
		t.Fatal("旧响应覆盖了原文或未保留检查间隔", err)
	}
}
