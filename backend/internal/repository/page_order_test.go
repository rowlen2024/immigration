package repository

import (
	"strings"
	"testing"
)

func TestPageRepoFindAllOrdersPinnedPagesFirst(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &PageRepo{db: db}

	if _, _, err := repo.FindAll(PageFilter{Page: 2, PerPage: 10}); err != nil {
		t.Fatalf("生成页面列表 SQL 失败: %v", err)
	}

	sql := lastSQL(t, recorder)
	expected := "order by is_pinned desc, sort_order asc, id desc"
	if !strings.Contains(sql, expected) {
		t.Fatalf("页面列表排序不正确，期望包含 %q，实际 SQL: %s", expected, sql)
	}
	if strings.Index(sql, expected) > strings.Index(sql, "limit 10") {
		t.Fatalf("页面列表必须先排序再分页，实际 SQL: %s", sql)
	}
}

func TestPageRepoFindOptionsOrdersPinnedPagesFirst(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &PageRepo{db: db}

	if _, _, err := repo.FindOptions(PageFilter{Page: 1, PerPage: 500}); err != nil {
		t.Fatalf("生成页面选项 SQL 失败: %v", err)
	}

	sql := lastSQL(t, recorder)
	expected := "order by is_pinned desc, sort_order asc, id desc"
	if !strings.Contains(sql, expected) {
		t.Fatalf("页面选项排序不正确，期望包含 %q，实际 SQL: %s", expected, sql)
	}
}

func TestPageRepoFindRelatedBySlugBuildsScopedDistinctQuery(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &PageRepo{db: db}

	if _, err := repo.FindRelatedBySlug("current-news", 4); err != nil {
		t.Fatalf("failed to build related pages SQL: %v", err)
	}

	if len(recorder.statements) != 3 {
		t.Fatalf("expected seed, shared project and fallback queries, got %v", recorder.statements)
	}
	seed, sql, fallback := normalizeSQL(recorder.statements[0]), normalizeSQL(recorder.statements[1]), lastSQL(t, recorder)
	if !strings.HasPrefix(seed, "select id,tags from pages") || !strings.HasPrefix(fallback, "select "+pageCardColumns+" from pages") {
		t.Fatalf("unexpected related page projections: %s / %s", seed, fallback)
	}
	if strings.Contains(fallback, "project_news") {
		t.Fatalf("project filter leaked into fallback: %s", fallback)
	}
	checks := []string{
		"select distinct " + pageCardColumns + ", pages.is_pinned from pages",
		"join project_news on project_news.page_id = pages.id",
		"join projects on projects.id = project_news.project_id and projects.status = 1 and projects.deleted_at is null",
		"project_news.project_id in (select project_id from project_news where page_id = 0)",
		"pages.id <> 0",
		"pages.status = 'published'",
		"pages.page_type = 'news'",
		"pages.deleted_at is null",
		"order by pages.is_pinned desc, pages.created_at desc, pages.id desc",
		"limit 4",
	}
	for _, check := range checks {
		if !strings.Contains(sql, check) {
			t.Fatalf("expected SQL to contain %q, got: %s", check, sql)
		}
	}
}
