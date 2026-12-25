package writing

import (
	"context"
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

func TestPendingReviewScope(t *testing.T) {
	page := model.Page{ID: 7, Title: "安排", PageType: "default", Content: "<p>原稿</p>"}
	locked := page
	var transactions int
	var events []model.ArticleReviewEvent
	svc := New(Dependencies{
		Transaction: func(ctx context.Context, save func(SaveTx) error) error {
			transactions++
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("记录待核历史必须限定等待时间")
			}
			return save(SaveTx{
				LockPage: func(id uint64) (model.Page, error) {
					if id != page.ID {
						t.Fatal("文章编号不符", id)
					}
					return locked, nil
				},
				AddReviewEvent: func(event model.ArticleReviewEvent) error {
					events = append(events, event)
					return nil
				},
			})
		},
	})
	work := writingWork{
		in:       dto.WritingInput{PageID: page.ID, BaseRevision: snapshot.Page(page), Mode: "review", Scene: "seo-page"},
		title:    "候选稿，不能写入历史",
		coverage: &dto.WritingCoverage{Status: "missing_evidence", Total: 1, Assessed: 1},
		checks:   []dto.WritingCheck{{Status: "context", Reason: "单句无需核实，整篇缺少依据"}},
	}
	expires := time.Now().Add(time.Minute)
	record := func(w writingWork, want error) {
		t.Helper()
		if err := svc.recordPendingReview(t.Context(), 3, &w, expires); err != want {
			t.Fatalf("记录待核结果 %v，预期 %v", err, want)
		}
	}
	fresh := work
	fresh.in.PageID = 0
	record(fresh, nil)
	seo := work
	seo.in.Mode = "seo"
	record(seo, nil)
	for _, coverage := range []*dto.WritingCoverage{
		nil, {Status: "incomplete", Total: 1, Assessed: 1},
		{Status: "missing_evidence", Total: 2, Assessed: 1},
		{Status: "missing_evidence", Total: 2, Assessed: 2},
	} {
		partial := work
		partial.coverage = coverage
		record(partial, nil)
	}
	if transactions != 0 {
		t.Fatal("无已保存文章、仅 SEO 或覆盖不全不应进入事务")
	}
	locked.SortOrder++
	record(work, ai.ErrConflict)
	locked = page
	fakeOriginal := work
	fakeOriginal.fromDatabase = true
	record(fakeOriginal, ai.ErrConflict)
	expires = time.Now().Add(-time.Second)
	record(work, ai.ErrConflict)
	expires = time.Now().Add(time.Minute)
	record(work, nil)
	want := model.ArticleReviewEvent{
		PageID: page.ID, ActorID: 3, Action: "candidate", Result: "evidence",
		Digest: fmt.Sprintf("%x", page.ReviewDigest()), Total: 1, Assessed: 1,
	}
	if len(events) != 1 || events[0] != want {
		t.Fatalf("只能保存当前锁定稿件的摘要及计数 %+v", events)
	}
}
