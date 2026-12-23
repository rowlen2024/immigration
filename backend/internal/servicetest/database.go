//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  服务子包测试共用的隔离库与离线仓储装配
//
//  Date: 2026-12-23
//  Author: mixlinker

package servicetest

import (
	"log/slog"
	"path/filepath"
	"runtime"
	"testing"

	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/repository"
)

// Open 为服务层测试和基准测试初始化独立的迁移库。
func Open(t testing.TB) *gorm.DB {
	t.Helper()
	db := testdb.Open(t, testdb.Service)
	// 不同业务包会并行执行，服务测试仍共用专用库。用独立连接持有库级命名锁，
	// 直到本用例的事务回滚及清理完成，避免并发迁移和跨用例数据污染。
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pool.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// 先归还专用连接，随后由 testdb.Open 注册的清理关闭整个池，断开物理连接时释放锁。
	t.Cleanup(func() { conn.Close() })
	var acquired int
	if err = conn.QueryRowContext(t.Context(), "SELECT GET_LOCK(DATABASE(), -1)").Scan(&acquired); err != nil {
		t.Fatal(err)
	}
	if acquired != 1 {
		t.Fatal("获取服务测试库独占锁失败")
	}

	if logging.Logger == nil {
		logging.Logger = slog.Default()
		t.Cleanup(func() { logging.Logger = nil })
	}
	_, file, _, _ := runtime.Caller(0)
	if err := database.RunMigrations(db, filepath.Join(filepath.Dir(file), "..", "..", "database", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// DryRun 给只验证入口及进程内行为的测试装配完整仓储，禁止真实连接。
func DryRun(t *testing.T) *repository.Repository {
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
