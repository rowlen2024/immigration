//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证网站权限迁移的有效授权、重试和回退
//
//  Date: 2026-12-22
//  Author: mixlinker

package database

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/testdb"
)

// TestSitePermissionsMigration 使用独立迁移库验证管理员、自定义角色和两种个人覆盖。
func TestSitePermissionsMigration(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	// run 仅执行本用例的隔离库夹具和回退语句。
	run := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	// reset 按外键关系清理本次创建的表。
	reset := func() {
		run("DROP TABLE IF EXISTS user_permission_overrides, role_permissions, permissions, roles, users, migrations")
	}
	reset()
	t.Cleanup(reset)
	dir := t.TempDir()
	// read 从启动入口实际使用的目录取得迁移文件。
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// migrate 用真实文件名分别模拟旧库创建、升级及登记丢失后的重试。
	migrate := func(names ...string) {
		t.Helper()
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(dir, name), read(name), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := RunMigrations(db, dir); err != nil {
			t.Fatal(err)
		}
	}
	migrate("000001_create_users.up.sql", "000024_create_rbac.up.sql")
	run("INSERT INTO roles (code,name) VALUES ('custom','测试运营'),('empty','无角色授权')")
	run(`INSERT INTO role_permissions (role_id,permission_id)
		SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
		WHERE r.code='custom' AND p.module='settings'`)
	run(`INSERT INTO users (id,username,password_hash,role) VALUES
		(1,'admin','test','admin'), (2,'custom','test','custom'), (3,'allow','test','empty'),
		(4,'deny-read','test','admin'), (5,'deny-write','test','admin'), (6,'editor','test','editor'),
		(7,'viewer','test','viewer')`)
	run(`INSERT INTO user_permission_overrides (user_id,permission_id,effect)
		SELECT 3,id,'allow' FROM permissions WHERE module='settings'`)
	run(`INSERT INTO user_permission_overrides (user_id,permission_id,effect)
		SELECT IF(action='read',4,5),id,'deny' FROM permissions WHERE module='settings'`)

	rbac := repository.New(db).RBAC
	// check 通过实际角色和个人覆盖计算路径核对网站范围，不依赖权限编号。
	check := func(uid uint64, want ...string) {
		t.Helper()
		codes, err := rbac.FindEffectivePermissionCodes(uid)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, code := range codes {
			module, _, _ := strings.Cut(code, ":")
			switch module {
			case "settings", "seo", "integration", "notification", "canonical":
				got = append(got, code)
			}
		}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("用户 %d 的网站权限为 %v，预期 %v", uid, got, want)
		}
	}
	for _, uid := range []uint64{1, 2, 3} {
		check(uid, "settings:read", "settings:write")
	}
	check(4, "settings:write")
	check(5, "settings:read")

	// file 为模拟迁移登记中断时需要重新执行的完整文件名。
	const file = "000050_site_permissions.up.sql"
	migrate(file)
	// checkMigrated 确保升级、重试和兼容回退均不扩大普通账号权限，也不放开管理员个人拒绝。
	checkMigrated := func() {
		t.Helper()
		check(1, "settings:read", "settings:write", "seo:read", "seo:write", "integration:read", "integration:write",
			"notification:read", "notification:write", "canonical:read", "canonical:write")
		check(2, "settings:read", "settings:write")
		check(3, "settings:read", "settings:write")
		check(4, "settings:write", "seo:write", "integration:write", "notification:write", "canonical:write")
		check(5, "settings:read", "seo:read", "integration:read", "notification:read", "canonical:read")
		check(6, "settings:read")
		check(7, "settings:read")
	}
	checkMigrated()
	run("DELETE FROM migrations WHERE name=?", file)
	migrate()
	checkMigrated()

	// 新版管理员单独追加的分组授权及个人例外不能在迁移重试或回退时丢失。
	run(`INSERT INTO role_permissions (role_id,permission_id)
		SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
		WHERE r.code='custom' AND p.code='seo:read'`)
	run(`UPDATE user_permission_overrides o JOIN permissions p ON o.permission_id=p.id
		SET o.effect='allow' WHERE o.user_id=5 AND p.code='notification:write'`)
	run("DELETE FROM migrations WHERE name=?", file)
	migrate()
	for _, query := range splitStatements(string(read("000050_site_permissions.down.sql"))) {
		run(query)
	}
	check(2, "settings:read", "settings:write", "seo:read")
	check(5, "settings:read", "seo:read", "integration:read", "notification:read", "canonical:read", "notification:write")

	t.Run("操作日志只默认授予管理员", func(t *testing.T) {
		const file = "000066_operation_logs_permission.up.sql"
		checkLog := func(installed bool) {
			t.Helper()
			for _, uid := range []uint64{1, 2, 3, 6, 7} {
				codes, err := rbac.FindEffectivePermissionCodes(uid)
				if err != nil || slices.Contains(codes, "operation_logs:read") != (installed && uid == 1) {
					t.Fatal(uid, codes, err)
				}
			}
		}
		checkLog(false)
		migrate(file)
		run("DELETE FROM migrations WHERE name=?", file)
		migrate()
		checkLog(true)
		for _, query := range splitStatements(string(read("000066_operation_logs_permission.down.sql"))) {
			run(query)
		}
		checkLog(false)
		run("DELETE FROM migrations WHERE name=?", file)
		migrate()
		checkLog(true)
	})
}
