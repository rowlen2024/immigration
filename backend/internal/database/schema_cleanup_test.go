//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证旧模型重复索引与外键的清理、重试和级联删除
//
//  Date: 2026-12-29
//  Author: mixlinker

package database

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/testdb"

	"github.com/go-sql-driver/mysql"
)

// TestSchemaCleanupMySQL 在迁移专库对比新装、旧模型升级及重复启动后的真实结构。
func TestSchemaCleanupMySQL(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	// run 执行本用例的建表、数据准备和清理语句。
	run := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(sql, err)
		}
	}
	// reset 按依赖顺序移除业务表和参与只读结构核对的纠错表。
	reset := func() {
		run("DROP TABLE IF EXISTS ai_correction_evidence, ai_correction_findings, ai_correction_reports, ai_correction_tasks, ai_skills, ai_skill_versions, ai_model_settings")
		run("DROP TABLE IF EXISTS navigations, project_category_memberships, project_categories")
		run("DROP TABLE IF EXISTS project_news, compare_configs, project_advantages, requirements, cost_items, timeline_phases, milestones, faqs, cases, testimonials")
		run("DROP TABLE IF EXISTS pages, projects, project_regions, lawyers, leads, media, operation_logs, home_configs")
		run("DROP TABLE IF EXISTS user_permission_overrides, role_permissions, permissions, roles, users, migrations")
	}
	reset()
	t.Cleanup(reset)

	// cleanup 是本次增量升级的文件名前缀。
	const cleanup = "000059_deduplicate_indexes_and_foreign_keys"
	// alignment 是将旧库结构纳入 SQL 管理的增量迁移。
	const alignment = "000060_align_legacy_schema"
	dir := t.TempDir()
	source := filepath.Join("..", "..", "database", "migrations")
	files, err := filepath.Glob(filepath.Join(source, "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// 前 33 号迁移覆盖本次调整的业务表，包含两个同编号的 000023。
	for _, file := range files {
		name := filepath.Base(file)
		if name >= "000034_" && name != cleanup+".up.sql" && name != alignment+".up.sql" &&
			!strings.HasPrefix(name, "000034_") && !strings.HasPrefix(name, "000035_") && !strings.HasPrefix(name, "000061_") &&
			!strings.HasPrefix(name, "000037_") && !strings.HasPrefix(name, "000055_") && !strings.HasPrefix(name, "000062_") && !strings.HasPrefix(name, "000063_") && !strings.HasPrefix(name, "000064_") && !strings.HasPrefix(name, "000065_") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// startup 按应用启动顺序执行 SQL，再只读核对实际结构。
	startup := func() {
		t.Helper()
		if err := RunMigrations(db, dir); err != nil {
			t.Fatal(err)
		}
		if err := CheckSchema(db); err != nil {
			t.Fatal(err)
		}
	}
	// count 直接核对迁移登记和物理行，包含软删除记录。
	count := func(sql string, want int64) {
		t.Helper()
		var got int64
		if err := db.Raw(sql).Scan(&got).Error; err != nil || got != want {
			t.Fatalf("%s 得到 %d，期望 %d，错误 %v", sql, got, want, err)
		}
	}
	// schema 同时记录列定义、索引各列、外键目标和删除规则，不比较统计基数。
	schema := func() []string {
		t.Helper()
		var rows []string
		err := db.Raw(`SELECT CONCAT_WS('/', '列', TABLE_NAME, ORDINAL_POSITION, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE,
				COALESCE(COLUMN_DEFAULT, '<NULL>'), EXTRA, COLLATION_NAME) AS definition
			FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE()
			UNION ALL
			SELECT CONCAT_WS('/', '索引', TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX, COLUMN_NAME,
				NON_UNIQUE, INDEX_TYPE, COLLATION, SUB_PART, IS_VISIBLE) AS definition
			FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE()
			UNION ALL
			SELECT CONCAT_WS('/', '外键', k.TABLE_NAME, k.CONSTRAINT_NAME, k.COLUMN_NAME,
				k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, r.DELETE_RULE, r.UPDATE_RULE)
			FROM information_schema.KEY_COLUMN_USAGE k
			JOIN information_schema.REFERENTIAL_CONSTRAINTS r USING (CONSTRAINT_SCHEMA, TABLE_NAME, CONSTRAINT_NAME)
			WHERE k.CONSTRAINT_SCHEMA = DATABASE() ORDER BY definition`).Scan(&rows).Error
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}

	startup()
	run("INSERT INTO projects(id,slug,name) VALUES(901,'schema-test','升级项目')")
	run("INSERT INTO pages(id,slug,title,project_id) VALUES(902,'schema-page','保留文章',901),(903,'schema-link','关联文章',NULL)")
	run("INSERT INTO project_news(project_id,page_id) VALUES(901,902),(901,903)")
	run("INSERT INTO project_advantages(project_id,title) VALUES(901,'保留优势')")
	run("INSERT INTO milestones(project_id,title,deleted_at) VALUES(901,'历史里程碑',NOW())")
	run("UPDATE projects SET updated_at='2026-12-29 11:22:33.456' WHERE id=901")
	run("INSERT INTO timeline_phases(project_id,phase_number) VALUES(901,4294967300)")
	want := schema()
	const effort = "000064_model_reasoning_effort"
	rollbackEffort, err := os.ReadFile(filepath.Join(source, effort+".down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	run("UPDATE ai_model_settings SET model='custom',token_cipher=X'FF01',reasoning_effort='high' WHERE id=1")
	run("DELETE FROM migrations WHERE name='" + effort + ".up.sql'")
	startup()
	count("SELECT COUNT(*) FROM ai_model_settings WHERE reasoning_effort='high'", 1)
	run("UPDATE ai_model_settings SET reasoning_effort=''")
	for _, stmt := range splitStatements(string(rollbackEffort)) {
		run(stmt)
	}
	count("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='ai_model_settings' AND COLUMN_NAME='reasoning_effort'", 0)
	startup()
	run("ALTER TABLE ai_model_settings MODIFY reasoning_effort VARCHAR(17) NOT NULL DEFAULT ''")
	run("DELETE FROM migrations WHERE name='" + effort + ".up.sql'")
	if err := RunMigrations(db, dir); err == nil || !strings.Contains(err.Error(), "ck_000064_known_definition") {
		t.Fatal("推理强度列定义不符时未中止", err)
	}
	run("ALTER TABLE ai_model_settings MODIFY reasoning_effort VARCHAR(16) NOT NULL DEFAULT ''")
	startup()
	count("SELECT COUNT(*) FROM ai_model_settings WHERE reasoning_effort='' AND model='custom' AND token_cipher=X'FF01'", 1)
	if !slices.Equal(want, schema()) {
		t.Fatal("推理强度配置回退与再升级后结构发生变化")
	}

	// 对照空库结构、接入前的报告及旧 SEO 自定义稿。模拟首次升级、DDL 中断、重试、回退和再升级。
	const editorial = "000065_seo_skill_instructions"
	undoEditorial, err := os.ReadFile(filepath.Join(source, editorial+".down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range splitStatements(string(undoEditorial)) {
		run(stmt)
	}
	run("INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies,suite_version) VALUES('writing-common',11,JSON_OBJECT('markdown','团队的通用要求'),'自定义',JSON_OBJECT(),4)")
	run("ALTER TABLE ai_skill_versions ADD COLUMN legacy_instructions VARCHAR(100) NULL")
	if err := RunMigrations(db, dir); err == nil || !strings.Contains(err.Error(), "ck_000065_known_definition") {
		t.Fatal("旧版编辑规则列错误时未中止", err)
	}
	run("ALTER TABLE ai_skill_versions MODIFY legacy_instructions TEXT NULL")
	startup()
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-common' AND version=11 AND rules->>'$.markdown'='团队的通用要求' AND legacy_instructions LIKE '%事实和措辞%'", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='policy-correction' AND legacy_instructions IS NOT NULL", 0)
	if !slices.Equal(want, schema()) {
		t.Fatal("SEO 规则升级与空库结构不符")
	}
	for _, stmt := range splitStatements(string(undoEditorial)) {
		run(stmt)
	}
	const policy = "000062_policy_correction_skill"
	downPolicy, err := os.ReadFile(filepath.Join(source, policy+".down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// rollbackPolicy 执行迁移专库内可逆的结构回退。
	rollbackPolicy := func() {
		t.Helper()
		for _, stmt := range splitStatements(string(downPolicy)) {
			run(stmt)
		}
		count("SELECT COUNT(*) FROM permissions WHERE code='ai:skills' AND name='编辑与试跑 AI 技能'", 1)
		count("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='ai_correction_tasks' AND COLUMN_NAME='correction_skill_version'", 0)
	}
	const fullText = "000063_policy_full_text_draft"
	draftRollback, err := os.ReadFile(filepath.Join(source, fullText+".down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	rollbackDraft := func() {
		t.Helper()
		for _, stmt := range splitStatements(string(draftRollback)) {
			run(stmt)
		}
	}
	rollbackDraft()
	rollbackPolicy()
	run("DELETE FROM ai_skill_versions WHERE skill_key='policy-correction'")
	run("DELETE FROM ai_skills WHERE skill_key='policy-correction'")
	run("INSERT INTO ai_skills(skill_key,draft,tests) VALUES('writing-seo', JSON_OBJECT('steps','旧稿'), JSON_OBJECT('sample','原凭证'))")
	run("INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies) VALUES('writing-seo',1,JSON_OBJECT('steps','旧版'),'保留',JSON_OBJECT())")
	run("INSERT INTO ai_correction_tasks(id,user_id,page_id,request_id,request_hash,base_revision,title,status,stage,created_at,updated_at) VALUES(7,1,902,'request','hash','base','未绑定版本','completed','完成',NOW(),NOW())")
	run("INSERT INTO ai_correction_reports(task_id,body) VALUES(7,X'FF0100')")
	run("ALTER TABLE ai_correction_tasks ADD COLUMN correction_skill_version BIGINT UNSIGNED NULL")
	startup()
	count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='policy-correction' AND draft_revision=2 AND active_version=1 AND draft->>'$.markdown' LIKE '%划定核查对象%'", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-seo' AND legacy_instructions LIKE '%搜索意图%'", 1)
	run("INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies,suite_version) VALUES('writing-seo',2,JSON_OBJECT('markdown','新文档'),'新版本',JSON_OBJECT(),5)")
	run("DELETE FROM migrations WHERE name='" + editorial + ".up.sql'")
	startup()
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-seo' AND version=2 AND legacy_instructions IS NULL", 1)
	rollbackDraft()
	run("UPDATE ai_skills SET draft=JSON_OBJECT('markdown','手动导入稿'),draft_revision=1 WHERE skill_key='policy-correction'")
	startup()
	count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='policy-correction' AND draft_revision=1 AND draft->>'$.markdown'='手动导入稿'", 1)
	rollbackDraft()
	run("UPDATE ai_skills SET draft=JSON_OBJECT('markdown','自定义测试稿'),draft_revision=9 WHERE skill_key='policy-correction'")
	count("SELECT COUNT(*) FROM permissions WHERE code='ai:skills' AND name='编辑与测试 AI 技能'", 1)
	run("ALTER TABLE ai_correction_tasks MODIFY correction_skill_version BIGINT NULL")
	run("DELETE FROM migrations WHERE name='" + policy + ".up.sql'")
	if err := RunMigrations(db, dir); err == nil || !strings.Contains(err.Error(), "ck_000062_known_definition") {
		t.Fatal("错误的纠错技能版本列定义未被拒绝", err)
	}
	run("ALTER TABLE ai_correction_tasks MODIFY correction_skill_version BIGINT UNSIGNED NULL")
	for round := 0; round < 3; round++ {
		if round == 1 {
			rollbackPolicy()
		}
		startup()
		if !slices.Equal(want, schema()) {
			t.Fatal("纠错技能升级与空库结构不符", round)
		}
		count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='policy-correction' AND draft_revision=9 AND draft->>'$.markdown'='自定义测试稿'", 1)
		count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='policy-correction' AND version=1 AND rules->>'$.markdown' LIKE '%统计口径%' AND rules->>'$.markdown' LIKE '%政策纠错终审%'", 1)
		count("SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-seo' AND draft->>'$.steps'='旧稿' AND tests->>'$.sample'='原凭证'", 1)
		count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-seo' AND rules->>'$.steps'='旧版'", 1)
		count("SELECT COUNT(*) FROM ai_correction_tasks t JOIN ai_correction_reports r ON r.task_id=t.id WHERE t.id=7 AND t.correction_skill_version IS NULL AND r.body=X'FF0100'", 1)
	}
	for _, name := range []string{alignment, cleanup} {
		down, err := os.ReadFile(filepath.Join(source, name+".down.sql"))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range splitStatements(string(down)) {
			run(stmt)
		}
		count("SELECT COUNT(*) FROM migrations WHERE name = '"+name+".up.sql'", 0)
	}
	count("SELECT COUNT(*) FROM migrations WHERE name LIKE '000023%'", 2)
	if !slices.Equal(want, schema()) {
		t.Fatal("兼容回退不应改变旧程序需要的结构")
	}

	// 用明确的历史定义复现旧库。唯一的 page_id 支撑索引与要移除的外键同名。
	for _, field := range []string{
		"requirements.project_id", "cost_items.project_id", "timeline_phases.project_id", "milestones.project_id",
		"faqs.project_id", "cases.project_id", "pages.project_id", "leads.interested_project",
		"operation_logs.operator_id", "operation_logs.action", "operation_logs.created_at",
		"navigations.parent_id", "navigations.project_id", "navigations.page_id",
		"lawyers.deleted_at", "testimonials.project_id",
	} {
		table, col, _ := strings.Cut(field, ".")
		run("ALTER TABLE " + table + " ADD INDEX idx_" + table + "_" + col + " (" + col + ")")
	}
	run("ALTER TABLE project_advantages ADD CONSTRAINT fk_projects_advantages FOREIGN KEY (project_id) REFERENCES projects(id)")
	run("ALTER TABLE project_news ADD CONSTRAINT fk_project_news_project FOREIGN KEY (project_id) REFERENCES projects(id)")
	run("ALTER TABLE project_news ADD CONSTRAINT fk_project_news_page FOREIGN KEY (page_id) REFERENCES pages(id)")
	if got := len(schema()) - len(want); got != 19 {
		t.Fatalf("旧模型多出 %d 条结构定义，期望 19 条", got)
	}
	if err := CheckSchema(db); err == nil || !strings.Contains(err.Error(), "requirements.idx_requirements_project") ||
		!strings.Contains(err.Error(), "project_news.fk_pn_page") {
		t.Fatal("未识别重复索引或删除规则冲突", err)
	}

	// reject 核对同名对象定义不符或缺少原外键时，尚未移除任何旧结构。
	reject := func() {
		t.Helper()
		before := schema()
		err := RunMigrations(db, dir)
		if err == nil || !strings.Contains(err.Error(), "ck_000059_expected_definition") || !slices.Equal(before, schema()) {
			t.Fatalf("结构不符时未在改表前中止，错误 %v", err)
		}
		count("SELECT COUNT(*) FROM migrations WHERE name = '"+cleanup+".up.sql'", 0)
	}
	run("ALTER TABLE testimonials DROP INDEX idx_testimonials_project_id, ADD INDEX idx_testimonials_project_id (project_id,id)")
	reject()
	run("ALTER TABLE testimonials DROP INDEX idx_testimonials_project_id, ADD INDEX idx_testimonials_project_id (project_id)")
	run("ALTER TABLE project_news DROP FOREIGN KEY fk_pn_page")
	reject()
	run("ALTER TABLE project_news ADD CONSTRAINT fk_pn_page FOREIGN KEY (page_id) REFERENCES pages(id) ON DELETE CASCADE")
	run("ALTER TABLE project_advantages DROP FOREIGN KEY fk_projects_advantages")
	run("ALTER TABLE project_advantages ADD CONSTRAINT fk_projects_advantages FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE RESTRICT")
	reject()
	run("ALTER TABLE project_advantages DROP FOREIGN KEY fk_projects_advantages")
	run("ALTER TABLE project_advantages ADD CONSTRAINT fk_projects_advantages FOREIGN KEY (project_id) REFERENCES projects(id)")

	// 完整升级、登记中断后部分副本仍存在，以及已登记后的重复启动。
	for _, stage := range []string{"旧库升级", "中断重试", "重复启动"} {
		if stage == "中断重试" {
			run("DELETE FROM migrations WHERE name = '" + cleanup + ".up.sql'")
			run("ALTER TABLE operation_logs ADD INDEX idx_operation_logs_action (action)")
			run("ALTER TABLE project_news ADD CONSTRAINT fk_project_news_page FOREIGN KEY (page_id) REFERENCES pages(id)")
		}
		startup()
		if !slices.Equal(want, schema()) {
			t.Fatalf("%s 后列、索引或外键与新装库不一致", stage)
		}
		count("SELECT COUNT(*) FROM migrations WHERE name = '"+cleanup+".up.sql'", 1)
		count("SELECT COUNT(*) FROM migrations WHERE name = '"+alignment+".up.sql'", 1)
		count("SELECT COUNT(*) FROM project_news WHERE project_id=901", 2)
		count("SELECT COUNT(*) FROM project_advantages WHERE project_id=901 AND title='保留优势'", 1)
		count("SELECT COUNT(*) FROM milestones WHERE project_id=901 AND deleted_at IS NOT NULL", 1)
	}

	// 模拟登记还在、结构却不完整的旧库。只读检查和正常重启均不得绕过登记修表。
	run("ALTER TABLE milestones DROP FOREIGN KEY fk_projects_milestones, DROP INDEX idx_milestones_deleted_at")
	run("ALTER TABLE cases ALTER COLUMN slug SET DEFAULT ''")
	run("ALTER TABLE users RENAME INDEX idx_users_username TO uk_username")
	incomplete := schema()
	if err := RunMigrations(db, dir); err != nil {
		t.Fatal(err)
	}
	err = CheckSchema(db)
	for _, object := range []string{"milestones.fk_projects_milestones", "milestones.idx_milestones_deleted_at", "cases.slug", "users.idx_users_username"} {
		if err == nil || !strings.Contains(err.Error(), object) {
			t.Fatalf("只读检查未报告 %s，错误 %v", object, err)
		}
	}
	if !slices.Equal(incomplete, schema()) {
		t.Fatal("已登记的结构发生偏差时不得自动修表")
	}

	// 模拟部分改表后登记中断。同名异义的索引须在改表前阻断，孤立记录须由外键拒绝。
	run("DELETE FROM migrations WHERE name = '" + alignment + ".up.sql'")
	run("ALTER TABLE milestones ADD INDEX idx_milestones_deleted_at (sort_order)")
	before := schema()
	if err := RunMigrations(db, dir); err == nil || !strings.Contains(err.Error(), "ck_000060_known_definition") || !slices.Equal(before, schema()) {
		t.Fatal("同名错列索引应在改表前阻断升级", err)
	}
	run("ALTER TABLE milestones DROP INDEX idx_milestones_deleted_at")
	run("INSERT INTO milestones(project_id,title) VALUES(999,'孤立记录')")
	var fkError *mysql.MySQLError
	err = RunMigrations(db, dir)
	if !errors.As(err, &fkError) || fkError.Number != 1452 {
		t.Fatal("不能给存在孤立记录的表补建外键", err)
	}
	count("SELECT COUNT(*) FROM migrations WHERE name = '"+alignment+".up.sql'", 0)
	count("SELECT COUNT(*) FROM milestones WHERE project_id=999 AND title='孤立记录'", 1)
	run("DELETE FROM milestones WHERE project_id=999")
	startup()
	if !slices.Equal(want, schema()) {
		t.Fatal("重试后未恢复与空库相同的结构")
	}
	count("SELECT COUNT(*) FROM projects WHERE id=901 AND updated_at='2026-12-29 11:22:33.456'", 1)
	count("SELECT COUNT(*) FROM timeline_phases WHERE project_id=901 AND phase_number=4294967300", 1)
	run("DELETE FROM timeline_phases WHERE project_id=901")

	// 直接删除父行，避开服务层对子表的主动清理，验证数据库级联和限制。
	run("DELETE FROM pages WHERE id=903")
	count("SELECT COUNT(*) FROM project_news WHERE page_id=903", 0)
	err = db.Exec("DELETE FROM projects WHERE id=901").Error
	if !errors.As(err, &fkError) || fkError.Number != 1451 || !strings.Contains(fkError.Message, "fk_projects_milestones") {
		t.Fatal("仍有里程碑时应由项目外键限制删除", err)
	}
	count("SELECT COUNT(*) FROM project_news WHERE page_id=902", 1)
	run("DELETE FROM milestones WHERE project_id=901")
	run("DELETE FROM projects WHERE id=901")
	count("SELECT COUNT(*) FROM project_news WHERE project_id=901", 0)
	count("SELECT COUNT(*) FROM project_advantages WHERE project_id=901", 0)
	count("SELECT COUNT(*) FROM pages WHERE id=902 AND project_id=901", 1)
}
