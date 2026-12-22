package service

import (
	"log/slog"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/repository"
)

// openServiceTestDB 为服务层测试和基准测试初始化独立的迁移库。
func openServiceTestDB(t testing.TB) *gorm.DB {
	t.Helper()
	db := testdb.Open(t, testdb.Service)
	if logging.Logger == nil {
		logging.Logger = slog.Default()
		t.Cleanup(func() { logging.Logger = nil })
	}
	if err := database.RunMigrations(db, filepath.Join("..", "..", "database", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// dryRunServiceRepos 给只验证入口及进程内行为的测试装配完整仓储，禁止真实连接。
func dryRunServiceRepos(t *testing.T) *repository.Repository {
	t.Helper()
	// 复用生产仓储组装，只生成 SQL，不连接数据库。
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "unused:unused@tcp(localhost:9910)/unused",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		repository.SetDefaultDB(nil)
		pool.Close()
	})
	return repository.New(db)
}
