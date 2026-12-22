//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证页面审核摘要迁移的重试与回退
//
//  Date: 2026-12-22
//  Author: mixlinker

package database

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/testdb"
)

// TestPagePolicyDigestMigration 验证升级和登记中断后重试不覆盖已审摘要，降级仍能识别待核稿。
func TestPagePolicyDigestMigration(t *testing.T) {
	db := testdb.Open(t, testdb.Migration)
	// run 只对本轮独立迁移库执行脚本。
	run := func(query string) {
		t.Helper()
		if err := db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	// apply 沿用迁移执行器的拆句规则。
	apply := func(name string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "database", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, query := range splitStatements(string(data)) {
			run(query)
		}
	}
	// check 要求唯一的旧行仍满足当前版本约束。
	check := func(condition string) {
		t.Helper()
		var n int
		if err := db.Raw("SELECT COUNT(*) FROM page_policy_refs WHERE " + condition).Scan(&n).Error; err != nil || n != 1 {
			t.Fatal(condition, n, err)
		}
	}
	// reset 仅清理本用例在独立库中构造的引用表。
	const reset = "DROP TABLE IF EXISTS page_policy_refs"
	run(reset)
	t.Cleanup(func() { run(reset) })
	apply("000042_add_page_policy_refs.up.sql")
	run("INSERT INTO page_policy_refs(page_id,policy_id,version,scope,quote,saved_digest,stale) VALUES(1,0,0,JSON_OBJECT(),'','old',true)")
	// up 给升级前的引用表增加正文摘要列。
	const up = "000051_page_policy_body_digest.up.sql"
	// down 只撤销正文摘要列。
	const down = "000051_page_policy_body_digest.down.sql"
	apply(up)
	check("stale AND saved_digest='old' AND body_digest=''")
	run("UPDATE page_policy_refs SET body_digest='known'")
	apply(up)
	check("stale AND saved_digest='old' AND body_digest='known'")
	apply(down)
	apply(down)
	check("stale AND saved_digest='old'")
	if db.Migrator().HasColumn("page_policy_refs", "body_digest") {
		t.Fatal("回退后仍存在新字段")
	}
	apply(up)
	check("stale AND saved_digest='old' AND body_digest=''")
}
