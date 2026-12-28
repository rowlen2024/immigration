package writing

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

func TestWritingInvalidReviewPlan(t *testing.T) {
	page := model.Page{ID: 42, PageType: "news", Status: "published", Title: "访校笔记", Content: "<p>先阅读校历。</p>"}
	for _, tc := range []struct {
		name, mode string
	}{
		{"已保存文章的编辑稿", "review"}, {"手改", "review"}, {"网络中断", "review"},
		{"新建", "create"}, {"优化", "optimize"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			calls := 0
			svc := New(Dependencies{
				ActiveUser:    func(context.Context, uint64) bool { return true },
				Permissions:   func(uint64) ([]string, error) { return []string{"ai:seo", "ai:body", "pages:read", "pages:write"}, nil },
				Page:          func(context.Context, uint64) (model.Page, error) { return page, nil },
				Policies:      func(context.Context) Policies { return &adoptionStore{} },
				QueueResearch: func(context.Context, []string) {},
				Models: Models{
					Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
					Skills:   func(context.Context, []string) (map[string]model.AISkillVersion, error) { return nil, nil },
					Complete: func(_ context.Context, run ai.Run, _, user string, parse func(string) (string, error)) (string, error) {
						run.Reserved()
						calls++
						if tc.name == "网络中断" {
							return "", context.DeadlineExceeded
						}
						if run.Stage == "plan" {
							return parse(`{"question":"不可沿用的问题","outline":["不可沿用的提纲"],"references":[{"key":0}]}`)
						}
						if run.Stage != "review" || strings.Contains(user, "不可沿用") {
							t.Fatalf("无效建议进入了后续步骤 %s", run.Stage)
						}
						var request struct{ Batch string }
						if err := json.Unmarshal([]byte(user), &request); err != nil {
							t.Fatal(err)
						}
						return parse(`{"batch":"` + request.Batch + `","context":[1,2],"supported":[],"unverified":[],"issues":[],"next":"complete"}`)
					},
				},
			})
			in := dto.WritingInput{ClientRequestID: uuid.NewString(), Mode: tc.mode, Subject: page.Title, Scene: "seo-news", PartCount: 1, Budget: 6}
			if tc.mode == "review" {
				in.Budget = 3
			}
			if tc.mode != "create" {
				in.Blocks = []dto.WritingBlock{{ID: "W1.1", Kind: "paragraph", Text: "先整理手头的笔记。"}}
			}
			if tc.name == "已保存文章的编辑稿" {
				in.PageID, in.BaseRevision = page.ID, snapshot.Page(page)
				in.Blocks[0].Text = "先阅读校历。"
			}
			task, err := svc.StartWriting(ctx, 3, in)
			if err != nil {
				t.Fatal(err)
			}
			step := func() {
				t.Helper()
				rev, err := strconv.ParseUint(task.Revision, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				task, err = svc.StepWriting(ctx, 3, task.TaskID, rev, "continue", 0)
				if err != nil || task.Calls != calls || (calls == 1 && task.BodyApproved) {
					t.Fatalf("调用计数或通过状态错误 %+v %v", task, err)
				}
			}
			step()
			if tc.mode != "review" || tc.name == "网络中断" {
				if task.State != "failed" || task.Stage != "plan" || calls != 1 {
					t.Fatalf("不可跳过模型错误 %+v", task)
				}
				return
			}
			if task.State != "ready" || task.Stage != "review" || calls != 1 || len(task.Issues) != 0 || task.Reason != "" {
				t.Fatalf("无效策划不应用于正文核验 %+v", task)
			}
			step()
			if !task.BodyApproved || task.Stage != "seo" || calls != 2 || len(task.Checks) != 2 || task.Coverage == nil || task.Coverage.Status != "no_policy" {
				t.Fatalf("无政策主张应通过独立审核 %+v", task)
			}
		})
	}
}
