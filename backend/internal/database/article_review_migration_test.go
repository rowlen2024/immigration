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
}
