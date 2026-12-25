package policy

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/servicetest"
)

func TestReviewMetricsRange(t *testing.T) {
	for _, span := range [][2]string{{"", ""}, {"2027-01-01", "2026-01-01"}, {"2026-02-29", "2026-03-01"}, {"2025-12-31", "2027-01-01"}} {
		if _, err := (&Service{}).ReviewMetrics(t.Context(), span[0], span[1]); err != ai.ErrBadRequest {
			t.Fatal(span, err)
		}
	}
}

func TestReviewMetricsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	svc := New(repo.Policies)
	p := model.Page{Title: "跨日", Slug: "workbench-metrics", Status: "published", PageType: "news"}
	if err := tx.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	day := time.Date(2032, 2, 28, 16, 0, 0, 0, time.UTC)
	add := func(offset time.Duration, action, result string) {
		t.Helper()
		err := repo.Policies.AddReviewEvent(model.ArticleReviewEvent{PageID: p.ID, ActorID: 3, Action: action, Result: result, CreatedAt: day.Add(offset).UnixMilli()})
		if err != nil {
			t.Fatal(err)
		}
	}
	add(-time.Millisecond, "candidate", "evidence")
	add(0, "original", "revise")
	add(time.Minute, "adopt", "approved")
	add(time.Hour, "seo", "approved")
	add(24*time.Hour, "candidate", "evidence")
	got, err := svc.ReviewMetrics(t.Context(), "2032-02-28", "2032-02-29")
	want := dto.ReviewCounts{Attempts: 3, Articles: 1, Approved: 1, Evidence: 1, Revise: 1, SEO: 1}
	if err != nil || got.Total != want || len(got.Days) != 2 || got.Days[0].Date != "2032-02-29" || got.Days[0].Attempts != 2 || got.Days[0].SEO != 1 || got.Days[1].Evidence != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if err := tx.Model(&p).Update("status", "draft").Error; err != nil {
		t.Fatal(err)
	}
	got, err = svc.ReviewMetrics(t.Context(), "2032-02-28", "2032-02-29")
	if err != nil || got.Total != (dto.ReviewCounts{}) || len(got.Days) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}
