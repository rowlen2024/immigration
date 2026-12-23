//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  网站设置、首页和邮件通知集成验证
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/testmail"
	"mygo-immigration/backend/internal/service/lead"
	websettings "mygo-immigration/backend/internal/service/site"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPublicSiteConfigMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	// 固定时间，确保两次合法写入完全落在同一秒。
	now := time.Now().Truncate(time.Second)
	tx = tx.Session(&gorm.Session{NowFunc: func() time.Time { return now }})
	repos := repository.New(tx)
	svc := service.New(repos, &config.Config{})
	defer repository.SetDefaultDB(nil)

	if err := tx.Exec("UPDATE site_settings SET config_value=NULL, revision=0 WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	version := func() string {
		t.Helper()
		const key = "public:site-config"
		versions, err := svc.PublicVersion.Resolve([]string{key})
		if err != nil || versions[key] == "" {
			t.Fatalf("site config version: %v, %v", versions, err)
		}
		return versions[key]
	}
	before := version()
	if _, snapshot, err := svc.Site.GetPublicSiteConfig(); err != nil || snapshot != before {
		t.Fatal("默认设置版本不一致", snapshot, before, err)
	}
	settings, err := svc.Site.GetSiteConfig()
	if err != nil || settings.Revision != 0 || settings.SiteName == "" {
		t.Fatal("首次读取", err)
	}
	settings.ContactEmail = "support@example.com"
	settings.NotificationEmail = "private@example.com"
	if err := svc.Site.UpdateSiteConfig(settings, 42); err != nil {
		t.Fatal(err)
	}
	first := version()
	if first == before || settings.Revision != 1 {
		t.Fatal("admin save did not invalidate public site config")
	}
	old, err := repos.HomeConfig.SiteSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.SeoTitle = "second"
	if err := svc.Site.UpdateSiteConfig(settings, 43); err != nil {
		t.Fatal(err)
	}
	if first == version() || settings.Revision != 2 {
		t.Fatal("同秒第二次保存未更新官网版本")
	}
	// 在提交前已读过旧快照的请求，必须在数据库层拒绝。
	if saved, err := repos.HomeConfig.ReplaceSite(old, old.ConfigValue, model.OperationLog{}); err != nil || saved {
		t.Fatal("过期快照写入", err)
	}
	row, err := repos.HomeConfig.SiteSettings()
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		UpdatedBy uint64 `json:"updated_by"`
	}
	if json.Unmarshal(row.ConfigValue, &meta) != nil || meta.UpdatedBy != 43 {
		t.Fatal("网站设置未保留操作人")
	}
	public, snapshot, err := svc.Site.GetPublicSiteConfig()
	if err != nil || snapshot != version() || public.ContactEmail != settings.ContactEmail || public.SeoTitle != "second" {
		t.Fatalf("public settings: %v, %v", public, err)
	}
	admin, err := svc.Site.GetSiteConfig()
	if err != nil || admin.NotificationEmail != settings.NotificationEmail || admin.ContactEmail != settings.ContactEmail {
		t.Fatalf("admin settings: %v, %v", admin, err)
	}
	for _, invalid := range []string{"null", "[]", `{"revision":"bad"}`, `{"revision":null}`} {
		if err := tx.Model(&model.SiteSettings{}).Where("id = 1").Update("config_value", invalid).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Site.GetSiteConfig(); err == nil {
			t.Fatal("损坏记录被当作有效设置", invalid)
		}
		if err := svc.Site.UpdateSiteConfig(websettings.DefaultConfig(), 44); err == nil || errors.Is(err, websettings.ErrConflict) {
			t.Fatal("损坏记录不应被覆盖", err)
		}
	}
}

