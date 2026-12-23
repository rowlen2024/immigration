//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策监测和网站配置迁移、重试与反向同步演练
//
//  Date: 2026-12-22
//  Author: mixlinker

package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service/policy"
	"mygo-immigration/backend/internal/service/site"
)

// settingsMigrationFixture 将两次配置迁移放入各自独立的升级与回退流程。
type settingsMigrationFixture struct {
	// db 是本次演练的隔离连接。
	db *gorm.DB
	// run 在隔离库构造升级前后的数据。
	run func(string, ...any)
	// migrate 执行实际的单文件升级与登记。
	migrate func()
	// rollback 用同一连接执行完整反向同步，参数表示是否预期被阻止。
	rollback func(bool)
	// check 验证不包含配置原文的数据库断言。
	check func(string)
}

// newSettingsMigrationFixture 准备旧表并模拟建表成功、复制和登记前中断。
func newSettingsMigrationFixture(t *testing.T, name, constraint string) settingsMigrationFixture {
	t.Helper()
	db := testdb.Open(t, testdb.Migration)
	// read 读取实际交付的迁移文件。
	read := func(file string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", file))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// run 在专用迁移库构造旧版本和登记中断的状态。
	run := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	// reset 仅移除两个迁移用例涉及的测试表。
	reset := func() {
		run("DROP TABLE IF EXISTS site_settings, ai_policy_settings, home_configs, operation_logs, migrations")
	}
	reset()
	t.Cleanup(reset)
	for _, stmt := range splitStatements(string(read("000011_create_media_and_config.up.sql"))) {
		if strings.Contains(stmt, "home_configs") || strings.Contains(stmt, "operation_logs") {
			run(stmt)
		}
	}
	dir := t.TempDir()
	up := read(name + ".up.sql")
	if err := os.WriteFile(filepath.Join(dir, name+".up.sql"), up, 0o600); err != nil {
		t.Fatal(err)
	}
	// migrate 通过正式迁移入口应用或重试本次升级。
	migrate := func() {
		t.Helper()
		if err := RunMigrations(db, dir); err != nil {
			t.Fatal(err)
		}
	}
	down := splitStatements(string(read(name + ".down.sql")))
	// rollback 固定连接并在第一处异常时回滚，模拟停写窗口中的运维脚本。
	rollback := func(blocked bool) {
		t.Helper()
		err := db.Connection(func(conn *gorm.DB) error {
			// 每次执行使用独立语句，避免预期的约束错误阻止同一连接执行回滚。
			session := conn.Session(&gorm.Session{})
			for _, stmt := range down {
				if err := session.Exec(stmt).Error; err != nil {
					if rollbackErr := session.Exec("ROLLBACK").Error; rollbackErr != nil {
						return rollbackErr
					}
					return err
				}
			}
			return nil
		})
		if blocked {
			if err == nil || !strings.Contains(err.Error(), constraint) {
				t.Fatal("回退未按预期阻断", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
	// check 校对快照内容、操作者、时间和迁移登记，不打印配置原文。
	check := func(query string) {
		t.Helper()
		var ok bool
		if err := db.Raw(query).Row().Scan(&ok); err != nil || !ok {
			t.Fatal(query, err)
		}
	}
	run(splitStatements(string(up))[0])
	return settingsMigrationFixture{
		db:       db,
		run:      run,
		migrate:  migrate,
		rollback: rollback,
		check:    check,
	}
}

// TestPolicySettingsMigration 验证未保存、迁移中断、升级后撤权和回退后再升级。
func TestPolicySettingsMigration(t *testing.T) {
	fixture := newSettingsMigrationFixture(t, "000048_create_ai_policy_settings", "ck_policy_settings_rollback_safe")
	db, run, migrate, rollback, check := fixture.db, fixture.run, fixture.migrate, fixture.rollback, fixture.check
	// equal 对照完整 JSON 和记录时间，不能只比较修订号。
	const equal = `SELECT s.config_value = h.config_value AND s.created_at = h.created_at
		AND s.updated_at = h.updated_at FROM ai_policy_settings s
		JOIN home_configs h ON h.config_key = 'ai_policy_settings' WHERE s.id = 1`
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := policy.New(repos.Policies)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "25")
	t.Setenv("AI_POLICY_SOURCE_URLS", "https://www.immd.gov.hk/hks/")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "https://www.immd.gov.hk/hks/news/")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_EMBED_MODEL", "local-model")
	// 模拟建表成功后执行中断，恢复时不能用一份空设置遮蔽环境初值。
	migrate()
	cfg, err := svc.Settings(t.Context())
	if err != nil || cfg.Revision != 0 || !cfg.MonitorEnabled || !cfg.AutoReview || cfg.ModelDailyLimit != 25 ||
		len(cfg.SourceURLs) != 1 || len(cfg.SourcePrefixes) != 1 || cfg.EmbedModel != "local-model" {
		t.Fatal("初始配置未沿用环境值", err)
	}
	rollback(false)
	check("SELECT COUNT(*) = 0 FROM home_configs WHERE config_key = 'ai_policy_settings'")
	check("SELECT COUNT(*) = 0 FROM migrations")
	migrate()
	if _, err := svc.SaveSettings(t.Context(), 17, cfg); err != nil {
		t.Fatal(err)
	}
	rollback(false)
	check(equal)
	// 旧程序启动时还会执行模型迁移。重新升级须保留随后产生的修订和时间精度。
	if err := db.AutoMigrate(&model.HomeConfig{}); err != nil {
		t.Fatal(err)
	}
	run(`UPDATE home_configs SET config_value = JSON_SET(config_value, '$.revision', 6, '$.updated_by', 21),
		created_at = '2026-01-01 00:00:00.123', updated_at = '2026-02-02 00:00:00.456' WHERE config_key = 'ai_policy_settings'`)
	migrate()
	check(equal)
	check("SELECT revision = 6 FROM ai_policy_settings WHERE id = 1")
	// 另一次全新升级从既有旧键开始，保留旧键用于后续回退对照。
	run("DROP TABLE ai_policy_settings")
	run("DELETE FROM migrations")
	migrate()
	check(equal)
	empty := dto.PolicySettings{
		Revision:       6,
		SourceURLs:     []string{},
		SourcePrefixes: []string{},
	}
	if _, err := svc.SaveSettings(t.Context(), 35, empty); err != nil {
		t.Fatal(err)
	}
	run("DELETE FROM migrations")
	migrate()
	check("SELECT config_value->>'$.revision' = '6' FROM home_configs WHERE config_key = 'ai_policy_settings'")
	rollback(false)
	check(equal)
	check("SELECT COUNT(*) = 0 FROM migrations")
	migrate()
	row, err := repos.Policies.PolicySettings(false)
	if err != nil || row.Revision != 7 || row.UpdatedBy != 35 || row.MonitorEnabled || row.AutoReview ||
		row.ModelDailyLimit != 0 || row.EmbedModel != "" || len(row.SourceURLs) != 0 || len(row.SourcePrefixes) != 0 {
		t.Fatal("回退或重启丢失撤权、清空或操作人信息", err)
	}
	// 旧端同版本异值、版本领先以及新端意外丢行时，不能静默覆盖或放行回退。
	run("UPDATE home_configs SET config_value = JSON_SET(config_value, '$.updated_by', 36)")
	rollback(true)
	run("UPDATE home_configs SET config_value = JSON_SET(config_value, '$.revision', 8)")
	rollback(true)
	run("DELETE FROM ai_policy_settings")
	rollback(true)
	migrate()
	if _, err := svc.Settings(t.Context()); err == nil {
		t.Fatal("已登记的迁移不能在重启后恢复旧授权")
	}
	check("SELECT COUNT(*) = 1 FROM migrations")
	check("SELECT config_value->>'$.revision' = '8' FROM home_configs WHERE config_key = 'ai_policy_settings'")
	// 原始记录虽有版本但缺少授权字段时，复制完成也不能通过启动时的业务读取。
	run("DELETE FROM migrations")
	run("UPDATE home_configs SET config_value = JSON_OBJECT('revision', 8)")
	migrate()
	if _, err := svc.Settings(t.Context()); err == nil {
		t.Fatal("旧记录损坏不能回退到环境初值")
	}
}

// TestSiteSettingsMigration 覆盖旧站点未保存、无版本、已保存、升级重试和回退后的再升级。
func TestSiteSettingsMigration(t *testing.T) {
	f := newSettingsMigrationFixture(t, "000049_create_site_settings", "ck_site_settings_rollback_safe")
	repos := repository.New(f.db)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{}).Site
	// equal 在改动前后核对 JSON、操作者及记录时间。
	const equal = `SELECT s.config_value = h.config_value AND s.created_at = h.created_at
        AND s.updated_at = h.updated_at FROM site_settings s
        JOIN home_configs h ON h.config_key = 'site' WHERE s.id = 1`
	f.migrate()
	cfg, err := svc.GetSiteConfig()
	if err != nil || cfg.Revision != 0 || cfg.SiteName != site.DefaultConfig().SiteName {
		t.Fatal("未配置时应读取默认值", err)
	}
	f.rollback(false)
	f.check("SELECT COUNT(*) = 0 FROM home_configs")
	f.check("SELECT COUNT(*) = 0 FROM migrations")
	f.migrate()
	cfg.NotificationEmail = "ops@example.com"
	if err := svc.UpdateSiteConfig(cfg, 21); err != nil {
		t.Fatal(err)
	}
	f.rollback(false)
	f.check(equal)
	f.check("SELECT COUNT(*) = 0 FROM migrations")
	// 旧程序保存后重新部署新版，应迁入更新的版本。
	f.run(`UPDATE home_configs SET config_value=JSON_SET(config_value, '$.revision', 3, '$.updated_by', 35)`)
	f.migrate()
	f.check(equal)
	f.check("SELECT revision=3 FROM site_settings WHERE id=1")
	// 另一处旧环境有站点配置但没有修订号，并且已经启用了毫秒级时间列。
	f.run("DELETE FROM migrations")
	f.run("DROP TABLE site_settings")
	if err := f.db.AutoMigrate(&model.HomeConfig{}); err != nil {
		t.Fatal(err)
	}
	f.run(`UPDATE home_configs SET config_value='{"site_name":"原站点","same_as":[],"notification_email":"old@example.com","updated_by":15}',
        created_at='2026-01-02 03:04:05.123', updated_at='2026-02-03 04:05:06.456'`)
	f.migrate()
	f.check(equal)
	cfg, err = svc.GetSiteConfig()
	if err != nil || cfg.SiteName != "原站点" || cfg.SameAs == nil || cfg.Revision != 0 {
		t.Fatal("旧版记录未完整保留", err)
	}
	cfg.NotificationEmail = ""
	cfg.SeoTitle = "新标题"
	if err := svc.UpdateSiteConfig(cfg, 42); err != nil {
		t.Fatal(err)
	}
	f.run("DELETE FROM migrations")
	f.migrate()
	f.check("SELECT config_value->>'$.notification_email' = 'old@example.com' FROM home_configs")
	f.check("SELECT revision=1 AND config_value->>'$.updated_by'='42' FROM site_settings")
	f.rollback(false)
	f.check(equal)
	f.check("SELECT COUNT(*) = 0 FROM migrations")
	f.migrate()
	cfg, err = svc.GetSiteConfig()
	if err != nil || cfg.NotificationEmail != "" || cfg.SeoTitle != "新标题" || cfg.Revision != 1 {
		t.Fatal("回退及重启丢失最新配置", err)
	}
	f.run(`UPDATE home_configs SET config_value=JSON_SET(config_value, '$.site_name', '版本分歧')`)
	f.rollback(true)
	f.run(`UPDATE home_configs SET config_value=JSON_SET(config_value, '$.revision', 2)`)
	f.rollback(true)
	f.run("DELETE FROM site_settings")
	f.rollback(true)
	f.migrate()
	if _, err := svc.GetSiteConfig(); err == nil {
		t.Fatal("缺失单例不能自动恢复过时的站点配置")
	}
	f.run("DELETE FROM migrations")
	f.run(`UPDATE home_configs SET config_value='{"site_name":[]}'`)
	f.migrate()
	if _, err := svc.GetSiteConfig(); err == nil {
		t.Fatal("旧记录损坏不能被默认配置掩盖")
	}
}
