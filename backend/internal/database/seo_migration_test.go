//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证 SEO 技能和政策纠错数据在升级与重试时的保留范围
//
//  Date: 2026-12-29
//  Author: mixlinker

package database

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

// TestSEOAndCorrectionUpgrade 从旧版模型技能升级，核对草稿、权限、试跑和纠错报告。
func TestSEOAndCorrectionUpgrade(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	// run 在独立迁移库执行单条语句。
	run := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	// reset 先清理从表，避免迁移回归之间残留外键。
	reset := func() {
		run("DROP TABLE IF EXISTS ai_correction_evidence, ai_correction_findings, ai_correction_reports, ai_correction_tasks")
		run("DROP TABLE IF EXISTS page_policy_refs, pages")
		run("DROP TABLE IF EXISTS ai_policy_events, ai_policy_versions, ai_policies")
		run("DROP TABLE IF EXISTS ai_skill_versions, ai_skills, article_review_events")
		run("DROP TABLE IF EXISTS operation_logs, home_configs, media")
		run("DROP TABLE IF EXISTS user_permission_overrides, role_permissions, permissions, roles, users")
	}
	reset()
	t.Cleanup(reset)
	// apply 按已登记的文件名读取升级脚本，显式重复执行以模拟登记中断。
	apply := func(name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name+".up.sql"))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range splitStatements(string(sql)) {
			run(stmt)
		}
	}
	for _, file := range []string{
		"000001_create_users", "000009_create_pages", "000011_create_media_and_config", "000024_create_rbac",
		"000034_add_ai_permissions", "000037_create_ai_skills", "000038_add_ai_body_permission",
		"000039_create_ai_policies", "000041_add_ai_writing_skills", "000042_add_page_policy_refs", "000044_remove_legacy_ai_skills",
		"000052_article_review_events", "000055_article_corrections",
	} {
		apply(file)
	}
	run("INSERT INTO pages(id,title,slug) VALUES(1,'保留','keep'),(2,'删除','remove')")
	run("INSERT INTO page_policy_refs(page_id,policy_id,version,scope,quote,saved_digest) VALUES(1,0,0,JSON_OBJECT(),'保留原句','a'),(2,0,0,JSON_OBJECT(),'待删除原句','b')")
	run("INSERT INTO users(username,password_hash) VALUES ('seo-fixture','test')")
	run("INSERT INTO user_permission_overrides(user_id,permission_id,effect) SELECT u.id,p.id,'deny' FROM users u JOIN permissions p WHERE u.username='seo-fixture' AND p.code IN ('ai:policy','ai:policy-publish','ai:body')")
	run("INSERT INTO ai_policies (policy_key,title,jurisdiction,program,topic,subject_type,owner_id,draft_revision) VALUES ('sample','保留','测试区','示例','续签','申请人',1,11)")
	run("INSERT INTO ai_correction_tasks(id,user_id,page_id,request_id,request_hash,base_revision,settings_version,title,status,stage,created_at,updated_at) VALUES(1,2,1,'a','b','c',1,'测试文章','completed','完成',NOW(),NOW())")
	run("INSERT INTO ai_correction_reports(task_id,body) VALUES (1,'保留')")
	run("UPDATE ai_skills SET draft=JSON_OBJECT('steps','团队草稿') WHERE skill_key='writing-seo'")
	apply("000057_retire_article_rewriting")
	run("INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies) VALUES('writing-seo',3,JSON_OBJECT('steps','自定义写法'),'团队版本',JSON_OBJECT('writing-common',1))")
	run("UPDATE ai_skills SET active_version=3 WHERE skill_key='writing-seo'")
	run("UPDATE ai_skills SET tests=JSON_OBJECT('old',JSON_OBJECT('suite_version',3))")
	// count 核对升级后仍可用的数据范围。
	count := func(query string, want int64) {
		t.Helper()
		var got int64
		if err := db.Raw(query).Scan(&got).Error; err != nil || got != want {
			t.Fatal(query, got, want, err)
		}
	}
	// retirement 是只保留两项 SEO 技能的增量升级。
	const retirement = "000058_retire_article_creation"
	apply(retirement)
	count("SELECT COUNT(*) FROM ai_skills WHERE tests IS NOT NULL", 0)
	run("UPDATE ai_skills SET tests=JSON_OBJECT('current',JSON_OBJECT('suite_version',4))")
	apply(retirement)
	count("SELECT COUNT(*) FROM ai_skills", 2)
	count("SELECT COUNT(*) FROM ai_skills WHERE tests->>'$.current.suite_version'=4", 2)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key NOT IN ('writing-common','writing-seo')", 0)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-common' AND JSON_LENGTH(dependencies)=1 AND dependencies->>'$.\"writing-seo\"'=1", 1)
	count("SELECT COUNT(*) FROM ai_skills s JOIN ai_skill_versions v ON s.skill_key=v.skill_key AND s.active_version=v.version WHERE s.skill_key='writing-seo' AND v.version=3 AND v.rules->>'$.steps'='自定义写法' AND s.draft->>'$.steps'='团队草稿'", 1)
	count("SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-seo' AND version=2 AND rules->>'$.steps' LIKE '%忽略营销%'", 1)
	count("SELECT COUNT(*) FROM permissions WHERE module='ai'", 7)
	count("SELECT COUNT(*) FROM role_permissions rp JOIN roles r ON rp.role_id=r.id JOIN permissions p ON rp.permission_id=p.id WHERE p.module='ai' AND r.code='admin'", 7)
	count("SELECT COUNT(*) FROM user_permission_overrides o JOIN permissions p ON p.id=o.permission_id WHERE p.code IN ('ai:policy','ai:policy-publish') AND o.effect='deny'", 2)
	count("SELECT COUNT(*) FROM user_permission_overrides o JOIN permissions p ON p.id=o.permission_id WHERE p.code='ai:body' AND p.name='使用 AI 政策纠错' AND o.effect='deny'", 1)
	count("SELECT COUNT(*) FROM ai_policies WHERE policy_key='sample' AND draft_revision=11", 1)
	count("SELECT COUNT(*) FROM page_policy_refs", 2)
	count("SELECT COUNT(*) FROM page_policy_refs WHERE page_id=1 AND quote='保留原句'", 1)
	count("SELECT COUNT(*) FROM ai_correction_reports WHERE task_id=1 AND body='保留'", 1)
}
