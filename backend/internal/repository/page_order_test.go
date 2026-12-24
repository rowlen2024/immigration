package repository

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// TestPublicPageQueries 固定公开文章与搜索卡片的选列，核对旧项目字段和多项目关联的可见范围。
func TestPublicPageQueries(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &PageRepo{db: db}
	if _, _, err := repo.FindAll(PageFilter{Public: true}); err != nil {
		t.Fatal(err)
	}
	list := lastSQL(t, recorder)
	if !strings.HasSuffix(list, "order by is_pinned desc, sort_order asc, id desc") {
		t.Fatalf("公开列表应按置顶、排序值和编号全量返回，实际 SQL 为 %s", list)
	}
	if _, err := repo.FindBySlugPublished("news/test"); err != nil {
		t.Fatal(err)
	}
	detail := lastSQL(t, recorder)
	if !strings.Contains(detail, "slug = 'news/test'") {
		t.Fatalf("详情应按完整路径筛选，实际 SQL 为 %s", detail)
	}
	// 公开列表目前也返回正文。旧 project_id 按项目可见性单独投影，不能影响文章自身的发布状态。
	const projection = "select pages.id, (select p.id from projects p where p.id = pages.project_id and p.status = 1 and p.deleted_at is null) as project_id, " +
		"pages.title, pages.slug, pages.content, pages.cover_image, pages.tags, pages.meta_title, pages.meta_description, pages.template, " +
		"pages.page_type, pages.status, pages.sort_order, pages.is_pinned, pages.created_at, pages.updated_at from pages"
	for _, sql := range []string{list, detail} {
		if !strings.HasPrefix(sql, projection) || !strings.Contains(sql, "pages.status = 'published'") || !strings.Contains(sql, "pages.deleted_at is null") {
			t.Fatalf("文章字段或可见范围变化，实际 SQL 为 %s", sql)
		}
	}
	if _, err := repo.FindProjectsByPageID(12); err != nil {
		t.Fatal(err)
	}
	projects := lastSQL(t, recorder)
	if !strings.HasPrefix(projects, "select projects.id, projects.name, projects.slug from projects") ||
		!strings.Contains(projects, "project_news.page_id = 12 and projects.status = 1") ||
		!strings.Contains(projects, "projects.deleted_at is null") || !strings.HasSuffix(projects, "order by projects.id asc") {
		t.Fatalf("文章关联项目选列、可见范围或顺序变化，实际 SQL 为 %s", projects)
	}
	if _, err := repo.Search("政策"); err != nil {
		t.Fatal(err)
	}
	if sql := lastSQL(t, recorder); !strings.HasPrefix(sql, "select pages.id, pages.title, pages.slug, pages.cover_image, pages.created_at from pages") {
		t.Fatalf("搜索文章仅应读取卡片字段，实际 SQL 为 %s", sql)
	}
}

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

// TestPageAuditSourceQuery 确认排名范围与后台发布列表一致，正文只取本次指定的文章。
func TestPageAuditSourceQuery(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &PageRepo{
		db: db,
	}
	if _, err := repo.FindAuditSources([]uint64{5, 8, 2}); err != nil {
		t.Fatal(err)
	}
	sql := lastSQL(t, recorder)
	for _, fragment := range []string{
		"select pages.*, ranked.position from pages",
		"join (select id, row_number() over (order by is_pinned desc, sort_order asc, id desc) as position from pages where status = 'published' and pages.deleted_at is null) as ranked on ranked.id = pages.id",
		"where pages.id in (5,8,2)",
		"order by field(pages.id, 5,8,2)",
	} {
		if !strings.Contains(sql, fragment) {
			t.Fatalf("定位查询缺失 %q，实际 SQL 为 %s", fragment, sql)
		}
	}
}

// TestPageReviewQueryScope 已引用的文章与未建记录的总数都必须在查询时限定范围。
func TestPageReviewQueryScope(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &PolicyRepo{
		db: db,
	}
	query := PolicyReviewsQuery{
		Page:      1,
		Size:      20,
		Today:     "2026-12-24",
		PageIDs:   []uint64{5, 8, 2},
		Published: true,
	}
	// 空结果无需逐篇读取引用和分类。
	classify := func([]model.Page, []model.PagePolicyRef, []VersionState) []dto.PolicyPageReview {
		t.Fatal("无结果时意外触发分类")
		return nil
	}
	if _, err := repo.ReviewPages(query, classify); err != nil {
		t.Fatal(err)
	}
	if len(recorder.statements) != 2 {
		t.Fatalf("期望一次查找和一次计数，收到 %v", recorder.statements)
	}
	for _, statement := range recorder.statements {
		sql := normalizeSQL(statement)
		for _, condition := range []string{"pages.id in (5,8,2)", "pages.status = 'published'", "pages.deleted_at is null"} {
			if !strings.Contains(sql, condition) {
				t.Fatalf("复查查询缺少 %s，实际 SQL 为 %s", condition, sql)
			}
		}
	}
	query.PageIDs = nil
	query.Published = false
	recorder.statements = nil
	if _, err := repo.ReviewPages(query, classify); err != nil {
		t.Fatal(err)
	}
	for _, statement := range recorder.statements {
		sql := normalizeSQL(statement)
		if strings.Contains(sql, "pages.id in (") || strings.Contains(sql, "pages.status =") {
			t.Fatalf("省略筛选意外缩小了复查范围，实际 SQL 为 %s", sql)
		}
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
