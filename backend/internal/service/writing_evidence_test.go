package service

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/writing"
)

// 真实发布与撤回事务，只验证本地检索、证明及采用前重查，不调用模型。
func TestWritingEvidenceMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repo := repository.New(tx).Policies
	svc := NewPolicyService(repo)
	rule := examplePolicy()
	rule.Program = "青岚人才计划"
	rule.Conditions = "保证人持有效签证"
	rule.Exceptions = "事先取得许可者除外"
	rule.Conclusion = "青岚人才计划规定，保证人持有效签证时，受养人不得受雇，事先取得许可者除外。"
	rule.Sources[0].Quote = rule.Conclusion
	const uid = uint64(7)
	row, err := svc.Create(ctx, uid, dto.PolicyCreate{Key: "proof-" + uuid.NewString(), Draft: &rule})
	if err != nil {
		t.Fatal(err)
	}
	w := writingWork{in: dto.WritingInput{Subject: "香港青岚人才计划受养人就业要求", PartCount: 1, Scene: "seo-page"}}
	edit := func(action string, target uint64) {
		t.Helper()
		var err error
		row, err = svc.Edit(ctx, uid, row.ID, action, dto.PolicyEdit{BaseVersion: row.BaseVersion, DraftRevision: row.DraftRevision, Reviewed: true, Reason: "隔离测试", TargetVersion: target})
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	scopes := func(want int) []repository.WritingScope {
		t.Helper()
		err := w.loadWritingHints(repo)
		var rows []repository.WritingScope
		for _, r := range w.scopes {
			if r.PolicyID == row.ID {
				rows = append(rows, r)
			}
		}
		if err != nil || len(rows) != want {
			t.Fatalf("scopes %+v: %v", rows, err)
		}
		return rows
	}
	scopes(0)
	edit("submit", 0)
	scopes(0)
	edit("publish", 0)
	known := scopes(1)
	if known[0].PolicyID != row.ID || known[0].Scope != rule.Scope {
		t.Fatalf("wrong scope: %+v", known)
	}
	refs := []writingReference{{Key: row.ID}}
	proofs, gaps, err := resolveWritingProofs(repo, refs, known, w.article())
	if err != nil || len(gaps) != 0 || len(proofs) != 1 || proofs[0].check.ID != fmt.Sprintf("K%dV1", row.ID) || proofs[0].check.Conclusion != rule.Conclusion {
		t.Fatalf("published evidence %+v %v %v", proofs, gaps, err)
	}
	w.scopes, w.title = known, w.in.Subject
	w.candidate = [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: rule.Conclusion}}}
	if err := w.supplementProofs(repo); err != nil || len(w.proofs) != 1 {
		t.Fatalf("起稿后未再次核对新增主张 %+v %v", w.proofs, err)
	}
	if err := w.revalidate(repo); err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`{"checks":[{"ref":"H1","text":%q,"verdict":"context","evidence_ids":[],"reason":"标题列出主题"},{"ref":"B1.S1","text":%q,"verdict":"supported","evidence_ids":[%q],"reason":"范围和原文吻合"}],"issues":[]}`, w.title, rule.Conclusion, proofs[0].check.ID)
	result, err := w.parseReview(writing.Step{
		Stage: "review",
		Part:  1,
	}, raw)
	if err != nil || result != writing.OK || w.coverage.Status != "supported" {
		t.Fatalf("review: %d %+v %v", result, w.coverage, err)
	}
	page := model.Page{ID: 10, PageType: "default", Title: w.title, Content: rule.Conclusion}
	links := w.pageRefs(&page)
	if len(links) != 1 || links[0].PolicyID != row.ID || links[0].Version != 1 || links[0].Quote == "" {
		t.Fatalf("wrong citation: %+v", links)
	}
	impact := func(want string) {
		t.Helper()
		versions, err := repo.ImpactVersions([]uint64{row.ID})
		if err != nil {
			t.Fatal(err)
		}
		items := classifyPolicyPages(repository.PolicyReviewsQuery{Today: policyDay(row.Current.PublishedAt)}, []model.Page{page}, links, versions)
		if len(items) != 1 || items[0].Status != want {
			t.Fatalf("impact: %+v want %s", items, want)
		}
	}
	impact(writingUnchanged)
	edit("withdraw", 1)
	impact(writingReview)
	scopes(0)
	if err := w.revalidate(repo); err != aiConflict {
		t.Fatalf("withdrawn receipt: %v", err)
	}
	proofs, gaps, err = resolveWritingProofs(repo, refs, known, w.article())
	if err != nil || len(gaps) == 0 || len(proofs) != 0 {
		t.Fatalf("withdrawn evidence %+v %v %v", proofs, gaps, err)
	}
}
