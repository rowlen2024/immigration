package writing

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// 预览不允许上传或替换正文，不发起模型调用。只有数据库底稿和可选材料可用于创建任务。
func TestStartOriginalReview(t *testing.T) {
	ctx := t.Context()
	page := model.Page{
		ID: 112, PageType: "news", Status: "published", Title: "访校笔记",
		Content:   strings.Repeat(`<p><strong> 阅读校历。</strong></p>`, 25) + `<img src="/uploads/example.jpg">`,
		MetaTitle: "校园参观", MetaDescription: "阅读校历 https://example.org/private",
	}
	codes := []string{"ai:seo", "ai:body", "pages:write", "pages:read"}
	reads := 0
	svc := New(Dependencies{
		ActiveUser:  func(context.Context, uint64) bool { return true },
		Permissions: func(uint64) ([]string, error) { return codes, nil },
		Page: func(_ context.Context, id uint64) (model.Page, error) {
			reads++
			if id != page.ID {
				t.Fatal("读错页面")
			}
			return page, nil
		},
		Policies: func(context.Context) Policies { return nil },
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
			Skills:   func(context.Context, []string) (map[string]model.AISkillVersion, error) { return nil, nil },
		},
	})
	req := dto.OriginalReviewInput{ClientRequestID: uuid.NewString(), BaseRevision: snapshot.Page(page), Reader: "家长", References: "校园开放日公告"}
	start := func(want error) dto.OriginalReviewPreview {
		t.Helper()
		p, err := svc.StartOriginalReview(ctx, 7, page.ID, req)
		if err != want {
			t.Fatalf("预览错误 %v，期望 %v", err, want)
		}
		return p
	}
	req.ProjectIDs = []uint64{1}
	start(ErrDenied)
	req.ProjectIDs = nil
	codes = codes[:3]
	start(ErrDenied)
	codes = codes[:4]
	if reads != 0 {
		t.Fatal("授权前读取了原文")
	}
	p := start(nil)
	if p.Task.State != "ready" || p.Task.Stage != "plan" || p.Task.Calls != 0 || p.Task.Budget != 4 ||
		p.Subject != page.Title || p.BaseRevision != req.BaseRevision || p.PartCount != 2 || len(p.Blocks) != 25 ||
		p.SEO.Title != page.MetaTitle || p.SEO.Description != "阅读校历" {
		t.Fatalf("预览与原稿不符 %+v", p)
	}
	for _, block := range p.Blocks {
		if !block.ReadOnly || block.Text != "阅读校历。" {
			t.Fatal(block)
		}
	}
	id := p.Task.TaskID
	rev, err := strconv.ParseUint(p.Task.Revision, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if again := start(nil); again.Task.TaskID != id {
		t.Fatal("重复预览生成了第二个任务")
	}
	req.Reader = "其他"
	start(ai.ErrConflict)
	req.Reader = "家长"
	task, err := svc.tasks.Lock(7, id)
	if err != nil {
		t.Fatal(err)
	}
	in := task.Work.in
	task.Unlock()
	if in.Scene != "seo-news" || in.References != req.References || in.Reader != req.Reader {
		t.Fatal("任务材料不匹配")
	}
	if _, err := svc.StartWriting(ctx, 7, in); err != ai.ErrConflict {
		t.Fatal("编辑器复审复用了原文任务", err)
	}
	if _, err := svc.AddWritingPart(ctx, 7, id, rev, 2, p.Blocks[:1]); err != ai.ErrConflict {
		t.Fatal("客户端追加了正文", err)
	}
	if err := svc.RecordOriginalReview(ctx, 7, id, rev); err != ai.ErrConflict {
		t.Fatal("预览写入了审核记录", err)
	}
	page.Content += " "
	start(ai.ErrConflict)
	if _, err := svc.StepWriting(ctx, 7, id, rev, "continue", 0); err != ai.ErrConflict {
		t.Fatal("改稿后仍然可以执行", err)
	}
	if _, err := svc.CancelWriting(ctx, 7, id, rev); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetWriting(ctx, 7, id); err != ai.ErrNotFound {
		t.Fatal("已取消的零调用预览仍占用任务名额", err)
	}
	page.Title = "活动安排 邮箱 abcde"
	req.BaseRevision = snapshot.Page(page)
	start(ai.ErrBlocked)
}
