//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策知识库列表的隔离库规模与分页回归
//
//  Date: 2026-12-22
//  Author: mixlinker

package policy

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// seedKnowledgeScale 复制清单中的共享引用关系和 PDF 页码，每组使用独立的合成来源。
func seedKnowledgeScale(t testing.TB, tx *gorm.DB, now time.Time, copies int) int {
	t.Helper()
	seeds := readPolicySeeds(t)
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", testPolicyURL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "0")
	checked, published := now.Add(-2*time.Hour), now.Add(-time.Hour)
	var sources []model.PolicySource
	var heads []model.Policy
	var rules []domain.Rule
	for group := 0; group < copies; group++ {
		index := map[string]int{}
		var refs [][]domain.Source
		for i, seed := range seeds {
			rule := *seed.Draft
			rule.Sources = append([]domain.Source(nil), rule.Sources...)
			for j, src := range rule.Sources {
				resource, fragment, _ := strings.Cut(src.URL, "#")
				k, ok := index[resource]
				if !ok {
					k = len(refs)
					index[resource] = k
					refs = append(refs, nil)
				}
				src.URL = fmt.Sprintf("%sg%d/file%d", testPolicyURL, group, k)
				if strings.HasSuffix(strings.ToLower(resource), ".pdf") {
					src.URL += ".pdf"
				}
				if fragment != "" {
					src.URL += "#" + fragment
				}
				rule.Sources[j] = src
				refs[k] = append(refs[k], src)
			}
			// 让状态分布与实际执行日期无关，同时保留每条政策的真实范围和引文。
			rule.ValidFrom, rule.ValidUntil = policyWindow(now, -30), ""
			rule.CheckedAt, rule.ReviewDueAt = evidence.Day(checked), policyWindow(now, 15)
			switch i % 12 {
			case 0:
				rule.ReviewDueAt = evidence.Day(now)
			case 1:
				rule.ValidUntil = evidence.Day(now)
			case 2:
				rule.ValidFrom = policyWindow(now, 1)
			case 3:
				rule.Sources[0].Quote = "清单回放中未收录的短引"
			}
			head := model.Policy{
				PolicyKey:      fmt.Sprintf("scale-%d-%d", group, i),
				State:          "published",
				CurrentVersion: 2,
				BaseVersion:    2,
				DraftRevision:  1,
				OwnerID:        4,
				UpdatedAt:      published,
			}
			indexPolicy(&head, &rule)
			heads = append(heads, head)
			rules = append(rules, rule)
		}
		for _, document := range refs {
			body := syntheticPolicyDocument(t, document) + "\n" + strings.Repeat("合成段落示例 Policy reference line.\n", 350)
			row := model.PolicySource{
				Title:         document[0].Title,
				URL:           policyfetch.ResourceURL(document[0].URL),
				Enabled:       true,
				IntervalHours: source.DefaultHours,
				Revision:      1,
				AttemptedAt:   &checked,
				NextCheckAt:   now.Add(24 * time.Hour),
			}
			source.RecordCheck(&row, 4, checked, body, nil)
			row.ConfirmedAt, row.ConfirmedDigest, row.ConfirmedMaterial = &checked, row.Digest, body
			sources = append(sources, row)
		}
	}
	if err := tx.CreateInBatches(&sources, 25).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.CreateInBatches(&heads, 50).Error; err != nil {
		t.Fatal(err)
	}
	var versions []model.PolicyVersion
	var runs []model.PolicyMaintenance
	var paused []uint64
	for i, head := range heads {
		for version := uint64(1); version <= 2; version++ {
			v := indexedPolicyVersion(version, rules[i]).PolicyVersion
			v.PolicyID, v.PublishedAt = head.ID, published
			versions = append(versions, v)
		}
		run := model.PolicyMaintenance{
			PolicyID: head.ID,
			Version:  2,
		}
		switch i % len(seeds) % 12 {
		case 4:
			paused = append(paused, head.ID)
		case 5:
			run.Status = "attention"
		case 6:
			run.Status = "retrying"
		case 7:
			run.LastUpdateAt = &published
		}
		runs = append(runs, run)
	}
	if err := tx.CreateInBatches(&versions, 50).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.CreateInBatches(&runs, 50).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&model.Policy{}).Where("id IN ?", paused).UpdateColumn("maintenance_paused", true).Error; err != nil {
		t.Fatal(err)
	}
	return len(heads)
}

