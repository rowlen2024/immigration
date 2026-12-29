//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目可见性及相关业务展示回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/internal/testimage"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPublicProjectsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	testimage.Prepare(t, "news.png", 720, 480)
	testimage.WriteLegacy(t, "news_thumb.jpg", 200, 133)
	repos := repository.New(tx)
	svc := service.New(repos, &config.Config{})

	prefix := fmt.Sprintf("visibility-%d", time.Now().UnixNano())
	projects := make([]model.Project, 4)
	for i := range projects {
		slug := fmt.Sprintf("%s-%d", prefix, i)
		projects[i] = model.Project{
			Name:      slug,
			Slug:      slug,
			Country:   slug,
			SortOrder: i,
			Status:    1,
		}
	}
	if err := tx.Create(&projects).Error; err != nil {
		t.Fatal(err)
	}
	a, b, draft, removed := projects[0], projects[1], projects[2], projects[3]
	setStatus := func(p model.Project, status int8) {
		t.Helper()
		// 不改更新时间，仅修改状态也必须使公开数据失效。
		if err := tx.Model(&p).UpdateColumn("status", status).Error; err != nil {
			t.Fatal(err)
		}
	}
	setStatus(draft, 0)
	if err := tx.Delete(&removed).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.Requirement{
		ProjectID: draft.ID,
		Label:     "hidden child",
	}).Error; err != nil {
		t.Fatal(err)
	}

	// 公开卡片不得读取文章正文，也不能保留指向隐藏项目的旧链接。
	pages := []model.Page{
		{
			Title:      "public news",
			Slug:       prefix + "-news",
			Status:     "published",
			ProjectID:  &draft.ID,
			Content:    "full article",
			MetaTitle:  "metadata",
			Tags:       []string{"tag"},
			CoverImage: "/uploads/news.png",
		},
		{
			Title:  "draft news",
			Slug:   prefix + "-secret",
			Status: "draft",
		},
		{
			Title:  "same order",
			Slug:   prefix + "-newer",
			Status: "published",
		},
		{
			Title:     "last",
			Slug:      prefix + "-last",
			Status:    "published",
			SortOrder: 2,
		},
		{
			Title:  "deleted news",
			Slug:   prefix + "-deleted",
			Status: "published",
		},
	}
	if err := tx.Create(&pages).Error; err != nil {
		t.Fatal(err)
	}
	if err := repos.Project.AddNews(a.ID, []uint64{pages[0].ID, pages[1].ID, pages[2].ID, pages[3].ID, pages[4].ID}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&pages[4]).Error; err != nil {
		t.Fatal(err)
	}
	detail, err := repos.Project.FindPublishedBySlug(a.Slug)
	if err != nil || len(detail.News) != 3 {
		t.Fatalf("project news preload: %v, %v", detail, err)
	}
	if page := detail.News[1]; page.ID != pages[0].ID || page.Content != "" || page.MetaTitle != "" || page.ProjectID != nil || len(page.Tags) != 0 {
		t.Fatalf("public news loaded full page: %+v", page)
	}
	adminNews, err := svc.Project.ListNews(a.ID)
	if err != nil || len(adminNews) != 4 ||
		!slices.ContainsFunc(adminNews, func(p model.Page) bool { return p.ID == pages[0].ID && p.Content == "full article" }) ||
		!slices.ContainsFunc(adminNews, func(p model.Page) bool { return p.ID == pages[1].ID && p.Status == "draft" }) {
		t.Fatalf("admin news lost article data or drafts: %+v, %v", adminNews, err)
	}
	slugs := []string{b.Slug, draft.Slug, removed.Slug, a.Slug}
	raw, err := json.Marshal(slugs)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.CompareConfig{
		ProjectID:     a.ID,
		CompareWith:   raw,
		CompareFields: []byte(`["country"]`),
	}).Error; err != nil {
		t.Fatal(err)
	}

	for _, slug := range []string{draft.Slug, removed.Slug, prefix + "-missing"} {
		if _, err := svc.Project.GetBySlug(slug); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("expected missing public project for %q: %v", slug, err)
		}
	}
	if p, err := repos.Project.FindBySlug(draft.Slug); err != nil || p.ID != draft.ID {
		t.Fatalf("admin lookup lost a draft: %v", err)
	}
	if _, err := svc.Project.Update(a.ID, dto.UpdateProjectRequest{Slug: draft.Slug}); err == nil || !strings.Contains(err.Error(), "已被使用") {
		t.Fatalf("expected cross-status slug conflict: %v", err)
	}
	rows, total, err := svc.Project.List(dto.ProjectListRequest{
		Name:   prefix,
		Status: "0",
	})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != draft.ID {
		t.Fatalf("admin draft list: %d / %d, %v", len(rows), total, err)
	}
	for i, want := range []uint64{a.ID, b.ID, 0} {
		rows, total, err := svc.Project.List(dto.ProjectListRequest{
			Name:   prefix,
			Status: "1",
			PaginationRequest: dto.PaginationRequest{
				Page:    i + 1,
				PerPage: 1,
			},
		})
		if err != nil || total != 2 || (want == 0 && len(rows) != 0) || (want != 0 && (len(rows) != 1 || rows[0].ID != want)) {
			t.Fatalf("published page %d: got %d of %d, err %v", i+1, len(rows), total, err)
		}
	}
	for _, tc := range []struct {
		public bool
		total  int64
	}{{true, 2}, {false, 3}} {
		_, total, err := svc.Project.Options(dto.ProjectOptionRequest{Name: prefix}, tc.public)
		if err != nil || total != tc.total {
			t.Fatalf("public=%v options total %d, err %v", tc.public, total, err)
		}
	}
	// 回显和关键词必须先按权限筛选，再执行分页和计数。
	matches, count, err := svc.Project.Options(dto.ProjectOptionRequest{
		Slugs:   []string{b.Slug, draft.Slug, removed.Slug, strings.ToUpper(a.Slug), a.Slug + " "},
		Keyword: prefix,
	}, true)
	if err != nil || count != 1 || len(matches) != 1 || matches[0].ID != b.ID {
		t.Fatalf("公开路径定位错误：%v %d %v", matches, count, err)
	}
	matches, count, err = svc.Project.Options(dto.ProjectOptionRequest{ID: &draft.ID}, false)
	if err != nil || count != 1 || len(matches) != 1 || matches[0].Slug != draft.Slug {
		t.Fatalf("后台未回显下架项目：%v %d %v", matches, count, err)
	}
	assertTargets := func(want ...string) {
		t.Helper()
		p, err := svc.Project.GetBySlug(a.Slug)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.News) != 3 || p.News[0].ID != pages[2].ID || p.News[1].ID != pages[0].ID || p.News[2].ID != pages[3].ID {
			t.Fatalf("unexpected public news: %+v", p.News)
		}
		if card := p.News[1]; card.Title != pages[0].Title || card.Slug != pages[0].Slug || card.CreatedAt.IsZero() ||
			card.CoverImage != pages[0].CoverImage || card.CoverImageVariants["thumb"].URL != "/uploads/news_thumb.jpg" {
			t.Fatalf("incomplete public card: %+v", card)
		}
		var got []string
		if p.CompareConfig != nil {
			got = p.CompareConfig.CompareWith
		}
		if !slices.Equal(got, want) {
			t.Fatalf("public comparison targets %v, want %v", got, want)
		}
	}
	assertTargets(b.Slug, a.Slug)
	compare, err := svc.Project.CompareRows(slugs, []string{"country"})
	if err != nil || len(compare.Projects) != 2 || len(compare.Rows) != 1 || len(compare.Rows[0].Values) != 2 {
		t.Fatalf("mixed comparison: %+v, %v", compare, err)
	}
	for i, project := range compare.Projects {
		if (project.Slug != a.Slug && project.Slug != b.Slug) || compare.Rows[0].Values[i] != project.Slug {
			t.Fatalf("wrong comparison column: %+v", compare)
		}
	}

	keys := []string{"public:projects:list", "public:project:" + a.Slug, "public:project:" + b.Slug,
		"public:compare:" + a.Slug + ":" + b.Slug, "public:project:" + draft.Slug, "public:project:" + prefix + "-missing"}
	versions := func() map[string]string {
		t.Helper()
		values, err := svc.PublicVersion.Resolve(keys)
		if err != nil || len(values) != len(keys) || values[keys[4]] != values[keys[5]] {
			t.Fatalf("a draft and unknown slug should have identical public versions: %v %v", values, err)
		}
		return values
	}
	before := versions()
	setStatus(b, 0)
	after := versions()
	for _, key := range keys[:4] {
		if before[key] == after[key] {
			t.Errorf("withdrawal did not invalidate %s", key)
		}
	}
	if after[keys[2]] != after[keys[5]] {
		t.Error("withdrawn detail has a non-empty public version")
	}
	assertTargets()
	if _, err := svc.Project.CompareRows(slugs, nil); err == nil {
		t.Fatal("comparison accepted only one published project")
	}
	cfg, err := svc.CompareConfig.GetByProjectID(a.ID)
	if err != nil || cfg == nil {
		t.Fatalf("admin configuration disappeared: %v", err)
	}
	var original []string
	if err := json.Unmarshal(cfg.CompareWith, &original); err != nil || !slices.Equal(original, slugs) {
		t.Fatalf("public reads changed admin configuration: %v, %v", original, err)
	}
	setStatus(b, 1)
	assertTargets(b.Slug, a.Slug)
}
