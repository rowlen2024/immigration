//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  网站配置迁移、重试与反向同步演练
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
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/site"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/gorm"
)

// settingsMigrationFixture 将网站配置迁移放入独立的升级与回退流程。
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
func newSettingsMigrationFixture(t *testing.T) settingsMigrationFixture {
	const name = "000049_create_site_settings"
	const constraint = "ck_site_settings_rollback_safe"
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
		run("DROP TABLE IF EXISTS site_settings, home_configs, operation_logs, migrations")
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

// legacyHomeTimestamps 复现升级前已经使用毫秒时间列的旧库，供两种配置的回退测试使用。
const legacyHomeTimestamps = `ALTER TABLE home_configs
	MODIFY created_at DATETIME(3) NULL, MODIFY updated_at DATETIME(3) NULL`

// TestSiteSettingsMigration 覆盖旧站点未保存、无版本、已保存、升级重试和回退后的再升级。
func TestSiteSettingsMigration(t *testing.T) {
	f := newSettingsMigrationFixture(t)
	repos := repository.New(f.db)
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
	f.run(legacyHomeTimestamps)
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
