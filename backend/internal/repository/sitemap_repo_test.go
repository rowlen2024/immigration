package repository

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
)

func TestSitemapResourcesSQL(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := newRepository(db)
	for _, tc := range []struct {
		table string
		load  func() ([]model.SitemapResource, error)
	}{
		{"projects", repo.Project.SitemapResources},
		{"pages", repo.Page.SitemapResources},
		{"cases", repo.Case.SitemapResources},
	} {
		recorder.statements = nil
		rows, err := tc.load()
		if err != nil || rows == nil || len(recorder.statements) != 1 {
			t.Fatalf("%s: expected one query and non-nil list, got %v, %v", tc.table, recorder.statements, err)
		}
		sql := lastSQL(t, recorder)
		if !strings.HasPrefix(sql, "select slug,updated_at,created_at from "+tc.table+" ") ||
			!strings.Contains(sql, tc.table+".deleted_at is null") ||
			!strings.HasSuffix(sql, "order by is_pinned desc, sort_order asc, id desc") {
			t.Errorf("unexpected sitemap query: %s", sql)
		}
	}
}
