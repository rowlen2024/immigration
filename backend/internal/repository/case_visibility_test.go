package repository

import (
	"strings"
	"testing"
)

func TestProjectVisibilityBeforeCountAndPagination(t *testing.T) {
	db, recorder := newDryRunDB(t)
	id := uint64(42)
	for _, tc := range []struct {
		name string
		list func(bool) error
	}{
		{"cases", func(public bool) error {
			_, _, err := (&CaseRepo{db: db}).FindAll(CaseFilter{Public: public, ProjectID: &id, Page: 2, PerPage: 3})
			return err
		}},
		{"testimonials", func(public bool) error {
			_, _, err := (&TestimonialRepo{db: db}).FindAll(TestimonialFilter{Public: public, ProjectID: &id, Page: 2, PerPage: 3})
			return err
		}},
		{"faqs", func(public bool) error {
			_, _, err := (&FAQRepo{db: db}).FindAll(FAQQueryParams{Public: public, ProjectID: &id, Search: "visa", Page: 2, PerPage: 3})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, public := range []bool{true, false} {
				recorder.statements = nil
				if err := tc.list(public); err != nil {
					t.Fatal(err)
				}
				if len(recorder.statements) != 2 || !strings.Contains(lastSQL(t, recorder), "limit 3 offset 3") {
					t.Fatalf("expected count and paginated selection, got %v", recorder.statements)
				}
				for _, statement := range recorder.statements {
					sql := normalizeSQL(statement)
					if strings.Contains(sql, "status = 1") != public || !strings.Contains(sql, "project_id = 42") {
						t.Errorf("public=%v, incorrect visibility: %s", public, sql)
					}
					if public && !strings.Contains(sql, "project_id is null") {
						t.Errorf("unassigned rows must remain visible: %s", sql)
					}
				}
			}
		})
	}
}

func TestPublicProjectAssociationsOnDirectReads(t *testing.T) {
	db, recorder := newDryRunDB(t)
	_, err := (&CaseRepo{db: db}).FindBySlug("sample")
	if err != nil || !strings.Contains(lastSQL(t, recorder), "status = 1") {
		t.Fatalf("case lookup: %v %v", recorder.statements, err)
	}
	_, err = (&FAQRepo{db: db}).Search("visa")
	sql := lastSQL(t, recorder)
	if err != nil || !strings.Contains(sql, "status = 1") || strings.Contains(sql, "select *") ||
		!strings.Contains(sql, "answer like") || strings.Contains(sql, "created_at") {
		t.Fatalf("FAQ search: %v %v", recorder.statements, err)
	}
	_, err = (&FAQRepo{db: db}).FindDistinctProjects()
	if err != nil || !strings.Contains(lastSQL(t, recorder), "projects.status = 1") {
		t.Fatalf("FAQ projects: %v %v", recorder.statements, err)
	}
	_, err = (&PageRepo{db: db}).Search("visa")
	sql = lastSQL(t, recorder)
	projection, _, _ := strings.Cut(sql, " from ")
	if err != nil || !strings.Contains(sql, "pages.status = 'published'") || !strings.Contains(sql, "content like") ||
		strings.Contains(projection, "content") || strings.Contains(projection, "*") || strings.Contains(sql, "project_id") {
		t.Fatalf("page search: %s %v", sql, err)
	}
}
