package testdb

import (
	"strings"
	"testing"
)

func TestTestConfig(t *testing.T) {
	for _, key := range []string{Migration, Repository, Service, "MYGO_REQUIRE_MYSQL"} {
		t.Setenv(key, "")
	}
	if cfg, err := testConfig(Repository); cfg != nil || err != nil {
		t.Fatalf("未指定 DSN 时应跳过: %v", err)
	}
	t.Setenv(Repository, "user:secret@tcp(localhost:3306)/app")
	if _, err := testConfig(Repository); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("必须拒绝普通库且不能打印密码")
	}
	t.Setenv(Repository, "invalid")
	if _, err := testConfig(Repository); err == nil {
		t.Fatal("必须拒绝无效 DSN")
	}
	t.Setenv(Repository, "/repo_migration_test")
	t.Setenv(Migration, "/Repo_migration_test")
	if _, err := testConfig(Repository); err == nil {
		t.Fatal("必须拒绝跨包共用一个库")
	}
	t.Setenv(Migration, "/ddl_migration_test")
	t.Setenv("MYGO_REQUIRE_MYSQL", "1")
	if _, err := testConfig(Repository); err == nil || !strings.Contains(err.Error(), Service) {
		t.Fatal("强制集成任务必须在缺少任一 DSN 时失败")
	}
	t.Setenv(Service, "/svc_migration_test")
	cfg, err := testConfig(Repository)
	if err != nil || cfg == nil || cfg.DBName != "repo_migration_test" {
		t.Fatalf("应读取仓储专用库: %v", err)
	}
}
