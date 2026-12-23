//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例的公开可见性回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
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

func TestPublicProjectAssociationsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	testimage.Prepare(t, "demo.png", 360, 240)
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{})
	prefix := fmt.Sprintf("assoc-%d", time.Now().UnixNano())
	projects := []model.Project{
		{
			Name: "已发布",
			Slug: prefix + "-visible",
		},
		{
			Name: "未发布",
			Slug: prefix + "-hidden",
		},
		{
			Name: "已删除",
			Slug: prefix + "-deleted",
		},
	}
	if err := tx.Create(&projects).Error; err != nil {
		t.Fatal(err)
	}
	hidden := &projects[1]
	plain := strings.Repeat("测", 120)
	rich := `<p><img alt="` + strings.Repeat("x", 800) + `">A&amp;B</p>`
	for i, id := range []*uint64{&projects[0].ID, &hidden.ID, &projects[2].ID, nil} {
		name := fmt.Sprintf("%s-%d", prefix, i)
		content := plain
		if id == nil {
			content = rich
		}
		for _, row := range []any{
			&model.Case{
				Name:             name,
				ProjectID:        id,
				Slug:             name,
				Content:          content,
				PhotoURL:         "/uploads/demo.png",
				InvestmentAmount: "5万",
				ProcessingPeriod: "3个月",
			},
			&model.FAQ{
				Question:  name,
				Answer:    "回答",
				ProjectID: id,
				IsGlobal:  id == nil,
			},
			&model.Testimonial{
				Nickname:  name,
				ProjectID: id,
			},
		} {
			if err := tx.Create(row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	page := model.Page{
		Title:     prefix,
		Slug:      prefix,
		ProjectID: &hidden.ID,
		Status:    "published",
		PageType:  "news",
		Content:   prefix + "-body",
	}
	if err := tx.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.Page{
		Title:  prefix,
		Slug:   prefix + "-draft",
		Status: "draft",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&projects[2]).Error; err != nil {
		t.Fatal(err)
	}

	caseKey := "public:case:" + prefix + "-1"
	keys := []string{caseKey, "public:cases:list", "public:faqs:list", "public:faqs:projects",
		"public:testimonials:list", "public:pages:list", "public:page:" + prefix}
	versions := func() map[string]string {
		t.Helper()
		v, err := svc.PublicVersion.Resolve(keys)
		if err != nil || len(v) != len(keys) {
			t.Fatalf("resolve versions: %v, %v", v, err)
		}
		return v
	}
	before := versions()
	visiblePage, err := svc.Page.GetBySlug(prefix)
	if err != nil || visiblePage.ProjectID == nil || *visiblePage.ProjectID != hidden.ID {
		t.Fatalf("published page lost its visible association: %v, %v", visiblePage, err)
	}
	if err := tx.Model(hidden).UpdateColumn("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	for key, value := range versions() {
		if value == before[key] {
			t.Errorf("project withdrawal did not refresh %s", key)
		}
	}
	if _, err := svc.Case.GetBySlug(prefix + "-1"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("case for hidden project should be unavailable: %v", err)
	}
	if c, err := svc.Case.GetBySlug(prefix + "-0"); err != nil || c.Project == nil || c.Project.ID != projects[0].ID ||
		c.Content != plain || c.UpdatedAt.IsZero() || c.CreatedAt.IsZero() || len(c.PhotoVariants) == 0 {
		t.Fatalf("missing published project in public case: %v, %v", c, err)
	}
	rows, total, err := repos.Case.FindAll(repository.CaseFilter{
		ProjectID: &projects[0].ID,
		Public:    true,
		Page:      1,
		PerPage:   1,
	})
	want := strings.Repeat("测", repository.CaseSummaryLength)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Content != want || rows[0].InvestmentAmount != "" ||
		rows[0].Project == nil || rows[0].Project.Name != projects[0].Name {
		t.Fatalf("incorrect case card projection: %+v, %v", rows, err)
	}
	for _, public := range []bool{false, true} {
		featured, err := repos.Case.FindByIDs([]uint64{rows[0].ID}, public)
		if err != nil || len(featured) != 1 || (public && featured[0].Content != want) || (!public && featured[0].Content != plain) {
			t.Fatalf("featured case public=%v: %+v, %v", public, featured, err)
		}
	}
	detail, err := svc.Project.GetBySlug(projects[0].Slug)
	if err != nil || len(detail.Cases) != 1 || detail.Cases[0].Summary != want || detail.Cases[0].InvestmentAmount != "5万" ||
		detail.Cases[0].ProcessingPeriod != "3个月" || len(detail.Cases[0].PhotoVariants) == 0 {
		t.Fatalf("incorrect project case card: %+v, %v", detail, err)
	}
	cards, _, err := svc.Case.ListPublic(dto.CaseListRequest{Name: prefix + "-3"})
	if err != nil || len(cards) != 1 || cards[0].Project != nil || cards[0].Summary != "A&B" {
		t.Fatalf("incorrect unassigned case summary: %+v, %v", cards, err)
	}

	for _, id := range []*uint64{nil, &hidden.ID} {
		var wantPublic, wantAdmin int64 = 2, 4
		if id != nil {
			wantPublic, wantAdmin = 0, 1
		}
		check := func(label string, n, want int64, err error) {
			t.Helper()
			if err != nil || n != want {
				t.Errorf("%s, project filter %v: got %d, want %d, err=%v", label, id != nil, n, want, err)
			}
		}
		cases := dto.CaseListRequest{
			ProjectID: id,
			Name:      prefix,
		}
		_, n, err := svc.Case.ListPublic(cases)
		check("cases", n, wantPublic, err)
		_, n, err = svc.Case.List(cases)
		check("admin cases", n, wantAdmin, err)
		faqs := dto.FAQListRequest{
			ProjectID: id,
			Search:    prefix,
		}
		_, n, err = svc.FAQ.ListPublic(faqs)
		check("faqs", n, wantPublic, err)
		_, n, err = svc.FAQ.List(faqs)
		check("admin faqs", n, wantAdmin, err)
		testimonials := dto.TestimonialListRequest{
			ProjectID: id,
			Nickname:  prefix,
		}
		_, n, err = svc.Testimonial.ListPublic(testimonials)
		check("testimonials", n, wantPublic, err)
		_, n, err = svc.Testimonial.List(testimonials)
		check("admin testimonials", n, wantAdmin, err)
	}
	options, err := svc.FAQ.ListProjects()
	if err != nil || slices.ContainsFunc(options, func(p dto.ProjectOption) bool { return p.ID == hidden.ID || p.ID == projects[2].ID }) {
		t.Fatalf("unexpected public FAQ projects: %v, %v", options, err)
	}
	results, err := svc.Search.Search(prefix)
	if err != nil || len(results.FAQs) != 2 || len(results.Pages) != 1 || results.Pages[0].ID != page.ID {
		t.Fatalf("unexpected public search results: %v, %v", results, err)
	}
	bodyHits, err := svc.Search.Search(prefix + "-body")
	if err != nil || len(bodyHits.Pages) != 1 || bodyHits.Pages[0].Slug != page.Slug {
		t.Fatalf("expected a card for an article matched by body: %v, %v", bodyHits, err)
	}
	publicPage, err := svc.Page.GetBySlug(prefix)
	if err != nil || publicPage.ProjectID != nil {
		t.Fatalf("public article should omit the hidden association: %v, %v", publicPage, err)
	}
	list, _, err := svc.Page.ListPublic()
	i := slices.IndexFunc(list, func(p dto.PageListItem) bool { return p.ID == page.ID })
	if err != nil || i < 0 || list[i].ProjectID != nil {
		t.Fatalf("expected published article without its hidden association, index=%d, err=%v", i, err)
	}
	adminPage, err := svc.Page.GetBySlugPreview(prefix)
	if err != nil || adminPage.ProjectID == nil || *adminPage.ProjectID != hidden.ID {
		t.Fatalf("admin preview lost its project ID: %v, %v", adminPage, err)
	}
}