// TestSiteStorageBoundariesMySQL 验证新表中的图片、通知和审计事务不依赖旧配置。
func TestSiteStorageBoundariesMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	svc := service.New(repos, &config.Config{})
	if err := tx.Exec(`INSERT INTO home_configs(config_key,config_value) VALUES('site', '{"notification_email":"stale@example.com","site_logo":"/uploads/stale.png"}')`).Error; err != nil {
		t.Fatal(err)
	}
	settings, err := svc.Site.GetSiteConfig()
	if err != nil || settings.NotificationEmail != "" {
		t.Fatal("误读旧通知地址", err)
	}
	settings.SiteLogo = "/uploads/new-logo.png"
	settings.NotificationEmail = "private@example.com"
	settings.CustomHeadCode = "private-script"
	if err := svc.Site.UpdateSiteConfig(settings, 77); err != nil {
		t.Fatal(err)
	}
	// 启动检查沿用服务层的快照读取逻辑。
	if err := service.CheckSettings(t.Context(), repos); err != nil {
		t.Fatal(err)
	}
	refs := map[string]bool{
		"new-logo.png": false,
		"stale.png":    false,
	}
	if err := svc.Media.MarkReferencedFiles(refs); err != nil || !refs["new-logo.png"] || refs["stale.png"] {
		t.Fatal("媒体引用与当前站点不一致", refs, err)
	}
	var recipient string
	notifier := lead.NewEmailNotifier(svc.Site, testmail.UnexpectedProjects(t), testmail.MailerFunc(func(to, _, _ string) error {
		recipient = to
		return nil
	}))
	if err := notifier.Notify(model.Lead{}); err != nil || recipient != settings.NotificationEmail {
		t.Fatal("收件地址与网站当前设置不一致", err)
	}
	var log model.OperationLog
	if err := tx.Where("target = ? AND operator_id = ?", "site_settings", 77).Last(&log).Error; err != nil {
		t.Fatal(err)
	}
	var detail struct {
		// Revision 是本次已提交版本。
		Revision uint64 `json:"revision"`
		// Fields 只列出实际变化的字段名。
		Fields []string `json:"fields"`
	}
	if json.Unmarshal(log.Details, &detail) != nil || detail.Revision != settings.Revision ||
		strings.Join(detail.Fields, ",") != "custom_head_code,notification_email,site_logo" ||
		strings.Contains(string(log.Details), "private") || log.CreatedAt.IsZero() {
		t.Fatal("审计范围或版本错误")
	}
	// 模拟审计插入失败，网站修订及其他设置也必须一起回滚。
	if err := tx.Callback().Create().Before("gorm:create").Register("test:site_audit", func(q *gorm.DB) {
		if q.Statement.Table == "operation_logs" {
			q.AddError(errors.New("审计失败"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer tx.Callback().Create().Remove("test:site_audit")
	settings.SiteName = "不应保存"
	if err := svc.Site.UpdateSiteConfig(settings, 77); err == nil {
		t.Fatal("审计失败仍返回成功")
	}
	saved, err := svc.Site.GetSiteConfig()
	if err != nil || saved.SiteName == settings.SiteName || saved.Revision != detail.Revision {
		t.Fatal("配置未随审计失败回滚", err)
	}
	if err := tx.Exec("DELETE FROM site_settings WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}
	if err := service.CheckSettings(t.Context(), repos); err == nil {
		t.Fatal("单例丢失未阻断启动")
	}
	if _, err := svc.Site.GetSiteConfig(); err == nil {
		t.Fatal("单例丢失后错误读取默认配置")
	}
}

// 不同连接分别发起首写。只使用空测试库中未被种子数据占用的键。
func TestConcurrentConfigMySQL(t *testing.T) {
	db := servicetest.Open(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{})
	site, err := repos.HomeConfig.SiteSettings()
	if err != nil || site.ConfigValue != nil {
		t.Fatal("并发首写样例需要未配置的网站", err)
	}
	keys := []string{"advantage_section"}
	var existing int64
	if err := db.Model(&model.HomeConfig{}).Where("config_key IN ?", keys).Count(&existing).Error; err != nil || existing != 0 {
		t.Fatal("并发首写样例需要空闲的测试键", existing, err)
	}
	defer func() {
		if err := db.Exec("UPDATE site_settings SET config_value=NULL, revision=0 WHERE id=1").Error; err != nil {
			t.Error(err)
		}
		if err := db.Where("config_key IN ?", keys).Delete(&model.HomeConfig{}).Error; err != nil {
			t.Error(err)
		}
	}()
	run := func(revision uint64) {
		t.Helper()
		start := make(chan struct{})
		results := make(chan error, 2)
		for i, name := range []string{"甲", "乙"} {
			go func() {
				<-start
				cfg := websettings.DefaultConfig()
				cfg.SiteName, cfg.Revision = name, revision
				results <- svc.Site.UpdateSiteConfig(cfg, uint64(10+i))
			}()
		}
		close(start)
		var success, conflicts int
		for range 2 {
			switch err := <-results; {
			case err == nil:
				success++
			case errors.Is(err, websettings.ErrConflict):
				conflicts++
			default:
				t.Error(err)
			}
		}
		got, err := svc.Site.GetSiteConfig()
		if success != 1 || conflicts != 1 || err != nil || got.Revision != revision+1 {
			t.Fatal(success, conflicts, got, err)
		}
	}
	run(0)
	run(1)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, raw := range []string{`{"section_title":"甲"}`, `{"section_title":"乙"}`} {
		go func() {
			<-start
			results <- svc.HomeConfig.Update(map[string]json.RawMessage{"advantage_section": json.RawMessage(raw)})
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	rows, err := repos.HomeConfig.FindHomeSections([]string{"advantage_section"})
	var section homepage.AdvantageSectionConfig
	if err != nil || len(rows) != 1 || json.Unmarshal(rows[0].ConfigValue, &section) != nil || (section.SectionTitle != "甲" && section.SectionTitle != "乙") {
		t.Fatal("并发首写后区块异常", err)
	}
}
