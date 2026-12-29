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
	if err := database.CheckSchema(db); err != nil {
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
	if err := database.CheckSchema(db); err != nil {
		t.Fatal(err)
	}
	// 检查全部迁移创建的结构。即使新增表尚未列入启动检查，也要发现异名同定义的索引，
	// 以及对相同列和目标重复建的外键（包括删除规则不一致的情况）。
	var duplicates []string
	err = db.Raw(`WITH definitions AS (
		SELECT TABLE_NAME, INDEX_NAME AS object_name, '索引' AS kind,
			CONCAT_WS('/', INDEX_TYPE, NON_UNIQUE, IS_VISIBLE,
				GROUP_CONCAT(JSON_ARRAY(COLUMN_NAME, EXPRESSION, SUB_PART, COLLATION) ORDER BY SEQ_IN_INDEX)) AS signature
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE()
		GROUP BY TABLE_NAME, INDEX_NAME, INDEX_TYPE, NON_UNIQUE, IS_VISIBLE
		UNION ALL
		SELECT TABLE_NAME, CONSTRAINT_NAME, '外键',
			GROUP_CONCAT(JSON_ARRAY(COLUMN_NAME, REFERENCED_TABLE_SCHEMA, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME)
				ORDER BY ORDINAL_POSITION)
		FROM information_schema.KEY_COLUMN_USAGE
		WHERE CONSTRAINT_SCHEMA = DATABASE() AND REFERENCED_TABLE_NAME IS NOT NULL
		GROUP BY TABLE_NAME, CONSTRAINT_NAME
	)
	SELECT CONCAT(TABLE_NAME, ' ', kind, ' ', GROUP_CONCAT(object_name ORDER BY object_name))
	FROM definitions GROUP BY TABLE_NAME, kind, signature HAVING COUNT(*) > 1`).Scan(&duplicates).Error
	if err != nil || len(duplicates) > 0 {
		t.Fatalf("核对重复结构失败，重复项 %v，错误 %v", duplicates, err)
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
