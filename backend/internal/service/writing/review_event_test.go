package writing

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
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
	locked.ID++
	record(work, ai.ErrConflict)
	locked = page
	expires = time.Now().Add(-time.Second)
	record(work, ai.ErrConflict)
	expires = time.Now().Add(time.Minute)
	record(work, nil)
	want := model.ArticleReviewEvent{
		PageID: page.ID, ActorID: 3, Action: "candidate", Result: "evidence",
		Digest: fmt.Sprintf("%x", page.ReviewDigest()), Total: 1, Assessed: 1,
	}
	if len(events) != 1 || events[0].Detail == nil || *events[0].Detail != `{"checks":[]}` {
		t.Fatalf("待核记录不应保存候选标题或非政策位置 %+v", events)
	}
	events[0].Detail = nil
	if events[0] != want {
		t.Fatalf("应绑定当前锁定稿件的摘要及计数 %+v", events)
	}
}

func TestReviewHistoryDetail(t *testing.T) {
	w := writingWork{
		in:       dto.WritingInput{Brief: "内部写作意见", References: "用户自备资料"},
		feedback: &reviewFeedback{requiresProjects: true},
		proofs:   []writingProof{{check: policy.Check{ID: "K1V3", Version: 3, Title: "官方标准"}}},
		gaps:     []string{"尚缺适用期"},
		issues:   []string{"尚缺适用期", "联系 editor@example.com 说明"},
		checks: []dto.WritingCheck{
			{Ref: "H1", Status: "context", Quote: "原稿标题"},
			{Ref: "B1.S1", Status: "unverified", Quote: "申请人须年满十八岁。", Reason: "缺少最低年龄的官方规定", EvidenceIDs: []string{"K1V3"}},
			{Ref: "B2.S1", Status: "supported", Quote: strings.Repeat("原", 130), Reason: "在适用期内", EvidenceIDs: []string{"K1V3", "未验证"}},
			{Ref: "B3.S1", Status: "unverified", Quote: strings.Repeat("隐", 125) + "13812345678", Reason: "请阅读 https://example.net"},
		},
	}
	got := w.historyDetail()
	if !got.RequiresProjects || len(got.Issues) != 2 || got.Issues[0] != "尚缺适用期" || len(got.Checks) != 3 || len(got.Evidence) != 1 {
		t.Fatal("遗漏了整篇问题、项目权限或政策", got)
	}
	if c := got.Checks[0]; c.Ref != "B1.S1" || c.Quote != w.checks[1].Quote || c.Reason != w.checks[1].Reason || len(c.EvidenceIDs) != 0 {
		t.Fatal("待核位置、引文、理由错误或误标支持依据", c)
	}
	if c := got.Checks[1]; c.Quote != strings.Repeat("原", 120)+"…" || !slices.Equal(c.EvidenceIDs, []string{"K1V3"}) {
		t.Fatal("过长引文或未经核对的编号", c)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"内部写作意见", "用户自备资料", "原稿标题", "editor@", "138123", "example.net", "未验证", "隐隐"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatal("明细不应包含", forbidden)
		}
	}
}
