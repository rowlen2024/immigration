package database

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/testdb"
)

// TestRemoveModelSettingsVersionMySQL 对比新装和带旧密文的升级，原密钥只在测试目录内生成。
func TestRemoveModelSettingsVersionMySQL(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	source, err := filepath.Abs(filepath.Join("..", "..", "database", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Chdir(home)
	dir := t.TempDir()
	const name = "000061_remove_model_settings_version.up.sql"
	run := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	reset := func() {
		run("DROP TABLE IF EXISTS ai_correction_evidence, ai_correction_findings, ai_correction_reports, ai_correction_tasks, pages")
		run("DROP TABLE IF EXISTS ai_skill_versions, ai_skills, ai_model_settings, migrations")
	}
	reset()
	t.Cleanup(reset)
	copySQL := func(file string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(source, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"000009_create_pages", "000035_create_ai_model_settings", "000037_create_ai_skills",
		"000040_add_ai_use_proxy", "000055_article_corrections", "000056_correction_page_scope"} {
		copySQL(file + ".up.sql")
	}
	migrate := func() {
		t.Helper()
		if err := RunMigrations(db, dir); err != nil {
			t.Fatal(err)
		}
	}
	// SHOW CREATE TABLE 覆盖列顺序、默认值、索引和外键，忽略已分配的自增编号。
	auto := regexp.MustCompile(" AUTO_INCREMENT=[0-9]+")
	schema := func() []string {
		t.Helper()
		var result []string
		for _, table := range []string{"ai_model_settings", "ai_skills", "ai_skill_versions", "ai_correction_tasks", "ai_correction_reports"} {
			var tableName, sql string
			if err := db.Raw("SHOW CREATE TABLE "+table).Row().Scan(&tableName, &sql); err != nil {
				t.Fatal(err)
			}
			result = append(result, auto.ReplaceAllString(sql, ""))
		}
		return result
	}
	count := func(sql string, want int) {
		t.Helper()
		var n int
		if err := db.Raw(sql).Scan(&n).Error; err != nil || n != want {
			t.Fatalf("%s 得到 %d，期望 %d，错误 %v", sql, n, want, err)
		}
	}
	copySQL(name)
	migrate()
	fresh := schema()
	count(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND
		(TABLE_NAME,COLUMN_NAME) IN (('ai_model_settings','version'),('ai_skill_versions','model_settings_version'),('ai_correction_tasks','settings_version'))`, 0)

	vault := aigateway.Vault{Directory: "ai-secrets"}
	seal := func(text, target string) []byte {
		data, err := vault.Seal(text, target, true)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	report := seal("原报告", "correction/report/2/1/7/base/3")
	checkpoint := seal("断点", "correction/checkpoint/2/1/8/base/9")
	// 旧库备份的等价夹具，保留旧 SQL 生成的结构和原始密文，演练整库回退后再升级。
	restore := func() {
		reset()
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		migrate()
		copySQL(name)
		run("UPDATE ai_model_settings SET version=9,enabled=1,model='fixture',use_proxy=1,token_cipher=X'010203',timeout_seconds=101,per_day=60,updated_by=7")
		run(`UPDATE ai_skills SET draft=JSON_OBJECT('steps','保留'),tests=JSON_OBJECT('sample',JSON_OBJECT('model_settings_version',8))`)
		run(`UPDATE ai_skill_versions SET model_settings_version=5,tests=JSON_OBJECT(
			'abc-1',JSON_OBJECT('model_settings_version',5,'test_id','one','passed',true),
			'abc-2',JSON_OBJECT('model_settings_version',5,'test_id','two'))`)
		run("INSERT INTO pages(id,slug,title) VALUES(1,'one','文章')")
		run(`INSERT INTO ai_correction_tasks(id,user_id,page_id,request_id,request_hash,base_revision,settings_version,title,status,stage,checkpoint,created_at,updated_at) VALUES
			(7,2,1,'a','hash','base',3,'文章','completed','完成',NULL,NOW(),NOW()),
			(8,2,1,'b','hash','base',9,'文章','running','继续',?,NOW(),NOW()),
			(9,2,1,'c','hash','base',1,'文章','queued','排队',NULL,NOW(),NOW())`, checkpoint)
		run("INSERT INTO ai_correction_reports(task_id,body) VALUES (7,?)", report)
	}
	read := func(sql string) []byte {
		t.Helper()
		var b []byte
		if err := db.Raw(sql).Row().Scan(&b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	const bodySQL = "SELECT body FROM ai_correction_reports WHERE task_id=7"
	const checkpointSQL = "SELECT checkpoint FROM ai_correction_tasks WHERE id=8"
	restore()
	legacy := schema()
	run("UPDATE ai_correction_tasks SET checkpoint=X'01' WHERE id=8")
	err = RunMigrations(db, dir)
	if !errors.Is(err, aigateway.ErrVault) || !bytes.Equal(read(bodySQL), report) || !slices.Equal(schema(), legacy) {
		t.Fatal("坏断点应阻断删列并回滚前一份报告", err)
	}
	run("UPDATE ai_correction_tasks SET checkpoint=? WHERE id=8", checkpoint)
	t.Chdir(t.TempDir())
	if err := RunMigrations(db, dir); !errors.Is(err, aigateway.ErrVault) {
		t.Fatal("不能跳过缺失的密钥", err)
	}
	if _, err := os.Stat("ai-secrets/master.key"); !os.IsNotExist(err) {
		t.Fatal("迁移不得创建密钥")
	}
	t.Chdir(home)
	run("ALTER TABLE ai_model_settings MODIFY version BIGINT UNSIGNED NOT NULL DEFAULT 1")
	if err := RunMigrations(db, dir); err == nil || !strings.Contains(err.Error(), "ck_000061_known_definition") || !bytes.Equal(read(bodySQL), report) {
		t.Fatal("未知列定义应阻断升级", err)
	}
	run("ALTER TABLE ai_model_settings MODIFY version BIGINT UNSIGNED NOT NULL DEFAULT 0")
	for _, stage := range []string{"旧库升级", "重复启动", "中断重试", "恢复备份再升级"} {
		switch stage {
		case "中断重试":
			run("DELETE FROM migrations WHERE name=?", name)
			run("ALTER TABLE ai_model_settings ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id")
		case "恢复备份再升级":
			restore()
		}
		migrate()
		if !slices.Equal(schema(), fresh) {
			t.Fatalf("%s 后结构与新装不一致", stage)
		}
		count("SELECT COUNT(*) FROM ai_model_settings WHERE model='fixture' AND enabled=1 AND use_proxy=1 AND token_cipher=X'010203' AND timeout_seconds=101 AND per_day=60 AND updated_by=7", 1)
		count(`SELECT COUNT(*) FROM ai_skills WHERE tests IS NULL AND draft->>'$.steps'='保留'`, 4)
		count(`SELECT COUNT(*) FROM ai_skill_versions WHERE version=1 AND NOT JSON_CONTAINS_PATH(tests,'one','$.*.model_settings_version')
			AND tests->>'$."abc-1".test_id'='one' AND tests->>'$."abc-2".test_id'='two'`, 4)
		count("SELECT COUNT(*) FROM ai_correction_tasks WHERE (id=8 AND status='running') OR (id=9 AND status='expired')", 2)
		if text, err := vault.Open(read(bodySQL), "correction/report/2/1/7/base"); err != nil || text != "原报告" {
			t.Fatal(stage, "旧报告无法读取", err)
		}
		if text, err := vault.Open(read(checkpointSQL), "correction/checkpoint/2/1/8/base"); err != nil || text != "断点" {
			t.Fatal(stage, "旧断点无法读取", err)
		}
	}
	run("DELETE FROM pages WHERE id=1")
	count("SELECT COUNT(*) FROM ai_correction_tasks", 0)
	count("SELECT COUNT(*) FROM ai_correction_reports", 0)
}
