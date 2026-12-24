package writing

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

func TestWritingReviewReference(t *testing.T) {
	page := model.Page{ID: 9, Title: "访校随笔", PageType: "news"}
	codes := []string{"ai:seo", "ai:body", "pages:write", "pages:read", "projects:read"}
	svc := New(Dependencies{
		ActiveUser:  func(context.Context, uint64) bool { return true },
		Permissions: func(uint64) ([]string, error) { return codes, nil },
		Page:        func(context.Context, uint64) (model.Page, error) { return page, nil },
		Policies:    func(context.Context) Policies { return nil },
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
			Skills:   func(context.Context, []string) (map[string]model.AISkillVersion, error) { return nil, nil },
		},
	})
	in := dto.WritingInput{
		ClientRequestID: uuid.NewString(), Scene: "seo-news", Subject: page.Title, PageID: page.ID,
		Mode: "optimize", BaseRevision: snapshot.Page(page), Budget: 6, PartCount: 1,
		Blocks: []dto.WritingBlock{{ID: "W3.1", Kind: "paragraph", Text: "先读日程。再做笔记。"}},
	}
	prior := writingWork{
		in: in, original: [][]dto.WritingBlock{in.Blocks},
		checks: []dto.WritingCheck{{Ref: "W3.1.S2", Status: "unverified", Reason: "核对记事要求"}},
	}
	prior.in.ProjectIDs = []uint64{17}
	old, _, err := svc.tasks.Insert(1, uuid.NewString(), [32]byte{}, prior, Flow{State: "needs_review", Revision: 5})
	if err != nil {
		t.Fatal(err)
	}
	in.SourceReview = &dto.WritingReviewRef{TaskID: old.ID, Revision: "5"}
	start := func(uid uint64, req dto.WritingInput, want error) dto.WritingTask {
		t.Helper()
		task, got := svc.StartWriting(t.Context(), uid, req)
		if got != want {
			t.Fatalf("创建修订任务返回 %v，期望 %v", got, want)
		}
		return task
	}
	start(2, in, ai.ErrNotFound)
	for _, revision := range []string{"", "0", "05", "-1", "18446744073709551616"} {
		bad := in
		bad.SourceReview = &dto.WritingReviewRef{TaskID: old.ID, Revision: revision}
		start(1, bad, ai.ErrBadRequest)
	}
	bad := in
	bad.SourceReview = &dto.WritingReviewRef{TaskID: "not-a-task", Revision: "5"}
	start(1, bad, ai.ErrBadRequest)
	bad.SourceReview = &dto.WritingReviewRef{TaskID: old.ID, Revision: "3"}
	start(1, bad, ai.ErrConflict)
	for _, mode := range []string{"create", "seo"} {
		bad = in
		bad.Mode, bad.Blocks = mode, nil
		start(1, bad, ai.ErrBadRequest)
	}
	bad = in
	bad.PageID, bad.BaseRevision = 0, ""
	start(1, bad, ai.ErrBadRequest)
	for _, change := range []func(*dto.WritingInput){
		func(v *dto.WritingInput) { v.PageID++ },
		func(v *dto.WritingInput) { v.BaseRevision += "x" },
		func(v *dto.WritingInput) { v.Scene = "seo-page" },
		func(v *dto.WritingInput) { v.Subject = "另一篇文章" },
		func(v *dto.WritingInput) { v.Blocks[0].Text = "另一篇正文。" },
	} {
		bad = in
		bad.Blocks = slices.Clone(in.Blocks)
		change(&bad)
		start(1, bad, ai.ErrConflict)
	}
	bad = in
	bad.Brief = strings.Repeat("字", 2001)
	start(1, bad, ai.ErrBlocked)
	old.Flow.State = "done"
	start(1, in, ai.ErrConflict)
	old.Flow.State = "needs_review"
	codes = codes[:4]
	start(1, in, ErrDenied)
	codes = codes[:5]
	page.Title += "新版"
	start(1, in, ai.ErrConflict)
	page.Title = in.Subject

	// 上传末批发现正文变更，不能推进任务，也不能污染后续纠正后的问题位置。
	in.PartCount, in.Budget = 2, 10
	in.Blocks = []dto.WritingBlock{{ID: "W5.1", Kind: "paragraph", Text: "先读日程。"}}
	task := start(1, in, nil)
	if task.State != "uploading" || task.Calls != 0 {
		t.Fatal(task)
	}
	last := []dto.WritingBlock{{ID: "W5.2", Kind: "paragraph", Text: "已变化。"}}
	if _, err := svc.AddWritingPart(t.Context(), 1, task.TaskID, 1, 2, last); err != ai.ErrConflict {
		t.Fatal("错误正文未被拒绝", err)
	}
	old.Lock()
	old.Expires = time.Now().Add(-time.Minute)
	old.Unlock()
	if retry := start(1, in, nil); retry.TaskID != task.TaskID || retry.Revision != "1" {
		t.Fatal("上轮过期后重试未返回本轮原任务")
	}
	bad = in
	bad.Brief = "更改意见"
	start(1, bad, ai.ErrConflict)
	bad.ClientRequestID = uuid.NewString()
	start(1, bad, ai.ErrNotFound)
	last[0].Text = "再做笔记。"
	if result, err := svc.AddWritingPart(t.Context(), 1, task.TaskID, 1, 2, last); err != nil || result.State != "ready" {
		t.Fatal("按原版本重传失败", err)
	}
	current, err := svc.tasks.Lock(1, task.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	batches := current.Work.feedback.byPart
	current.Unlock()
	if len(batches[1]) != 0 || len(batches[2]) != 1 || !slices.Equal(batches[2][0].Refs, []string{"W5.2"}) {
		t.Fatalf("拆段时问题批次错位 %+v", batches)
	}
	codes = codes[:4]
	if _, err := svc.GetWriting(t.Context(), 1, task.TaskID); err != ErrDenied {
		t.Fatal("丢失上轮项目读取权限后仍可读取修订材料", err)
	}
}

