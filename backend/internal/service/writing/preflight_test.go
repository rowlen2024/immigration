package writing

import (
	"context"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

func TestWritingMaterialsAcrossBoundaries(t *testing.T) {
	for _, test := range []struct {
		name string
		in   dto.WritingInput
		a, b string
	}{
		{"table", dto.WritingInput{}, "555 / 012 / 3456", ""},
		{"columns", dto.WritingInput{}, "555 ｜ 012", "3456"},
		{"batches", dto.WritingInput{}, "555-01", "2-3456"},
		{"reader", dto.WritingInput{Reader: "555", References: "012"}, "3456", ""},
		{"readerWithSEO", dto.WritingInput{Reader: "555-012", SEO: dto.WritingSEO{Title: "摘要"}}, "3456", ""},
		{"title", dto.WritingInput{Subject: "555-012"}, "3456", ""},
		{"seo", dto.WritingInput{SEO: dto.WritingSEO{Title: "555", Description: "012"}}, "3456", ""},
		{"secret", dto.WritingInput{}, "sk-abc / de", "fghijk"},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := writingWork{in: test.in, original: [][]dto.WritingBlock{
				{{ID: "B1", Kind: "table_row", Text: test.a, ReadOnly: true, TableHeader: "B1"}},
				{{ID: "B2", Kind: "paragraph", Text: test.b}},
			}}
			if w.safeMaterials() {
				t.Fatal("跨字段、跨块或跨批风险未阻断")
			}
		})
	}
}

func TestWritingSafePromptWithReferences(t *testing.T) {
	blocks := []dto.WritingBlock{
		{ID: "B1", Kind: "table_row", ReadOnly: true, TableHeader: "B1", Text: "类别 / 人数"},
		{ID: "B2", Kind: "table_row", ReadOnly: true, TableHeader: "B1", Text: "学位 / 12500–13500 个"},
	}
	w := writingWork{
		in: dto.WritingInput{Subject: "学位", Mode: "review", Scene: "seo-news", PartCount: 1}, title: "学位",
		original: [][]dto.WritingBlock{blocks}, candidate: [][]dto.WritingBlock{blocks},
		projects: ai.CategoryPreview{Items: []seo.ProjectMaterial{{Ref: "P1", Name: "学位申请", Country: "香港"}}},
		scopes:   []repository.WritingScope{{PolicyID: 12, Version: 2, Scope: policy.Scope{Program: "学位申请"}}},
		proofs: []writingProof{{check: policy.Check{
			ID: "K12V2", Version: 2, Conclusion: "学位数量请查公告。",
			Sources: []policy.Source{{URL: "https://example.org/notice", Authority: "招生部门", Quote: "请查公告。"}},
		}}},
	}
	_, suggestion := seo.Prompt(w.seoInput(), w.in.Scene, seo.Rules{}, seo.Rules{})
	for _, stage := range []string{"plan", "review", "recheck", "seo"} {
		user := suggestion
		if stage != "seo" {
			_, user = w.prompt(Step{Stage: stage, Part: 1}, seo.Rules{}, seo.Rules{})
		}
		if !ai.SafePrompt(user) || strings.Contains(user, "example.org") || !strings.Contains(user, "学位申请") ||
			stage != "plan" && !strings.Contains(user, "K12V2") {
			t.Errorf("%s 材料装配或安全边界错误", stage)
		}
	}
	if !ai.SafePrompt(`{"stage":"review","batch":"0000012345678987"}`) ||
		ai.SafePrompt(`{"stage":"review","batch":"555-012-3456"}`) ||
		ai.SafePrompt(`{"units":[{"text":"\u0035\u0035\u0035 / 012 / 3456"}]}`) ||
		ai.SafePrompt(`{"evidence":[{"quote":"https://example.org/notice"}]}`) {
		t.Error("须检查消息内所有文字和解码后的联系方式，跳过服务端批次摘要")
	}
}

func TestWritingFinalGuardBeforeModel(t *testing.T) {
	// 模型及计量服务均未注入。进入这些依赖即失败。
	svc := New(Dependencies{Policies: func(context.Context) Policies { return nil }})
	w := writingWork{
		in:        dto.WritingInput{Subject: "材料整理", Mode: "review", PartCount: 1},
		title:     "材料整理",
		candidate: [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: "检查资料。"}}},
		issues:    []string{"查询 555-012-3456"},
	}
	if !w.safeMaterials() {
		t.Fatal("安全原文不应误拦")
	}
	if result, err := svc.writeOnce(t.Context(), &w, Step{Stage: "review", Part: 1}, ai.Run{}); err != ai.ErrBlocked || result != Failed {
		t.Fatal("补入前序问题后必须复查外发文字", result, err)
	}
	w.in.SEO.Description = "查询 555-012-3456"
	if result, err := svc.writeOnce(t.Context(), &w, Step{Stage: "seo"}, ai.Run{}); err != ai.ErrBlocked || result != Failed {
		t.Fatal("SEO 建议也必须经过末检", result, err)
	}
}
