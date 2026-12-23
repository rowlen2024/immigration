//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  导航类目与项目上下架测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package navigation

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/servicetest"
)

type navCategoryFixture struct {
	category model.ProjectCategory
}

func (f *navCategoryFixture) FindByID(uint64) (*model.ProjectCategory, error) {
	return &f.category, nil
}

func (f *navCategoryFixture) FindByIDs([]uint64) ([]model.ProjectCategory, error) {
	return []model.ProjectCategory{f.category}, nil
}

func TestPublicNavUsesOnlyPreloadedPageSlug(t *testing.T) {
	page := &model.Page{
		ID:      9,
		Slug:    "guides/test",
		Content: "private",
	}
	missing := uint64(10)
	svc := New(testfixture.NavigationRepo{Items: []model.Navigation{
		{
			ID:       1,
			LinkType: "page",
			PageID:   &page.ID,
			Page:     page,
		},
		{
			ID:       2,
			LinkType: "page",
			PageID:   &missing,
		},
		{
			ID:       3,
			LinkType: "custom",
			Page:     page,
		},
	}}, &testfixture.ProjectRepo{}, &testfixture.PageRepo{}, &navCategoryFixture{}, servicetest.DryRun(t).PublicVersion)
	tree, err := svc.GetTree("header")
	if err != nil || len(tree) != 3 || tree[0].Link == nil || *tree[0].Link != "/pages/guides/test" ||
		tree[1].Link == nil || *tree[1].Link != "/pages/" {
		t.Fatalf("unexpected page links: %+v (%v)", tree, err)
	}
	for _, item := range tree {
		if item.Page != nil {
			t.Fatalf("public navigation exposed page data: %+v", item)
		}
	}
}

func TestPublicNavOnlyShowsPublishedProjectBranches(t *testing.T) {
	project := model.Project{
		ID:     971,
		Slug:   "private",
		Status: 1,
	}
	parentID := uint64(80)
	custom := "/projects/%70rivate?x=1#notes"
	category := "/projects/category/hot"
	svc := New(testfixture.NavigationRepo{Items: []model.Navigation{
		{
			ID:        parentID,
			LinkType:  "project",
			ProjectID: &project.ID,
		},
		{
			ID:       81,
			ParentID: &parentID,
			LinkType: "custom",
			Label:    "child",
		},
		{
			ID:       82,
			LinkType: "custom",
			Link:     &custom,
		},
		{
			ID:       83,
			LinkType: "custom",
			Link:     &category,
		},
	}},
		&testfixture.ProjectRepo{
			FindByIDFn:         func(uint64) (*model.Project, error) { return &project, nil },
			FindByIDsLightFn:   func([]uint64) ([]model.Project, error) { return []model.Project{project}, nil },
			FindBySlugsLightFn: func([]string) ([]model.Project, error) { return []model.Project{project}, nil },
		},
		&testfixture.PageRepo{}, &navCategoryFixture{}, servicetest.DryRun(t).PublicVersion)
	tree, err := svc.GetTree("header")
	if err != nil || len(tree) != 3 || len(tree[0].Children) != 1 || *tree[0].Link != "/projects/private" {
		t.Fatalf("published: %+v (%v)", tree, err)
	}
	project.Status = 0
	tree, err = svc.GetTree("header")
	if err != nil || len(tree) != 1 || tree[0].ID != 83 {
		t.Fatalf("unpublished: %+v (%v)", tree, err)
	}
	admin, err := svc.GetAdminTree()
	if err != nil || len(admin) != 3 || len(admin[0].Children) != 1 || *admin[0].Link != "/projects/private" {
		t.Fatalf("admin: %+v (%v)", admin, err)
	}
	project.Status, project.Slug = 1, "renamed"
	tree, err = svc.GetTree("header")
	if err != nil || len(tree) != 2 || *tree[0].Link != "/projects/renamed" {
		t.Fatalf("republished: %+v (%v)", tree, err)
	}
}

func TestCategoryNavResolvesURLWithoutReplacingShortcuts(t *testing.T) {
	parentID, categoryID := uint64(8), uint64(9)
	shortcut := "/projects/eb5"
	categories := &navCategoryFixture{category: model.ProjectCategory{
		ID:     categoryID,
		Name:   "热门项目",
		Slug:   "hot",
		Status: model.ProjectCategoryPublished,
	}}
	projects := &testfixture.ProjectRepo{FindBySlugsLightFn: func([]string) ([]model.Project, error) {
		return []model.Project{{
			Slug:   "eb5",
			Status: 1,
		}}, nil
	}}
	svc := New(testfixture.NavigationRepo{Items: []model.Navigation{
		{
			ID:         parentID,
			LinkType:   "category",
			CategoryID: &categoryID,
		},
		{
			ID:       10,
			ParentID: &parentID,
			LinkType: "custom",
			Link:     &shortcut,
		},
		{
			ID:         11,
			LinkType:   "category",
			CategoryID: &categoryID,
		},
	}},
		projects, &testfixture.PageRepo{}, categories, servicetest.DryRun(t).PublicVersion)

	assertTree := func(wantLink string, wantRoots int) model.Navigation {
		t.Helper()
		tree, err := svc.GetTree("header")
		if err != nil || len(tree) != wantRoots || len(tree[0].Children) != 1 {
			t.Fatalf("invalid navigation tree: %+v (%v)", tree, err)
		}
		parent, child := tree[0], tree[0].Children[0]
		if child.ID != 10 || child.Link == nil || *child.Link != shortcut {
			t.Fatalf("existing shortcut did not survive the category navigation: %+v", child)
		}
		gotLink := ""
		if parent.Link != nil {
			gotLink = *parent.Link
		}
		if gotLink != wantLink {
			t.Fatalf("wrong category link, expected %q: %+v", wantLink, parent)
		}
		return parent
	}
	parent := assertTree("/projects/category/hot", 2)
	publicJSON, err := json.Marshal(parent)
	if err != nil || strings.Contains(string(publicJSON), `"category_id"`) || strings.Contains(string(publicJSON), `"category":`) {
		t.Fatalf("unexpected public navigation payload: %s (%v)", publicJSON, err)
	}
	admin := dto.NewAdminNavigationItem(parent)
	if admin.CategoryID == nil || *admin.CategoryID != categoryID || admin.Category == nil || admin.Category.Name != "热门项目" {
		t.Fatalf("admin navigation missing selected category: %+v", admin)
	}

	categories.category.Status = model.ProjectCategoryDraft
	assertTree("", 1)
}
