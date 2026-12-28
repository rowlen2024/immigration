package writing

import (
	"context"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

func TestReviewProgressOwnershipExpiryAndVersion(t *testing.T) {
	ctx := t.Context()
	page := model.Page{ID: 44, PageType: "news", Title: "开学日程", Content: "<p>请查阅校历。</p>", Status: "published"}
	base := snapshot.Page(page)
	codes := []string{"ai:seo", "ai:body", "pages:read", "pages:write"}
	s := New(Dependencies{
		ActiveUser:  func(context.Context, uint64) bool { return true },
		Permissions: func(uint64) ([]string, error) { return codes, nil },
		Page:        func(context.Context, uint64) (model.Page, error) { return page, nil },
		Policies:    func(context.Context) Policies { return nil },
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
			Skills:   func(context.Context, []string) (map[string]model.AISkillVersion, error) { return nil, nil },
		},
	})
	f, _ := NewFlow("review", 1, 3)
	w := writingWork{
		in:       dto.WritingInput{PageID: page.ID, BaseRevision: base, Subject: page.Title, PartCount: 1, Mode: "review", Scene: "seo-news"},
		original: [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: "请查阅校历。"}}},
	}
	task, _, err := s.tasks.Insert(1, "draft", [32]byte{}, w, f)
	if err != nil {
		t.Fatal(err)
	}
	load := func(uid uint64, want error) dto.ReviewSnapshot {
		t.Helper()
		result, err := s.ReviewProgress(ctx, uid, task.ID)
		if err != want || err != nil && result.Task.TaskID != "" {
			t.Fatalf("unexpected restore %v, want %v", err, want)
		}
		return result
	}
	list := func(uid uint64, rev string) []dto.ReviewProgress {
		item := dto.WorkbenchArticle{Review: &dto.WorkbenchReview{}}
		item.Source.BaseRevision, item.Review.PageID = rev, page.ID
		s.AttachProgress(uid, false, []dto.WorkbenchArticle{item})
		return item.Review.Progress
	}
	task.Flow.State = "uploading"
	load(1, ai.ErrNotFound)
	task.Flow.State = "ready"
	if first := load(1, nil); first.Original || first.Task.Calls != 0 || first.PartCount != 1 || first.BaseRevision != base {
		t.Fatal("收齐的编辑稿应允许在调用前恢复")
	}
	task.Flow.Calls, task.Flow.Stage, task.Flow.State = 2, "review", "failed"
	task.Work.checks = []dto.WritingCheck{{Status: "unverified", Quote: "请查阅校历。"}}
	until := task.Expires
	if len(list(2, base)) != 0 || len(list(1, "other")) != 0 {
		t.Fatal("跨账号或跨版本泄漏")
	}
	if p := list(1, base); len(p) != 1 || p[0].Missing != 1 || p[0].Original || task.Expires != until {
		t.Fatal("列表续期或进度错误")
	}
	load(2, ai.ErrNotFound)
	codes = codes[:3]
	load(1, ErrDenied)
	codes = codes[:4]
	page.Title += "变更"
	load(1, ai.ErrConflict)
	page.Title = w.in.Subject
	result := load(1, nil)
	if result.Original || result.Task.State != "failed" || result.Task.Calls != 2 || result.Task.Revision != "1" || result.Blocks[0].Text != result.Task.Checks[0].Quote {
		t.Fatal("读取时推进任务或遗漏原文")
	}
	task.Flow.State = "needs_review"
	if load(1, nil).Original {
		t.Fatal("误将候选稿当成原文")
	}
	if _, err := s.VerifyWriting(ctx, 1, task.ID, 1, []string{"body"}); err != ai.ErrConflict {
		t.Fatal("未通过复审的候选稿不能签发采用凭证", err)
	}
	task.Work.feedback = &reviewFeedback{requiresProjects: true}
	if len(list(1, base)) != 0 {
		t.Fatal("失去项目权限后仍显示任务")
	}
	load(1, ErrDenied)
	task.Work.feedback = nil
	task.Saved = true
	load(1, ai.ErrNotFound)
	task.Saved = false
	task.Flow.State = "cancelled"
	load(1, ai.ErrNotFound)
	task.Flow.State = "failed"
	task.Expires = time.Now().Add(-time.Minute)
	if len(list(1, base)) != 0 {
		t.Fatal("仍显示过期任务")
	}
	load(1, ai.ErrNotFound)
}
