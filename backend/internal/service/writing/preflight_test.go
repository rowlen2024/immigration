package writing

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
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
		{"paragraphs", dto.WritingInput{}, "555-01", "2-3456"},
		{"title", dto.WritingInput{Subject: "555-012"}, "3456", ""},
		{"seo", dto.WritingInput{SEO: dto.WritingSEO{Title: "555", Description: "012"}}, "3456", ""},
		{"secret", dto.WritingInput{}, "sk-abc / de", "fghijk"},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.in.SEO.Body = test.a + "\n" + test.b
			w := writingWork{in: test.in}
			if w.safeMaterials() {
				t.Fatal("跨字段或跨段落风险未阻断")
			}
		})
	}
}

func TestWritingSafePromptWithReferences(t *testing.T) {
	blocks := []dto.WritingBlock{
		{
			ID:   "B1",
			Kind: "heading",
			Text: "类别 / 人数",
		},
		{
			ID:   "B2",
			Kind: "paragraph",
			Text: "学位 / 12500–13500 个",
		},
	}
	w := writingWork{
		in: dto.WritingInput{
			Subject: "学位",
			Mode:    "create",
			Scene:   "seo-news",
		},
		title:     "学位",
		candidate: blocks,
		projects: ai.CategoryPreview{
			Items: []seo.ProjectMaterial{{
				Ref:     "P1",
				Name:    "学位申请",
				Country: "香港",
			}},
		},
		scopes: []repository.WritingScope{{
			PolicyID: 12,
			Version:  2,
			Scope: policy.Scope{
				Program: "学位申请",
			},
		}},
		proofs: []writingProof{{check: policy.Check{
			ID: "K12V2", Version: 2, Conclusion: "学位数量请查公告。",
			Sources: []policy.Source{{URL: "https://example.org/notice", Authority: "招生部门", Quote: "请查公告。"}},
		}}},
	}
	seoIn := w.seoInput()
	if seoIn.Body != blocks[0].Text+"\n"+blocks[1].Text {
		t.Fatal("生成稿须按原顺序送入 SEO")
	}
	_, suggestion := seo.Prompt(seoIn, w.in.Scene, seo.Rules{}, seo.Rules{})
	for _, stage := range []string{"plan", "review", "recheck", "seo"} {
		user := suggestion
		if stage != "seo" {
			_, user = w.prompt(Step{Stage: stage}, seo.Rules{}, seo.Rules{})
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
	svc := New(writingTestDependencies(&adoptionStore{}))
	w := writingWork{
		in: dto.WritingInput{
			Subject: "材料整理",
			Mode:    "create",
		},
		title: "材料整理",
		candidate: []dto.WritingBlock{{
			ID:   "B1",
			Kind: "paragraph",
			Text: "检查资料。",
		}},
		issues: []string{"查询 555-012-3456"},
	}
	if !w.safeMaterials() {
		t.Fatal("安全原文不应误拦")
	}
	if result, err := svc.writeOnce(t.Context(), &w, Step{Stage: "review"}, ai.Run{}); err != ai.ErrBlocked || result != Failed {
		t.Fatal("补入前序问题后必须复查外发文字", result, err)
	}
	w.in.SEO.Description = "查询 555-012-3456"
	if result, err := svc.writeOnce(t.Context(), &w, Step{Stage: "seo"}, ai.Run{}); err != ai.ErrBlocked || result != Failed {
		t.Fatal("SEO 建议也必须经过末检", result, err)
	}
}

// TestWritingSEOFullBody 验证独立建议只调用一次 SEO，正文原样送达，类目的项目限制只反映项目范围。
func TestWritingSEOFullBody(t *testing.T) {
	body := "适用范围。\n" + strings.Repeat("申请人须携带身份证明。", 420) + "\n咨询服务介绍。\n仅限本年度获批的申请人。"
	for _, scene := range []string{"seo-news", "seo-category"} {
		t.Run(scene, func(t *testing.T) {
			ctx := t.Context()
			in := dto.WritingInput{
				ClientRequestID: uuid.NewString(),
				Mode:            "seo",
				Scene:           scene,
				Subject:         "申请材料说明",
				Budget:          1,
				SEO: dto.WritingSEO{
					Body: body,
				},
			}
			deps := writingTestDependencies(&adoptionStore{})
			deps.Permissions = func(uint64) ([]string, error) {
				return []string{"ai:seo", "pages:write", "projects:write", "projects:read"}, nil
			}
			if scene == "seo-category" {
				in.CategoryID = 3
				in.ContextRevision = "项目版本"
				deps.Category = func(context.Context, uint64, uint64) (ai.CategoryPreview, error) {
					return ai.CategoryPreview{
						Revision: in.ContextRevision,
						Partial:  true,
					}, nil
				}
			}
			deps.Models.Generate = func(_ context.Context, run ai.Run) (seo.Result, error) {
				run.Reserved()
				if run.Input.Body != body || run.Input.Extra.Partial != (scene == "seo-category") || run.Skill.SkillKey != "writing-seo" {
					t.Fatal("正文、项目范围或技能与本次任务不符")
				}
				return seo.Result{Status: "keep"}, nil
			}
			svc := New(deps)
			task, err := svc.StartWriting(ctx, 3, in)
			if err != nil {
				t.Fatal(err)
			}
			task, err = svc.StepWriting(ctx, 3, task.TaskID, 1, "continue", 0)
			if err != nil || task.State != "done" || task.SEO == nil || task.BodyApproved || task.Calls != 1 {
				t.Fatalf("SEO 任务结果不符 %+v %v", task, err)
			}
		})
	}
}

// TestWritingCreateFromBlankPage 验证主题创作不接受已有页面或已编辑的正文。
func TestWritingCreateFromBlankPage(t *testing.T) {
	svc := New(writingTestDependencies(&adoptionStore{}))
	in := dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            "create",
		Scene:           "seo-page",
		Subject:         "申请材料说明",
		Budget:          6,
		PageID:          1,
		BaseRevision:    "原页面版本",
	}
	if _, err := svc.StartWriting(t.Context(), 3, in); err != ai.ErrBadRequest {
		t.Fatalf("创作接受了已有页面，错误值为 %v", err)
	}
	in.PageID, in.BaseRevision = 0, ""
	in.SEO.Body = "已有内容"
	if _, err := svc.StartWriting(t.Context(), 3, in); err != ai.ErrBadRequest {
		t.Fatalf("创作接受了原稿，错误值为 %v", err)
	}
}
