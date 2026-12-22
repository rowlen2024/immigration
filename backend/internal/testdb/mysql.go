// Package testdb 为 MySQL 集成测试提供独立连接，不加载应用配置。
package testdb

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	Migration  = "MIGRATION_TEST_DSN"
	Repository = "PROJECT_CATEGORY_TEST_DSN"
	Service    = "TESTIMONIAL_TEST_DSN"
)

// 在连接前检查所有已配置的库名，避免不同包并行测试时相互删表。
func testConfig(key string) (*mysql.Config, error) {
	known := make(map[string]string)
	var selected *mysql.Config
	for _, name := range []string{Migration, Repository, Service} {
		dsn := os.Getenv(name)
		if dsn == "" {
			if os.Getenv("MYGO_REQUIRE_MYSQL") == "1" {
				return nil, fmt.Errorf("集成测试必须设置 %s", name)
			}
			continue
		}
		cfg, err := mysql.ParseDSN(dsn)
		if err != nil {
			return nil, fmt.Errorf("%s 的 DSN 格式错误", name)
		}
		if !strings.HasSuffix(cfg.DBName, "_migration_test") {
			return nil, fmt.Errorf("%s 只能连接名称以 _migration_test 结尾的专用库", name)
		}
		dbName := strings.ToLower(cfg.DBName)
		if previous := known[dbName]; previous != "" {
			return nil, fmt.Errorf("%s 和 %s 必须使用不同库名", previous, name)
		}
		known[dbName] = name
		if name == key {
			selected = cfg
		}
	}
	return selected, nil
}

// Open 在第一条写入前再次核实服务器实际选择的库，测试结束时关闭连接。
func Open(t testing.TB, key string) *gorm.DB {
	t.Helper()
	cfg, err := testConfig(key)
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil {
		t.Skipf("未设置 %s，跳过 MySQL 集成测试", key)
	}
	cfg.ParseTime = true
	db, err := gorm.Open(gormmysql.New(gormmysql.Config{DSNConfig: cfg}), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接 %s 失败: %v", key, err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	var actual string
	if err := db.Raw("SELECT DATABASE()").Scan(&actual).Error; err != nil || actual != cfg.DBName {
		t.Fatalf("%s 实际连接的数据库与配置不符: %q, %v", key, actual, err)
	}
	return db
}
