package writing

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

// TestWritingMaterialsAcrossBoundaries 验证任务入口拦截跨字段、跨段落和跨单元格拼接的信息。
func TestWritingMaterialsAcrossBoundaries(t *testing.T) {
	svc := New(writingTestDependencies(&adoptionStore{}))
	for name, material := range map[string]dto.WritingSEO{
		"表格": {
			Body: "555 / 012 / 3456",
		},
		"跨列": {
			Body: "555 ｜ 012\n3456",
		},
		"跨段": {
			Body: "555-01\n2-3456",
		},
		"标题和正文": {
			Title: "555-012",
			Body:  "3456",
		},
		"多个字段": {
			Title:       "555",
			Description: "012",
			Body:        "3456",
		},
		"凭据": {
			Body: "sk-abc / de\nfghijk",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.StartWriting(t.Context(), 3, dto.WritingInput{
				ClientRequestID: uuid.NewString(),
				Mode:            "seo",
				Scene:           "seo-page",
				Budget:          1,
				SEO:             material,
			})
			var denied *ai.Error
			if !errors.As(err, &denied) || denied.Code != ai.ErrBlocked.Code {
				t.Fatal("跨字段或跨段落风险未阻断", err)
			}
		})
	}
}

// TestWritingSEOFullBody 验证独立建议只调用一次 SEO，正文原样送达，类目的项目限制只反映项目范围。
func TestWritingSEOFullBody(t *testing.T) {
	body := "适用范围。\n" + strings.Repeat("申请人须携带身份证明。", 420) + "\n咨询服务介绍。\n仅限本年度获批的申请人。"
	for _, scene := range []string{"seo-page", "seo-news", "seo-category"} {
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
			if err != nil || task.State != "done" || task.SEO == nil || task.Stage != "seo" || task.Calls != 1 {
				t.Fatalf("SEO 任务结果不符 %+v %v", task, err)
			}
		})
	}
}

// TestWritingSEOMode 验证任务创建仅开放一次 SEO 生成，不再受理其他模式。
func TestWritingSEOMode(t *testing.T) {
	svc := New(writingTestDependencies(&adoptionStore{}))
	in := dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Scene:           "seo-page",
		Subject:         "申请材料说明",
		Budget:          1,
	}
	for _, mode := range []string{"create", "review", "optimize", "SEO", " seo"} {
		in.Mode = mode
		if _, err := svc.StartWriting(t.Context(), 3, in); err != ai.ErrBadRequest {
			t.Fatalf("模式 %q 应被拒绝，实际错误为 %v", mode, err)
		}
	}
	in.Mode = "seo"
	for _, budget := range []int{0, 2} {
		in.Budget = budget
		if _, err := svc.StartWriting(t.Context(), 3, in); err != ai.ErrBadRequest {
			t.Fatalf("首次授权 %d 次应被拒绝，实际错误为 %v", budget, err)
		}
	}
}

// TestSEOCategoryInFlight 验证等待模型时失去项目权限或项目预览变化会阻止交付结果。
func TestSEOCategoryInFlight(t *testing.T) {
	for _, want := range []*ai.Error{ErrDenied, ai.ErrConflict} {
		ctx := t.Context()
		permissions := []string{"ai:seo", "projects:write", "projects:read"}
		preview := ai.CategoryPreview{
			Revision: "项目版本",
			Items: []seo.ProjectMaterial{{
				Ref:  "P1",
				Name: "示例项目",
			}},
		}
		deps := writingTestDependencies(&adoptionStore{})
		deps.Permissions = func(uint64) ([]string, error) { return permissions, nil }
		deps.Category = func(context.Context, uint64, uint64) (ai.CategoryPreview, error) {
			return preview, nil
		}
		deps.Models.Generate = func(_ context.Context, run ai.Run) (seo.Result, error) {
			run.Reserved()
			if len(run.Input.Extra.Projects) != 1 || run.Input.Extra.Projects[0].Name != "示例项目" {
				t.Fatal("未按预览发送类目项目")
			}
			if want == ErrDenied {
				permissions = permissions[:2]
			} else {
				preview.Revision = "新版本"
			}
			return seo.Result{Status: "keep"}, nil
		}
		svc := New(deps)
		task, err := svc.StartWriting(ctx, 3, dto.WritingInput{
			ClientRequestID: uuid.NewString(),
			Mode:            "seo",
			Scene:           "seo-category",
			Subject:         "示例类目",
			Budget:          1,
			CategoryID:      3,
			ContextRevision: preview.Revision,
		})
		if err != nil {
			t.Fatal(err)
		}
		if result, err := svc.StepWriting(ctx, 3, task.TaskID, 1, "continue", 0); err != want || result.SEO != nil {
			t.Fatalf("类目权限或材料变化后返回了旧结果，期待 %v，得到 %+v %v", want, result, err)
		}
	}
}

// TestSEOInFlightResubmission 核对模型请求期间和完成后重复提交的任务身份与计费。
func TestSEOInFlightResubmission(t *testing.T) {
	ctx := t.Context()
	in := dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            "seo",
		Scene:           "seo-news",
		Subject:         "申请材料",
		Budget:          1,
		SEO: dto.WritingSEO{
			Body: "请先核对申请所需的材料。",
		},
	}
	var svc *Service
	var initial dto.WritingTask
	deps := writingTestDependencies(&adoptionStore{})
	deps.Models.Generate = func(_ context.Context, run ai.Run) (seo.Result, error) {
		run.Reserved()
		running, err := svc.StartWriting(ctx, 3, in)
		if err != nil || running.TaskID != initial.TaskID || running.State != "running" || running.Calls != 1 {
			t.Fatalf("进行中的任务未复用 %+v %v", running, err)
		}
		changed := in
		changed.SEO.Body += "并带上原件。"
		if _, err := svc.StartWriting(ctx, 3, changed); err != ai.ErrConflict {
			t.Fatal("同一请求编号接受了不同正文", err)
		}
		return seo.Result{Status: "keep"}, nil
	}
	svc = New(deps)
	var err error
	initial, err = svc.StartWriting(ctx, 3, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.StepWriting(ctx, 3, initial.TaskID, 1, "continue", 0); err != nil {
		t.Fatal(err)
	}
	done, err := svc.StartWriting(ctx, 3, in)
	if err != nil || done.TaskID != initial.TaskID || done.State != "done" || done.Calls != 1 || done.SEO == nil || done.SEO.Status != "keep" {
		t.Fatalf("已完成的任务未复用 %+v %v", done, err)
	}
}