// knowledgeReads 按 GORM 实际返回的结果统计列表读入进程的数据。
type knowledgeReads struct {
	// policies 是需要重新检查的政策投影条数。
	policies int
	// sources 是包含原文字段的来源条数。
	sources int
	// bytes 包括当前原文和可能误读的确认原文字节数。
	bytes int
}

// traceKnowledgeReads 只观察当前隔离数据库，避免额外的基准查询干扰测量。
func traceKnowledgeReads(t testing.TB, db *gorm.DB) *knowledgeReads {
	t.Helper()
	stats := &knowledgeReads{}
	name := "test:knowledge_reads"
	callback := db.Callback().Query()
	// count 忽略不携带政策内容或原文的轻量投影。
	count := func(q *gorm.DB) {
		switch rows := q.Statement.Dest.(type) {
		case *[]repository.KnowledgePolicy:
			stats.policies += len(*rows)
		case *[]repository.KnowledgeSourceInfo:
			for _, row := range *rows {
				stats.bytes += len(row.Material) + len(row.ConfirmedMaterial)
			}
		case *[]model.PolicySource:
			stats.sources += len(*rows)
			for _, row := range *rows {
				stats.bytes += len(row.Material) + len(row.ConfirmedMaterial)
			}
		}
	}
	if err := callback.After("gorm:query").Register(name, count); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := callback.Remove(name); err != nil {
			t.Error(err)
		}
	})
	return stats
}

// TestPolicyKnowledgeReadsMySQL 只改变一份共享原文，按实际引用核对重算范围与原文字节数。
func TestPolicyKnowledgeReadsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Session(&gorm.Session{Logger: logger.Discard}).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	now := time.Now().Truncate(time.Second)
	n := seedKnowledgeScale(t, tx, now, 1)
	repo := repository.New(tx).Policies
	svc := New(repo)
	var extra model.PolicySource
	if err := tx.First(&extra).Error; err != nil {
		t.Fatal(err)
	}
	extra.ID, extra.URL = 0, testPolicyURL+"unreferenced"
	if err := repo.AddSource(&extra); err != nil {
		t.Fatal(err)
	}
	stats := traceKnowledgeReads(t, tx)
	// list 每次只统计进入本次请求的原文与政策。
	list := func(page, size int) dto.PolicyKnowledge {
		t.Helper()
		*stats = knowledgeReads{}
		got, err := svc.Knowledge(t.Context(), "", page, size)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	all := list(1, n)
	if stats.policies != n || stats.sources != all.Sources-1 || stats.bytes == 0 {
		t.Fatalf("冷读未排除未引用的来源 %+v", stats)
	}
	count := map[uint64]int{}
	var shared uint64
	for _, item := range all.Items {
		seen := map[uint64]bool{}
		for _, ref := range item.Evidence {
			if !seen[ref.SourceID] {
				count[ref.SourceID]++
			}
			seen[ref.SourceID] = true
			if count[ref.SourceID] > count[shared] {
				shared = ref.SourceID
			}
		}
	}
	if count[shared] < 2 {
		t.Fatal("夹具未覆盖共享原件")
	}
	if page := list(2, 20); *stats != (knowledgeReads{}) || !reflect.DeepEqual(page.Items, all.Items[20:40]) {
		t.Fatalf("翻页重复读入 %+v", stats)
	}
	row, err := repo.Source(shared)
	if err != nil {
		t.Fatal(err)
	}
	row.Revision++
	row.AttemptedAt = &now
	source.RecordCheck(&row, 4, now, row.Material+"\n共享来源发生变化", nil)
	if ok, err := repo.UpdateSource(&row, "attempted_at", "checked_at", "changed_at", "status", "material", "digest", "difference"); err != nil || !ok {
		t.Fatalf("变更原文失败 %v", err)
	}
	changed := list(1, n)
	if stats.policies != count[shared] || stats.sources != 1 || stats.bytes != len(row.Material) {
		t.Fatalf("共享来源引用 %d 次，实际读取 %+v", count[shared], stats)
	}
	t.Logf("共享原文更新重算 %d 条政策，读取 %d 份原文，共 %d 字节", stats.policies, stats.sources, stats.bytes)
	for _, item := range changed.Items {
		for _, ref := range item.Evidence {
			if ref.SourceID == shared && (ref.SourceRevision != row.Revision || ref.Status != "changed") {
				t.Fatalf("政策 %d 沿用了旧原文", item.PolicyID)
			}
		}
	}
	row.Revision++
	if ok, err := repo.UpdateSource(&row, "revision"); err != nil || !ok {
		t.Fatalf("更新修订号失败 %v", err)
	}
	list(1, 20)
	if stats.policies != count[shared] || stats.sources != 0 || stats.bytes != 0 {
		t.Fatalf("修订号变化不应重读相同原文 %+v", stats)
	}
}

