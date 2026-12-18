package service

import (
	"testing"
	"time"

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
	svc := New(repository.New(tx), &config.Config{})
	defer repository.SetDefaultDB(nil)

	// 旧记录和更新必须有不同的时间戳，不能依赖数据库的亚秒精度。
	if err := tx.Model(&model.HomeConfig{}).Where("config_key = ?", "site").
		UpdateColumn("updated_at", time.Now().Add(-time.Hour)).Error; err != nil {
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
	settings := DefaultSiteConfig()
	settings.ContactEmail = "support@example.com"
	settings.NotificationEmail = "private@example.com"
	if err := svc.HomeConfig.UpdateSiteConfig(settings); err != nil {
		t.Fatal(err)
	}
	if version() == before {
		t.Fatal("admin save did not invalidate public site config")
	}
	public, err := svc.HomeConfig.GetPublicSiteConfig()
	if err != nil || public.ContactEmail != settings.ContactEmail {
		t.Fatalf("public settings: %v, %v", public, err)
	}
	admin, err := svc.HomeConfig.GetSiteConfig()
	if err != nil || admin.NotificationEmail != settings.NotificationEmail || admin.ContactEmail != settings.ContactEmail {
		t.Fatalf("admin settings: %v, %v", admin, err)
	}
}
