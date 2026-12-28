package database

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

func TestPolicyDiscoveryMigration(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	run := func(stmt string) {
		t.Helper()
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	apply := func(action string) {
		t.Helper()
		file, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", "000053_policy_discovery."+action+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range splitStatements(string(file)) {
			run(stmt)
		}
	}
	check := func(condition string) {
		t.Helper()
		var count int
		if err := db.Raw("SELECT COUNT(*) FROM ai_policy_intakes WHERE source_id=7 AND status='retrying' AND " + condition).Scan(&count).Error; err != nil || count != 1 {
			t.Fatal(count, err)
		}
	}
	const reset = "DROP TABLE IF EXISTS ai_policy_intakes"
	run(reset)
	t.Cleanup(func() { run(reset) })
	run("CREATE TABLE ai_policy_intakes(source_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,status VARCHAR(24) NOT NULL)")
	run("INSERT INTO ai_policy_intakes(source_id,status) VALUES(7,'retrying')")
	apply("up")
	check("queued_revision=0 AND discovery_queue IS NULL")
	run("UPDATE ai_policy_intakes SET queued_revision=2,discovery_queue=JSON_OBJECT('items',JSON_ARRAY())")
	apply("up")
	check("queued_revision=2 AND JSON_LENGTH(discovery_queue,'$.items')=0")
	apply("down")
	apply("down")
	check("1=1")
	if db.Migrator().HasColumn("ai_policy_intakes", "queued_revision") || db.Migrator().HasColumn("ai_policy_intakes", "discovery_queue") {
		t.Fatal("新字段未撤销")
	}
	apply("up")
	check("queued_revision=0 AND discovery_queue IS NULL")
}
