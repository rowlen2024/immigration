package database

import (
	"os"
	"path/filepath"
	"testing"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/testdb"
)

func TestArticleReviewMigration(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	apply := func(name, action string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name+"."+action+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Connection(func(conn *gorm.DB) error {
			for _, query := range splitStatements(string(data)) {
				if err := conn.Exec(query).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	const events = "000052_article_review_events"
	const detail = "000054_article_review_detail"
	apply(events, "down")
	t.Cleanup(func() { apply(events, "down") })
	apply(events, "up")
	if err := db.Exec("INSERT INTO article_review_events(page_id,actor_id,digest,action,result,created_at) VALUES(1,2,'abc','candidate','revise',1)").Error; err != nil {
		t.Fatal(err)
	}
	apply(events, "up")
	apply(detail, "up")
	var count int64
	if err := db.Table("article_review_events").Where("detail IS NULL").Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err := db.Exec(`UPDATE article_review_events SET detail='{"checks":[]}' WHERE page_id=1`).Error; err != nil {
		t.Fatal(err)
	}
	apply(detail, "up")
	if err := db.Table("article_review_events").Where("detail IS NOT NULL").Count(&count).Error; err != nil || count != 1 {
		t.Fatal("重复迁移丢失明细", count, err)
	}
	apply(detail, "down")
	apply(detail, "down")
	if db.Migrator().HasColumn("article_review_events", "detail") {
		t.Fatal("明细回退失败")
	}
	if err := db.Table("article_review_events").Count(&count).Error; err != nil || count != 1 {
		t.Fatal("明细回退丢失历史", count, err)
	}
	apply(events, "down")
	if db.Migrator().HasTable("article_review_events") {
		t.Fatal("回退失败")
	}
	apply(events, "up")
	apply(detail, "up")

	// 在同一个空迁移库模拟旧项目升级，包含编辑草稿、旧事件和已经完成的政策纠错。
	for _, name := range []string{"000011_create_media_and_config", "000037_create_ai_skills", "000055_article_corrections"} {
		apply(name, "down")
		t.Cleanup(func() { apply(name, "down") })
		apply(name, "up")
	}
	apply("000041_add_ai_writing_skills", "up")
	for _, query := range []string{
		"INSERT INTO article_review_events(page_id,actor_id,digest,action,result,created_at,detail) VALUES(1,2,'abc','candidate','revise',1,JSON_OBJECT())",
		"INSERT INTO operation_logs(action,target) VALUES ('confirm_seo','pages'),('update','pages')",
		"UPDATE ai_skills SET draft=JSON_OBJECT('steps','团队草稿') WHERE skill_key IN ('writing-seo','writing-optimize')",
		"UPDATE ai_skills SET tests=JSON_OBJECT('writing-common-optimize-seo-news',JSON_OBJECT()) WHERE skill_key='writing-common'",
		"INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies) VALUES('writing-optimize',2,JSON_OBJECT(),'自定义版本',JSON_OBJECT())",
		"INSERT INTO ai_correction_tasks(id,user_id,page_id,request_id,request_hash,base_revision,settings_version,title,status,stage,created_at,updated_at) VALUES(1,2,1,'a','b','c',1,'测试文章','completed','完成',NOW(),NOW())",
		"INSERT INTO ai_correction_reports(task_id,body) VALUES (1,'保留')",
	} {
		if err := db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	// 退役迁移在登记丢失后可重跑，不能再次发布技能，也不能删除其他类型的记录。
	for range 2 {
		apply("000057_retire_article_rewriting", "up")
		if db.Migrator().HasTable("article_review_events") {
			t.Fatal("改写历史仍然存在")
		}
		for query, want := range map[string]int64{
			"SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-optimize'":                                                                 0,
			"SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-optimize'":                                                         0,
			"SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-common' AND JSON_LENGTH(dependencies)=4":                           1,
			"SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-common' AND tests IS NULL":                                                 1,
			"SELECT COUNT(*) FROM ai_skills WHERE skill_key='writing-seo' AND active_version=2 AND base_version=1 AND draft->>'$.steps'='团队草稿'": 1,
			"SELECT COUNT(*) FROM ai_skill_versions WHERE skill_key='writing-seo' AND version=2 AND rules->>'$.steps' LIKE '%忽略营销%'":            1,
			"SELECT COUNT(*) FROM operation_logs WHERE action='confirm_seo'":                                                                    0,
			"SELECT COUNT(*) FROM operation_logs WHERE action='update'":                                                                         1,
			"SELECT COUNT(*) FROM ai_correction_reports WHERE task_id=1 AND body='保留'":                                                          1,
		} {
			if err := db.Raw(query).Scan(&count).Error; err != nil || count != want {
				t.Fatal(query, count, err)
			}
		}
	}
	// 已发布的团队规则有自己的版本号，升级不能覆盖规则或切回内置版本。
	if err := db.Exec("INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies) VALUES('writing-seo',3,JSON_OBJECT('steps','自定义写法'),'团队版本',JSON_OBJECT('writing-common',1))").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE ai_skills SET active_version=3 WHERE skill_key='writing-seo'").Error; err != nil {
		t.Fatal(err)
	}
	apply("000057_retire_article_rewriting", "up")
	if err := db.Raw("SELECT COUNT(*) FROM ai_skills s JOIN ai_skill_versions v ON s.skill_key=v.skill_key AND s.active_version=v.version WHERE s.skill_key='writing-seo' AND v.version=3 AND v.rules->>'$.steps'='自定义写法'").Scan(&count).Error; err != nil || count != 1 {
		t.Fatal("团队已发布的 SEO 技能发生变化", count, err)
	}
}
