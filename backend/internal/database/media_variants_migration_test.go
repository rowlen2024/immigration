package database

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

func TestMediaVariantsMigration(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	run := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	reset := func() { run("DROP TABLE IF EXISTS migrations, media") }
	reset()
	t.Cleanup(reset)
	run("CREATE TABLE media (id BIGINT PRIMARY KEY, size_bytes BIGINT NOT NULL)")
	run("INSERT INTO media (id, size_bytes) VALUES (1, 123)")

	const name = "000033_add_media_variants"
	dir := t.TempDir()
	read := func(suffix string) []byte {
		t.Helper()
		content, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name+suffix))
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	if err := os.WriteFile(filepath.Join(dir, name+".up.sql"), read(".up.sql"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	var empty int
	if err := db.Raw("SELECT COUNT(*) FROM media WHERE id=1 AND size_bytes=123 AND variants IS NULL").Scan(&empty).Error; err != nil || empty != 1 {
		t.Fatalf("旧媒体应保留，新增列默认为 NULL: count=%d err=%v", empty, err)
	}
	// 模拟旧版 AutoMigrate 已添加列并写入变体，但当前迁移尚未登记。
	run("UPDATE media SET variants = JSON_OBJECT('thumb', '/uploads/thumb.webp') WHERE id=1")
	run("DELETE FROM migrations WHERE name = ?", name+".up.sql")
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	for _, statement := range splitStatements(string(read(".down.sql"))) {
		run(statement)
	}
	var thumb string
	if err := db.Raw("SELECT JSON_UNQUOTE(JSON_EXTRACT(variants, '$.thumb')) FROM media WHERE id=1").Scan(&thumb).Error; err != nil || thumb != "/uploads/thumb.webp" {
		t.Fatalf("兼容已有列与回滚时不得丢失变体: thumb=%q err=%v", thumb, err)
	}
}
