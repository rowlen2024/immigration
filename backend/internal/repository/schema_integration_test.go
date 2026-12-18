package repository

import (
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/gorm"
)

func openRepositoryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t, testdb.Repository)
	if err := database.RunMigrations(db, filepath.Join("..", "..", "database", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// 在专库执行真实的启动流程并重跑，验证登记完整文件名，兼容同编号迁移。
func TestStartupSchemaMySQL(t *testing.T) {
	dir := filepath.Join("..", "..", "database", "migrations")
	files, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("未发现 SQL 迁移文件: %v", err)
	}
	db := openRepositoryTestDB(t)
	if err := database.RunMigrations(db, dir); err != nil {
		t.Fatalf("重跑已登记的迁移失败: %v", err)
	}
	var applied []string
	if err := db.Table("migrations").Pluck("name", &applied).Error; err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, name := range applied {
		seen[name] = true
	}
	for _, file := range files {
		if !seen[filepath.Base(file)] {
			t.Errorf("缺少迁移记录 %q", filepath.Base(file))
		}
	}
	for table, column := range map[string]string{"media": "variants", "project_categories": "guide_questions"} {
		var dataType string
		err := db.Raw(`SELECT DATA_TYPE FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, table, column).Scan(&dataType).Error
		if err != nil || dataType != "json" {
			t.Errorf("%s.%s 应为 JSON，实际为 %q: %v", table, column, dataType, err)
		}
	}
}
