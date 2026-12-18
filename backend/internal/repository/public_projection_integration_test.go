package repository

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
)

func TestNavigationPageProjectionMySQL(t *testing.T) {
	tx := openRepositoryTestDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()

	page := model.Page{Title: "Test", Slug: fmt.Sprintf("nav/%d", time.Now().UnixNano()), Content: "body", Status: "published"}
	if err := tx.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	item := model.Navigation{Label: "Test", PageID: &page.ID, LinkType: "page", DisplayPosition: "header", Status: true}
	if err := tx.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	findPage := func() *model.Page {
		t.Helper()
		items, err := (&NavRepo{db: tx}).FindAllActiveByPosition("header")
		i := slices.IndexFunc(items, func(n model.Navigation) bool { return n.ID == item.ID })
		if err != nil || i == -1 {
			t.Fatalf("lookup navigation item %d: %v", item.ID, err)
		}
		return items[i].Page
	}
	if p := findPage(); p == nil || p.ID != page.ID || p.Slug != page.Slug || p.Title != "" || p.Content != "" {
		t.Fatalf("unexpected navigation page: %+v", p)
	}
	if err := tx.Delete(&page).Error; err != nil {
		t.Fatal(err)
	}
	if findPage() != nil {
		t.Fatal("preloaded a deleted page")
	}
}

func TestProjectProjectionsMySQL(t *testing.T) {
	tx := openRepositoryTestDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()

	p := model.Project{
		Slug: fmt.Sprintf("projection-%d", time.Now().UnixNano()), Name: "Test", Status: 1,
		Tagline: "tagline", OverviewText: "overview", CoverImage: "cover", PolicyText: "body",
		Requirements:   []model.Requirement{{Label: "second", SortOrder: 2}, {Label: "first", SortOrder: 1, IsRequired: true}},
		TimelinePhases: []model.TimelinePhase{{PhaseNumber: 1, Title: "Start", Description: "full phase"}},
		FAQs:           []model.FAQ{{Question: "A", Answer: "a"}, {Question: "B", Answer: "b"}},
	}
	if err := tx.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	repo := &ProjectRepo{db: tx}
	rows, err := repo.FindBySlugs([]string{p.Slug})
	if err != nil || len(rows) != 1 {
		t.Fatalf("compare: %+v (%v)", rows, err)
	}
	got := rows[0]
	if got.Name != p.Name || got.OverviewText != p.OverviewText || got.PolicyText != "" || len(got.FAQs) != 0 ||
		len(got.Requirements) != 2 || got.Requirements[0].Label != "first" || !got.Requirements[0].IsRequired ||
		len(got.TimelinePhases) != 1 || got.TimelinePhases[0].Description != "" {
		t.Fatalf("incorrect comparison fields: %+v", got)
	}
	projects, err := (&FAQRepo{db: tx}).FindDistinctProjects()
	if err != nil {
		t.Fatal(err)
	}
	matches := 0
	for _, option := range projects {
		if option.ID == p.ID {
			matches++
			if option.Name != p.Name || option.Slug != p.Slug || option.OverviewText != "" {
				t.Fatalf("unexpected FAQ project: %+v", option)
			}
		}
	}
	if matches != 1 {
		t.Fatalf("expected one option for two FAQs, got %d", matches)
	}

	// 首页后台配置、历史线索仍要读取已下架的项目。
	if err := tx.Model(&p).UpdateColumn("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	ids, err := repo.FindByIDsLight([]uint64{p.ID})
	if err != nil {
		t.Fatal(err)
	}
	slugs, err := repo.FindBySlugsLight([]string{p.Slug})
	if err != nil {
		t.Fatal(err)
	}
	for _, links := range [][]model.Project{ids, slugs} {
		if len(links) != 1 || links[0].ID != p.ID || links[0].Slug != p.Slug || links[0].Name != p.Name ||
			links[0].Status != 0 || links[0].OverviewText != "" {
			t.Fatalf("unexpected historical lookup: %+v", links)
		}
	}
	featured, err := repo.FindFeaturedByIDs([]uint64{p.ID})
	if err != nil || len(featured) != 1 || featured[0].Tagline != p.Tagline || featured[0].CoverImage != p.CoverImage ||
		featured[0].OverviewText != p.OverviewText || featured[0].PolicyText != "" {
		t.Fatalf("unexpected featured project: %+v (%v)", featured, err)
	}
}
