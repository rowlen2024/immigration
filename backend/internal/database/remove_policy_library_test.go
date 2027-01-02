package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

// TestRemovePolicyLibraryMySQL 用历史 SQL 建立知识库及共享权限，验证误删保护和 DDL 中断重试。
func TestRemovePolicyLibraryMySQL(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	run := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	count := func(sql string, want int64) {
		t.Helper()
		var got int64
		if err := db.Raw(sql).Scan(&got).Error; err != nil || got != want {
			t.Fatalf("%s: got %d, want %d, err %v", sql, got, want, err)
		}
	}
	const tables = `page_policy_refs, ai_policy_maintenance, ai_policy_events, ai_policy_versions, ai_policies,
  ai_policy_intakes, ai_policy_source_links, ai_policy_source_checks, ai_policy_sources,
  ai_policy_research, ai_policy_monitor_schedule, ai_policy_settings`
	reset := func() {
		run("DROP TABLE IF EXISTS " + tables)
		run("DROP TABLE IF EXISTS home_configs, media, operation_logs, user_permission_overrides, role_permissions, permissions, roles, users, migrations")
	}
	reset()
	t.Cleanup(reset)
	dir := t.TempDir()
	source := filepath.Join("..", "..", "database", "migrations")
	add := func(name string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(source, name+".up.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".up.sql"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	migrate := func() {
		t.Helper()
		if err := RunMigrations(db, dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"000001_create_users", "000011_create_media_and_config", "000024_create_rbac",
		"000034_add_ai_permissions", "000038_add_ai_body_permission", "000039_create_ai_policies",
		"000042_add_page_policy_refs", "000043_create_policy_sources", "000045_policy_knowledge",
		"000046_policy_automation", "000048_create_ai_policy_settings", "000051_page_policy_body_digest", "000053_policy_discovery"} {
		add(name)
	}
	migrate()
	run("INSERT INTO home_configs(config_key,config_value) VALUES ('ai_policy_settings',JSON_OBJECT()),('site',JSON_OBJECT('revision',5))")
	run("INSERT INTO ai_policies(policy_key,title,jurisdiction,program,topic,subject_type,owner_id) VALUES ('fixture','旧条目','地区','项目','内容','主体',1)")
	run("INSERT INTO users(username,password_hash) VALUES ('fixture','test')")
	run(`INSERT INTO user_permission_overrides(user_id,permission_id,effect)
  SELECT u.id,p.id,'deny' FROM users u JOIN permissions p WHERE p.code IN ('ai:policy','ai:body')`)
	run(`INSERT INTO role_permissions(role_id,permission_id)
  SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.code='editor' AND p.code IN ('ai:policy-publish','ai:seo')`)
	const file = "000067_remove_policy_library"
	add(file)
	run("UPDATE permissions SET module='other' WHERE code='ai:policy'")
	if err := RunMigrations(db, dir); err == nil || !strings.Contains(err.Error(), "ck_000067_known_definition") {
		t.Fatal("未知授权应在删表前阻止升级", err)
	}
	count("SELECT COUNT(*) FROM ai_policies", 1)
	run("UPDATE permissions SET module='ai' WHERE code='ai:policy'")
	check := func() {
		t.Helper()
		for _, table := range strings.Split(tables, ",") {
			if db.Migrator().HasTable(strings.TrimSpace(table)) {
				t.Fatal("残留表", table)
			}
		}
		count("SELECT COUNT(*) FROM permissions WHERE code IN ('ai:policy','ai:policy-publish')", 0)
		count("SELECT COUNT(*) FROM home_configs WHERE config_key='ai_policy_settings'", 0)
		count("SELECT COUNT(*) FROM home_configs WHERE config_key='site' AND config_value->>'$.revision'='5'", 1)
		count("SELECT COUNT(*) FROM user_permission_overrides", 1)
		count("SELECT COUNT(*) FROM user_permission_overrides o JOIN permissions p ON p.id=o.permission_id WHERE p.code='ai:body' AND o.effect='deny'", 1)
		count("SELECT COUNT(*) FROM role_permissions r LEFT JOIN permissions p ON p.id=r.permission_id WHERE p.id IS NULL", 0)
		count("SELECT COUNT(*) FROM role_permissions rp JOIN roles r ON r.id=rp.role_id JOIN permissions p ON p.id=rp.permission_id WHERE r.code='editor' AND p.code='ai:seo'", 1)
		count("SELECT COUNT(*) FROM role_permissions rp JOIN roles r ON r.id=rp.role_id JOIN permissions p ON p.id=rp.permission_id WHERE r.code='admin' AND p.module='ai'", 5)
	}
	migrate()
	check()
	// 模拟删表已提交，权限和旧配置尚未清理、迁移未登记。
	run("DELETE FROM migrations WHERE name='" + file + ".up.sql'")
	run("INSERT INTO home_configs(config_key,config_value) VALUES ('ai_policy_settings',JSON_OBJECT())")
	run("INSERT INTO permissions(code,name,module,action) VALUES ('ai:policy','旧授权','ai','policy')")
	migrate()
	migrate()
	check()
}
