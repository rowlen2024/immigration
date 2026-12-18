package service

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
)

func TestPublicProjectAssociationsMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	svc := New(repos, &config.Config{})
	prefix := fmt.Sprintf("assoc-%d", time.Now().UnixNano())
	projects := []model.Project{
		{Name: "已发布", Slug: prefix + "-visible"},
		{Name: "未发布", Slug: prefix + "-hidden"},
		{Name: "已删除", Slug: prefix + "-deleted"},
	}
	if err := tx.Create(&projects).Error; err != nil {
		t.Fatal(err)
	}
	hidden := &projects[1]
	for i, id := range []*uint64{&projects[0].ID, &hidden.ID, &projects[2].ID, nil} {
		name := fmt.Sprintf("%s-%d", prefix, i)
		for _, row := range []any{
			&model.Case{Name: name, ProjectID: id, Slug: name},
			&model.FAQ{Question: name, Answer: "回答", ProjectID: id, IsGlobal: id == nil},
			&model.Testimonial{Nickname: name, ProjectID: id},
		} {
			if err := tx.Create(row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	page := model.Page{Title: prefix, Slug: prefix, ProjectID: &hidden.ID, Status: "published", PageType: "news"}
	if err := tx.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.Page{Title: prefix, Slug: prefix + "-draft", Status: "draft"}).Error; err != nil {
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
	if c, err := svc.Case.GetBySlug(prefix + "-0"); err != nil || c.Project == nil || c.Project.ID != projects[0].ID {
		t.Fatalf("missing published project in public case: %v, %v", c, err)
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
		cases := dto.CaseListRequest{ProjectID: id, Name: prefix}
		_, n, err := svc.Case.ListPublic(cases)
		check("cases", n, wantPublic, err)
		_, n, err = svc.Case.List(cases)
		check("admin cases", n, wantAdmin, err)
		faqs := dto.FAQListRequest{ProjectID: id, Search: prefix}
		_, n, err = svc.FAQ.ListPublic(faqs)
		check("faqs", n, wantPublic, err)
		_, n, err = svc.FAQ.List(faqs)
		check("admin faqs", n, wantAdmin, err)
		testimonials := dto.TestimonialListRequest{ProjectID: id, Nickname: prefix}
		_, n, err = svc.Testimonial.ListPublic(testimonials)
		check("testimonials", n, wantPublic, err)
		_, n, err = svc.Testimonial.List(testimonials)
		check("admin testimonials", n, wantAdmin, err)
	}
	options, err := svc.FAQ.ListProjects()
	if err != nil || slices.ContainsFunc(options, func(p dto.FAQProjectInfo) bool { return p.ID == hidden.ID || p.ID == projects[2].ID }) {
		t.Fatalf("unexpected public FAQ projects: %v, %v", options, err)
	}
	results, err := svc.Search.Search(prefix)
	if err != nil || len(results.FAQs) != 2 || len(results.Pages) != 1 || results.Pages[0].ProjectID != nil {
		t.Fatalf("unexpected public search results: %v, %v", results, err)
	}
	publicPage, err := svc.Page.GetBySlug(prefix)
	if err != nil || publicPage.ProjectID != nil {
		t.Fatalf("public article should omit the hidden association: %v, %v", publicPage, err)
	}
	list, _, err := svc.Page.ListPublic()
	i := slices.IndexFunc(list, func(p model.Page) bool { return p.ID == page.ID })
	if err != nil || i < 0 || list[i].ProjectID != nil {
		t.Fatalf("expected published article without its hidden association, index=%d, err=%v", i, err)
	}
	adminPage, err := svc.Page.GetBySlugPreview(prefix)
	if err != nil || adminPage.ProjectID == nil || *adminPage.ProjectID != hidden.ID {
		t.Fatalf("admin preview lost its project ID: %v, %v", adminPage, err)
	}
}
