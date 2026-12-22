package service

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

func TestPublicSiteConfigMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	// 固定时间，确保两次合法写入完全落在同一秒。
	now := time.Now().Truncate(time.Second)
	tx = tx.Session(&gorm.Session{NowFunc: func() time.Time { return now }})
	repos := repository.New(tx)
	svc := New(repos, &config.Config{})
	defer repository.SetDefaultDB(nil)

	if err := tx.Where("config_key = ?", "site").Delete(&model.HomeConfig{}).Error; err != nil {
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
	settings, err := svc.HomeConfig.GetSiteConfig()
	if err != nil || settings.Revision != 0 || settings.SiteName == "" {
		t.Fatal("首次读取", err)
	}
	settings.ContactEmail = "support@example.com"
	settings.NotificationEmail = "private@example.com"
	if err := svc.HomeConfig.UpdateSiteConfig(settings, 42); err != nil {
		t.Fatal(err)
	}
	first := version()
	if first == before || settings.Revision != 1 {
		t.Fatal("admin save did not invalidate public site config")
	}
	old, err := repos.HomeConfig.FindByKey("site")
	if err != nil {
		t.Fatal(err)
	}
	settings.SeoTitle = "second"
	if err := svc.HomeConfig.UpdateSiteConfig(settings, 43); err != nil {
		t.Fatal(err)
	}
	if first == version() || settings.Revision != 2 {
		t.Fatal("同秒第二次保存未更新官网版本")
	}
	// 在提交前已读过旧快照的请求，必须在数据库层拒绝。
	if saved, err := repos.HomeConfig.ReplaceSite(old, old.ConfigValue); err != nil || saved {
		t.Fatal("过期快照写入", err)
	}
	if saved, err := repos.HomeConfig.ReplaceSite(nil, old.ConfigValue); err != nil || saved {
		t.Fatal("并发首写覆盖", err)
	}
	row, err := repos.HomeConfig.FindByKey("site")
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		UpdatedBy uint64 `json:"updated_by"`
	}
	if json.Unmarshal(row.ConfigValue, &meta) != nil || meta.UpdatedBy != 43 {
		t.Fatal("网站设置未保留操作人")
	}
	public, err := svc.HomeConfig.GetPublicSiteConfig()
	if err != nil || public.ContactEmail != settings.ContactEmail || public.SeoTitle != "second" {
		t.Fatalf("public settings: %v, %v", public, err)
	}
	admin, err := svc.HomeConfig.GetSiteConfig()
	if err != nil || admin.NotificationEmail != settings.NotificationEmail || admin.ContactEmail != settings.ContactEmail {
		t.Fatalf("admin settings: %v, %v", admin, err)
	}
	for _, invalid := range []string{"null", "[]", `{"revision":"bad"}`, `{"revision":null}`} {
		if err := tx.Model(&model.HomeConfig{}).Where("config_key = ?", "site").Update("config_value", invalid).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := svc.HomeConfig.GetSiteConfig(); err == nil {
			t.Fatal("损坏记录被当作有效设置", invalid)
		}
		if err := svc.HomeConfig.UpdateSiteConfig(DefaultSiteConfig(), 44); err == nil || errors.Is(err, ErrSiteConflict) {
			t.Fatal("损坏记录不应被覆盖", err)
		}
	}
}

// 不同连接分别发起首写。只使用空测试库中未被种子数据占用的键。
func TestConcurrentConfigMySQL(t *testing.T) {
	db := openServiceTestDB(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := &HomeConfigService{repo: repos.HomeConfig}
	keys := []string{"site", "advantage_section"}
	var existing int64
	if err := db.Model(&model.HomeConfig{}).Where("config_key IN ?", keys).Count(&existing).Error; err != nil || existing != 0 {
		t.Fatal("并发首写样例需要空闲的测试键", existing, err)
	}
	defer func() {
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
				cfg := DefaultSiteConfig()
				cfg.SiteName, cfg.Revision = name, revision
				results <- svc.UpdateSiteConfig(cfg, uint64(10+i))
			}()
		}
		close(start)
		var success, conflicts int
		for range 2 {
			switch err := <-results; {
			case err == nil:
				success++
			case errors.Is(err, ErrSiteConflict):
				conflicts++
			default:
				t.Error(err)
			}
		}
		got, err := svc.GetSiteConfig()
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
			results <- svc.Update(map[string]json.RawMessage{"advantage_section": json.RawMessage(raw)})
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	row, err := repos.HomeConfig.FindByKey("advantage_section")
	var section AdvantageSectionConfig
	if err != nil || json.Unmarshal(row.ConfigValue, &section) != nil || (section.SectionTitle != "甲" && section.SectionTitle != "乙") {
		t.Fatal("并发首写后区块异常", err)
	}
}