// BenchmarkPolicyKnowledgeScaleMySQL 以全量结果校验每页的完整输出，单独测量后台默认页大小的查询。
func BenchmarkPolicyKnowledgeScaleMySQL(b *testing.B) {
	db := servicetest.Open(b)
	for _, copies := range []int{1, 10} {
		b.Run(fmt.Sprintf("%dx", copies), func(b *testing.B) {
			// 批量夹具包含大段合成原文，不将慢插入的整条 SQL 输出到测试日志。
			tx := db.Session(&gorm.Session{Logger: logger.Discard}).Begin()
			defer tx.Rollback()
			defer repository.SetDefaultDB(nil)
			now := time.Now().Truncate(time.Second)
			n := seedKnowledgeScale(b, tx, now, copies)
			repo := repository.New(tx).Policies
			svc := New(repo)
			stats := traceKnowledgeReads(b, tx)
			// read 执行一次后台列表请求，包含配置、来源、版本、证据与汇总。
			read := func(status string, page, size int) dto.PolicyKnowledge {
				b.Helper()
				board, err := svc.Knowledge(b.Context(), status, page, size)
				if err != nil {
					b.Fatal(err)
				}
				return board
			}
			start := time.Now()
			all := read("", 1, n)
			cold := time.Since(start)
			if all.Published != n || len(all.Items) != n || all.Healthy != stats.sources || stats.policies != n || stats.bytes == 0 || all.Covered >= n {
				b.Fatalf("发布 %d/%d，健康来源 %d/%d，依据完整 %d", all.Published, n, all.Healthy, stats.sources, all.Covered)
			}
			b.Logf("冷读 %v，政策 %d，来源 %d，原文 %d 字节，依据完整 %d", cold, stats.policies, stats.sources, stats.bytes, all.Covered)
			*stats = knowledgeReads{}
			for _, status := range []string{"", "ready", "due", "normal", "waiting", "future", "historical", "retrying", "attention", "paused", "updated"} {
				var matches []dto.PolicyKnowledgeItem
				digest := sha256.New()
				for _, item := range all.Items {
					if item.Version != 2 {
						b.Fatalf("误读历史版本 %d", item.PolicyID)
					}
					if status == "" || item.Status == status || status == "ready" && item.Eligible ||
						status == "due" && item.ReviewDueAt <= policyWindow(now, 7) ||
						status == "updated" && item.LastUpdateAt != nil {
						matches = append(matches, item)
						fmt.Fprintf(digest, "%d/%s/%t/%v\n", item.PolicyID, item.Status, item.Eligible, item.Evidence)
					}
				}
				if len(matches) == 0 {
					b.Fatalf("未覆盖筛选 %q", status)
				}
				// 对比汇总、条目顺序、证据和凭证，同时检查末页之后的空列表。
				want := all
				want.Total = int64(len(matches))
				for page, start := 1, 0; ; page, start = page+1, start+100 {
					want.Items = matches[min(start, len(matches)):min(start+100, len(matches))]
					if !reflect.DeepEqual(read(status, page, 100), want) {
						b.Fatalf("筛选 %q 第 %d 页与全量结果不符", status, page)
					}
					if start >= len(matches) {
						break
					}
				}
				b.Logf("筛选 %q 共 %d 条，顺序与依据摘要 %x", status, len(matches), digest.Sum(nil)[:6])
			}
			if *stats != (knowledgeReads{}) {
				b.Fatalf("状态筛选重复读取 %+v", stats)
			}
			b.ReportAllocs()
			var board dto.PolicyKnowledge
			for b.Loop() {
				board = read("", 1, 20)
			}
			b.ReportMetric(float64(stats.policies)/float64(b.N), "policies/op")
			b.ReportMetric(float64(stats.bytes)/float64(b.N), "material-B/op")
			if !reflect.DeepEqual(board.Items, all.Items[:20]) || *stats != (knowledgeReads{}) {
				b.Fatal("默认页首屏不一致")
			}
		})
	}
}
