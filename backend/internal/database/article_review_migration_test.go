package database

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

func TestArticleReviewMigration(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	apply := func(action string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", "000052_article_review_events."+action+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		for _, query := range splitStatements(string(data)) {
			if err := db.Exec(query).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	apply("down")
	t.Cleanup(func() { apply("down") })
	apply("up")
	if err := db.Exec("INSERT INTO article_review_events(page_id,actor_id,digest,action,result,created_at) VALUES(1,2,'abc','candidate','revise',1)").Error; err != nil {
		t.Fatal(err)
	}
	apply("up")
	var count int64
	if err := db.Table("article_review_events").Count(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
	apply("down")
	if db.Migrator().HasTable("article_review_events") {
		t.Fatal("回退失败")
	}
	apply("up")
}