func TestReviewFeedbackLocations(t *testing.T) {
	original := []dto.WritingBlock{{ID: "B1", Text: "甲。乙。"}, {ID: "B2", Text: "丙。"}, {ID: "B3", Text: "丁。"}}
	check := func(ref string) dto.WritingCheck {
		return dto.WritingCheck{Status: "unverified", Ref: ref, Reason: "待核实"}
	}
	f := &reviewFeedback{
		original: original, rewritten: map[string]bool{"B2": true},
		pending: []dto.WritingCheck{check("H1"), check("B1.S1"), check("B1.S2"), check("B1.S2"), check("B2.S4"), check("B3.S1")},
	}
	w := writingWork{
		in: dto.WritingInput{Mode: "review", PartCount: 2}, feedback: f,
		original: [][]dto.WritingBlock{
			{{ID: "W1.1", Text: "丙。"}, {ID: "W1.2", Text: "甲。乙。", ReadOnly: true}},
			{{ID: "W1.3", Text: "手动修订。"}},
		},
	}
	if err := w.alignFeedback(); err != nil {
		t.Fatal(err)
	}
	p := w.feedback.byPart
	if len(p[0]) != 1 || !slices.Equal(p[0][0].Refs, []string{"H1"}) || !slices.Equal(p[0][0].Previous, []string{"B3.S1"}) ||
		len(p[1]) != 1 || !slices.Equal(p[1][0].Refs, []string{"W1.2.S1", "W1.2.S2", "W1.1"}) ||
		!slices.Equal(p[1][0].Previous, []string{"B2.S4"}) || len(p[2]) != 0 {
		t.Fatalf("手改、只读或上轮候选位置错配 %+v", p)
	}
}

func TestReviewFeedbackSpacing(t *testing.T) {
	for _, tc := range []struct {
		before, after string
		want          error
	}{
		{"a  part 换行\n说明", "a part 换行说明", nil},
		{"a part", "apart", ai.ErrConflict},
		{"第 1 2 项", "第 12 项", ai.ErrConflict},
	} {
		w := writingWork{
			in:       dto.WritingInput{Mode: "optimize", PartCount: 1},
			feedback: &reviewFeedback{original: []dto.WritingBlock{{ID: "B1", Text: tc.before}}},
			original: [][]dto.WritingBlock{{{ID: "W4.1", Text: tc.after}}},
		}
		if err := w.alignFeedback(); err != tc.want {
			t.Errorf("正文 %q 和 %q，返回 %v，期望 %v", tc.before, tc.after, err, tc.want)
		}
	}
}

func TestReviewFeedbackGroupsLongChecks(t *testing.T) {
	blocks := []dto.WritingBlock{{ID: "B1", Text: strings.Repeat("请对照说明。", 60)}}
	f := &reviewFeedback{original: blocks}
	const reason = "原句或所在段落与已核结论不一致，请对照完整结论核对数值、条件和例外。"
	for _, u := range coverageUnits(writingBody{blocks: blocks})[1:] {
		f.pending = append(f.pending, dto.WritingCheck{Status: "unverified", Ref: u.ref, Reason: reason})
	}
	w := writingWork{
		in: dto.WritingInput{Mode: "optimize", PartCount: 1}, feedback: f,
		original: [][]dto.WritingBlock{{{ID: "W9.1", Text: blocks[0].Text}}},
	}
	if err := w.alignFeedback(); err != nil {
		t.Fatal(err)
	}
	groups := w.feedback.byPart[1]
	if len(groups) != 1 || groups[0].Reason != reason || len(groups[0].Refs) != 60 ||
		groups[0].Refs[0] != "W9.1.S1" || groups[0].Refs[59] != "W9.1.S60" {
		t.Fatalf("60 处问题未完整归并 %+v", groups)
	}
}
