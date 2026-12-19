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
		run("DROP TABLE IF EXISTS ai_skill_versions, ai_skills, ai_daily_usage, ai_model_settings")
		run("DROP TABLE IF EXISTS user_permission_overrides, role_permissions, permissions, roles, users, migrations")
	}
	reset()
	t.Cleanup(reset)
	names := []string{"000001_create_users", "000024_create_rbac", "000034_add_ai_permissions", "000035_create_ai_model_settings", "000036_create_ai_daily_usage", "000037_create_ai_skills"}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	dir := t.TempDir()
	for _, name := range names {
		file := name + ".up.sql"
		if err := os.WriteFile(filepath.Join(dir, file), read(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	run("UPDATE ai_skills SET draft_revision=9 WHERE skill_key='seo-news'")
	run("UPDATE ai_model_settings SET version=7,model='test'")
	run("DELETE FROM migrations WHERE name LIKE '00003%'")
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
	count("SELECT COUNT(*) FROM ai_skills WHERE draft_revision=9", 1)
	count("SELECT COUNT(*) FROM ai_model_settings WHERE version=7 AND model='test'", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions", 4)
	count("SELECT COUNT(*) FROM permissions WHERE module='ai'", 4)
	for i := len(names) - 1; i >= 2; i-- {
		for _, sql := range splitStatements(string(read(names[i] + ".down.sql"))) {
			run(sql)
		}
	}
	count("SELECT COUNT(*) FROM permissions WHERE module='ai'", 0)
	count("SELECT COUNT(*) FROM permissions WHERE code='pages:write'", 1)
	for _, table := range []string{"ai_skills", "ai_skill_versions", "ai_daily_usage", "ai_model_settings"} {
		if db.Migrator().HasTable(table) {
			t.Errorf("%s still exists", table)
		}
	}
}
