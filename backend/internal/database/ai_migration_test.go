package database

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

// Exercise retries after DDL, preserve configured versions and roll back only
// the AI additions. This uses the disposable DDL schema, never application data.
func TestAIMigrationRetryAndRollback(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	run := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	reset := func() {
		run("DROP TABLE IF EXISTS ai_policy_intakes, ai_policy_maintenance, ai_policy_research, ai_policy_verifications, ai_policy_monitor_schedule, ai_policy_source_links")
		run("DROP TABLE IF EXISTS ai_policy_source_checks, ai_policy_sources")
		run("DROP TABLE IF EXISTS ai_policy_events, ai_policy_versions, ai_policies")
		run("DROP TABLE IF EXISTS ai_skill_versions, ai_skills, ai_daily_usage, ai_model_settings")
		run("DROP TABLE IF EXISTS user_permission_overrides, role_permissions, permissions, roles, users, migrations")
	}
	reset()
	t.Cleanup(reset)
	names := []string{"000001_create_users", "000024_create_rbac", "000034_add_ai_permissions", "000035_create_ai_model_settings", "000036_create_ai_daily_usage", "000037_create_ai_skills", "000038_add_ai_body_permission", "000039_create_ai_policies"}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	dir := t.TempDir()
	addMigration := func(name string) {
		t.Helper()
		file := name + ".up.sql"
		if err := os.WriteFile(filepath.Join(dir, file), read(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range names {
		addMigration(name)
	}
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	run("UPDATE ai_skills SET draft_revision=9 WHERE skill_key='seo-news'")
	run("UPDATE ai_model_settings SET version=7,enabled=TRUE,model='test',base_url='https://gateway.example/v1',token_cipher=X'010203'")
	run("INSERT INTO ai_policies (policy_key,title,jurisdiction,program,topic,subject_type,owner_id,draft_revision) VALUES ('sample','演练','测试区','示例','续签','申请人',1,11)")
	// 先升级有生效配置的旧库，再模拟 DDL 成功但迁移记录缺失。
	const proxyMigration = "000040_add_ai_use_proxy"
	const writingMigration = "000041_add_ai_writing_skills"
	names = append(names, proxyMigration, writingMigration)
	addMigration(proxyMigration)
	addMigration(writingMigration)
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	count := func(sql string, want int) {
		t.Helper()
		var got int
		if err := db.Raw(sql).Scan(&got).Error; err != nil || got != want {
			t.Fatalf("%s expected %d got %d %v", sql, want, got, err)
		}
	}
	const saved = "SELECT COUNT(*) FROM ai_model_settings WHERE version=7 AND enabled=TRUE AND model='test' AND token_cipher=X'010203'"
	count(saved+" AND provider='sub2api' AND base_url='https://gateway.example/v1' AND use_proxy=FALSE", 1)
	run("UPDATE ai_model_settings SET provider='openai',base_url='https://api.openai.com/v1',use_proxy=TRUE")
	run("UPDATE ai_skills SET draft_revision=5,draft=JSON_OBJECT('steps','团队修改') WHERE skill_key='writing-common'")
	run("UPDATE ai_skill_versions SET note='已有版本' WHERE skill_key='writing-seo' AND version=1")
	run("DELETE FROM migrations WHERE name LIKE '00003%' OR name IN ('" + proxyMigration + ".up.sql','" + writingMigration + ".up.sql')")
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	const openAI = saved + " AND provider='openai' AND base_url='https://api.openai.com/v1'"
	count(openAI+" AND use_proxy=TRUE", 1)
	count("SELECT COUNT(*) FROM ai_skills WHERE draft_revision=9", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key IN ('seo-common','seo-page','seo-news','seo-category')", 4)
	count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-common' AND draft_revision=5 AND draft->>'$.steps'='团队修改'", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-seo' AND version=1 AND note='已有版本'", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions v JOIN ai_skills s USING(skill_key) WHERE v.skill_key LIKE 'writing-%' AND v.version=1 AND s.active_version=1 AND v.suite_version=1 AND JSON_LENGTH(v.rules)=4 AND JSON_LENGTH(v.dependencies)=IF(v.skill_key='writing-common',5,1)", 6)
	// 退役前模拟旧键的自定义历史和一个同前缀但无关的扩展技能。
	run("INSERT INTO ai_skill_versions(skill_key,version,note,rules,dependencies) SELECT skill_key,2,'团队版',rules,dependencies FROM ai_skill_versions WHERE skill_key='seo-news' AND version=1")
	run("UPDATE ai_skills SET active_version=2,draft=JSON_OBJECT('steps','旧稿') WHERE skill_key='seo-news'")
	run("INSERT INTO ai_skills(skill_key, draft_revision) VALUES ('seo-news-extra', 9)")
	run("INSERT INTO ai_skill_versions(skill_key,version,note,rules,dependencies) VALUES ('seo-news-extra',1,'保留',JSON_OBJECT(),JSON_OBJECT())")
	const retire = "000044_remove_legacy_ai_skills"
	addMigration(retire)
	names = append(names, retire)
	for range 2 {
		run("DELETE FROM migrations WHERE name='" + retire + ".up.sql'")
		if err := RunMigrations(db, dir); err != nil {
			t.Fatal(err)
		}
		count("SELECT COUNT(*) FROM ai_skills WHERE skill_key IN ('seo-common','seo-page','seo-news','seo-category')", 0)
		count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key IN ('seo-common','seo-page','seo-news','seo-category')", 0)
		count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='seo-news-extra' AND draft_revision=9", 1)
		count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='seo-news-extra' AND note='保留'", 1)
		count("SELECT COUNT(*) FROM ai_skills WHERE skill_key LIKE 'writing-%'", 6)
		count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key LIKE 'writing-%'", 6)
	}
	// 先模拟只有旧版政策和来源的库，再模拟自动维护 DDL 已完成但登记丢失。
	for _, name := range []string{"000043_create_policy_sources", "000045_policy_knowledge"} {
		names = append(names, name)
		addMigration(name)
	}
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	run("INSERT INTO ai_policy_sources(title,url,owner_id,material,next_check_at) VALUES('合成材料','https://www.gov.hk/test',1,'旧正文',NOW())")
	const automation = "000046_policy_automation"
	addMigration(automation)
	names = append(names, automation)
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	count("SELECT COUNT(*) FROM ai_policies WHERE NOT maintenance_paused AND policy_key='sample'", 1)
	count("SELECT COUNT(*) FROM ai_policy_sources WHERE NOT intake AND material='旧正文'", 1)
	run("UPDATE ai_policies SET maintenance_paused=TRUE WHERE policy_key='sample'")
	run("UPDATE ai_policy_sources SET intake=TRUE WHERE title='合成材料'")
	run("INSERT INTO ai_policy_intakes(source_id,status,attempts) SELECT id,'retrying',2 FROM ai_policy_sources WHERE title='合成材料'")
	if db.Migrator().HasTable("ai_policy_verifications") {
		t.Fatal("新装不应创建旧核验表")
	}
	// 曾执行早期 000045 的实例已登记该迁移，须由后续迁移清理。
	run("CREATE TABLE ai_policy_verifications (policy_id BIGINT UNSIGNED PRIMARY KEY)")
	run("INSERT INTO ai_policy_verifications SELECT id FROM ai_policies WHERE policy_key='sample'")
	const retireVerifications = "000047_remove_policy_verifications"
	addMigration(retireVerifications)
	names = append(names, retireVerifications)
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasTable("ai_policy_verifications") {
		t.Fatal("升级后仍存在旧核验表")
	}
	run("DELETE FROM migrations WHERE name='" + retireVerifications + ".up.sql'")
	run("DELETE FROM migrations WHERE name='" + automation + ".up.sql'")
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	count("SELECT COUNT(*) FROM ai_policies WHERE maintenance_paused AND policy_key='sample'", 1)
	count("SELECT COUNT(*) FROM ai_policy_sources WHERE intake AND material='旧正文'", 1)
	count("SELECT COUNT(*) FROM ai_policy_intakes WHERE status='retrying' AND attempts=2", 1)
	count("SELECT COUNT(*) FROM ai_policies WHERE policy_key='sample' AND draft_revision=11", 1)
	count("SELECT COUNT(*) FROM permissions WHERE module='ai'", 7)
	count("SELECT COUNT(*) FROM role_permissions rp JOIN roles r ON r.id=rp.role_id JOIN permissions p ON p.id=rp.permission_id WHERE p.module='ai' AND r.code='admin'", 7)
	count("SELECT COUNT(*) FROM role_permissions rp JOIN roles r ON r.id=rp.role_id JOIN permissions p ON p.id=rp.permission_id WHERE p.module='ai' AND r.code<>'admin'", 0)
	// 回滚若遇到后续授权，保留对应的权限码，避免连带删除个人覆盖。
	run("INSERT INTO users(username,password_hash) VALUES ('ai-fixture','not-a-password')")
	run("INSERT INTO user_permission_overrides(user_id,permission_id,effect) SELECT u.id,p.id,'deny' FROM users u JOIN permissions p WHERE u.username='ai-fixture' AND p.code='ai:policy-publish'")
	run("INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.code='editor' AND p.code IN ('ai:policy','ai:body')")
	for i := len(names) - 1; i >= 6; i-- {
		for _, sql := range splitStatements(string(read(names[i] + ".down.sql"))) {
			run(sql)
		}
	}
	count("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='ai_model_settings' AND COLUMN_NAME='use_proxy'", 0)
	count(openAI, 1)
	count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-common' AND draft_revision=5", 1)
	count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='seo-news'", 0)
	count("SELECT COUNT(*) FROM user_permission_overrides u JOIN permissions p ON p.id=u.permission_id WHERE p.code='ai:policy-publish' AND u.effect='deny'", 1)
	count("SELECT COUNT(*) FROM role_permissions rp JOIN roles r ON r.id=rp.role_id JOIN permissions p ON p.id=rp.permission_id WHERE p.module='ai' AND r.code='editor'", 2)
	run("DELETE FROM user_permission_overrides WHERE user_id IN (SELECT id FROM users WHERE username='ai-fixture')")
	run("DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code='editor') AND permission_id IN (SELECT id FROM permissions WHERE module='ai')")
	// 来源、核验和自动维护三组表已经按依赖顺序拆除，旧版 000045 的
	// down 依赖来源表仍存在。其余权限迁移仍重复回退，验证解除授权后可清理。
	for i := len(names) - 1; i >= 2; i-- {
		if names[i] == "000045_policy_knowledge" || names[i] == "000043_create_policy_sources" {
			continue
		}
		for _, sql := range splitStatements(string(read(names[i] + ".down.sql"))) {
			run(sql)
		}
	}
	count("SELECT COUNT(*) FROM permissions WHERE module='ai'", 0)
	count("SELECT COUNT(*) FROM permissions WHERE code='pages:write'", 1)
	for _, table := range []string{"ai_skills", "ai_skill_versions", "ai_daily_usage", "ai_model_settings", "ai_policies", "ai_policy_versions", "ai_policy_events", "ai_policy_sources", "ai_policy_intakes", "ai_policy_maintenance"} {
		if db.Migrator().HasTable(table) {
			t.Errorf("%s still exists", table)
		}
	}
}
