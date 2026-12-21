package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func guidedTable() FactRequest {
	in := factSample("两项计划如何比较", "项目 / 高才通 / 优才", "续签期限 / 一般三年 / 一般三年", "续签期限 / 通常3年 / 通常3+2年")
	for i := range in.Blocks {
		in.Blocks[i].Kind = "table_row"
	}
	mode := policy.Guided
	in.ReviewMode = &mode
	in.TableLayouts = []policy.TableLayout{{HeaderBlockID: "B1", RowBlockIDs: []string{"B2", "B3"}, Columns: 3}}
	return in
}

func TestGuidedTableColumns(t *testing.T) {
	in := guidedTable()
	proof, err := locateFacts(in, "2026-12-20")
	if err != nil || len(proof.anchors) != 4 || proof.overflow != "" {
		t.Fatalf("%+v %v", proof, err)
	}
	excerpt := factExcerpt(in.BodyInput)
	end := 0
	for i, a := range proof.anchors {
		if a.start < end || a.cell == nil || a.cell.HeaderBlockID != "B1" || a.cell.Column != 2+i%2 ||
			a.query.scope.Program != []string{"高才通", "优才"}[i%2] || a.query.scope.Topic != "续签期限" ||
			excerpt[a.start:a.end] != []string{"一般三年", "一般三年", "通常3年", "通常3+2年"}[i] {
			t.Errorf("wrong table binding: %+v", a)
		}
		end = a.end
	}
	for _, change := range []func(*FactRequest){
		func(in *FactRequest) { in.TableLayouts[0].Columns = 2 },
		func(in *FactRequest) { in.TableLayouts[0].RowBlockIDs = []string{"B3"} },
		func(in *FactRequest) { in.TableLayouts[0].RowBlockIDs = []string{"B2", "B2"} },
		func(in *FactRequest) { in.TableLayouts[0].RowBlockIDs = nil },
		func(in *FactRequest) { in.Blocks[1].Kind = "paragraph" },
		func(in *FactRequest) { in.Blocks[1].Text = "续签期限 /  / 三年" },
		func(in *FactRequest) { in.Blocks[2].Text = "续签期限 / 3年 / 2年 / 5年" },
		func(in *FactRequest) { in.TableLayouts = append(in.TableLayouts, in.TableLayouts[0]) },
	} {
		in := guidedTable()
		change(&in)
		_, err := locateFacts(in, "2026-12-20")
		aiRequireCode(t, err, 422)
	}
	for _, change := range []func(*FactRequest){
		func(in *FactRequest) { in.TableLayouts = nil },
		func(in *FactRequest) { in.Blocks[0].Text = "项目 / 高才通 / 高才通" },
		func(in *FactRequest) { in.Blocks[0].Text = "项目 / 专才有保证 / 高才通" },
		func(in *FactRequest) { in.Blocks[1].Text = "续签期限 / 优才三年 / 高才通三年" },
		func(in *FactRequest) { in.Blocks[1].Text = "续签期限 / 加拿大三年 / 两年" },
	} {
		in := guidedTable()
		change(&in)
		p, err := locateFacts(in, "2026-12-20")
		if err != nil || !slices.Contains(p.reasons, "ambiguous_table") || !strings.Contains(p.overflow, "B2") {
			t.Fatalf("ambiguous layout: %+v %v", p, err)
		}
		for _, a := range p.anchors {
			if a.block == "B2" && (a.cell != nil || a.query.missing == "") {
				t.Fatal("guessed column", a)
			}
		}
	}
}

func TestGuidedTableMatchMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	svc := NewPolicyService(repository.New(tx).Policies)
	in := guidedTable()
	m, err := svc.MatchFacts(t.Context(), 67006, in)
	if err != nil || !m.Complete || len(m.Facts) != 4 || m.Coverage.FactCount != 4 {
		t.Fatalf("table preview: %+v %v", m, err)
	}
	for i, f := range m.Facts {
		if f.TableCell == nil || f.TableCell.Column != 2+i%2 || f.TableCell.HeaderBlockID != "B1" || f.Quote == "" || f.ContextKind == "" {
			t.Fatal("unexpected column", f)
		}
	}
	in.FactRevision = m.FactRevision
	m.Facts[0].TableCell.Column = 3
	checked, err := svc.MatchFacts(t.Context(), 67006, in)
	if err != nil || checked.Facts[0].TableCell.Column != 2 {
		t.Fatal("response aliased the cached evidence", err)
	}
	in.Blocks[0].Text = "项目 / 优才 / 高才通"
	_, err = svc.MatchFacts(t.Context(), 67006, in)
	aiRequireCode(t, err, 409)
	in = guidedTable()
	in.FactRevision = m.FactRevision
	in.TableLayouts[0].RowBlockIDs = []string{"B2"}
	_, err = svc.MatchFacts(t.Context(), 67006, in)
	aiRequireCode(t, err, 409)
}

func TestGuidedPreviewBoundToMode(t *testing.T) {
	ctx := t.Context()
	svc := NewPolicyService(nil)
	in := factSample("随身物品", "保留清单。")
	mode := policy.Guided
	in.ReviewMode = &mode
	m, err := svc.MatchFacts(ctx, 10, in)
	if err != nil || m.ReviewMode != mode || m.Coverage == nil || m.Coverage.Reasons == nil || m.Coverage.OmittedBlockIDs == nil ||
		m.Coverage.BlockCount != 1 || m.Coverage.FactCount != 0 || !m.Complete {
		t.Fatal(m, err)
	}
	in.FactRevision = m.FactRevision
	if _, err = svc.MatchFacts(ctx, 10, in); err != nil {
		t.Fatal(err)
	}
	_, err = svc.MatchFacts(ctx, 11, in)
	aiRequireCode(t, err, 409)
	legacy := in
	legacy.ReviewMode = nil
	_, err = svc.MatchFacts(ctx, 10, legacy)
	aiRequireCode(t, err, 409)
	legacy.FactRevision = ""
	old, err := svc.MatchFacts(ctx, 10, legacy)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(old)
	if strings.Contains(string(raw), "coverage") || strings.Contains(string(raw), "review_mode") {
		t.Fatal("legacy changed")
	}
	in.FactRevision = old.FactRevision
	_, err = svc.MatchFacts(ctx, 10, in)
	aiRequireCode(t, err, 409)
}

func TestGuidedCoverageAndLayoutProof(t *testing.T) {
	ctx := t.Context()
	svc := NewPolicyService(nil)
	in := guidedTable()
	in.Blocks[0].Text = "指标 / 优才 / 优才"
	m, err := svc.MatchFacts(ctx, 10, in)
	if err != nil || m.Complete || len(m.Facts) == 0 || m.Coverage == nil || !slices.Equal(m.Coverage.Reasons, []string{"ambiguous_table"}) || len(m.Coverage.OmittedBlockIDs) != 3 {
		t.Fatal(m, err)
	}
	for _, f := range m.Facts {
		if f.Status != "needs_input" || f.ContextKind == "" || f.TableCell != nil {
			t.Fatal(f)
		}
	}
	in.FactRevision = m.FactRevision
	again, err := svc.MatchFacts(ctx, 10, in)
	if err != nil || again.Complete || again.Coverage == nil || !slices.Equal(again.Coverage.Reasons, m.Coverage.Reasons) {
		t.Fatal(again, err)
	}
	in.TableLayouts = nil
	_, err = svc.MatchFacts(ctx, 10, in)
	aiRequireCode(t, err, 409)
	in = factSample("新 CIES", strings.Repeat("指定账户。", 25))
	mode := policy.Guided
	in.ReviewMode = &mode
	m, err = svc.MatchFacts(ctx, 10, in)
	if err != nil || m.Complete || m.Coverage.FactCount != 24 || !slices.Equal(m.Coverage.Reasons, []string{"position_limit"}) || !slices.Equal(m.Coverage.OmittedBlockIDs, []string{"B1"}) {
		t.Fatal(m.Coverage, err)
	}
}
