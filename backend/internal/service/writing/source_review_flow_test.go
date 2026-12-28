package writing

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// 编辑稿复审按 24+1 分批，修订时更换编号并按 12+13 重新分批。原审意见超过 2000 字。
func TestWritingSourceReviewFlow(t *testing.T) {
	ctx := t.Context()
	page := model.Page{ID: 12, PageType: "news", Status: "published", Title: "访校笔记"}
	var blocks []dto.WritingBlock
	for i := 1; i <= 25; i++ {
		text := fmt.Sprintf("先看看第%d项参观安排。", i)
		page.Content += "<p>" + text + "</p>"
		blocks = append(blocks, dto.WritingBlock{ID: fmt.Sprintf("W1.%d", i), Kind: "paragraph", Text: text})
	}
	parts := [][]dto.WritingBlock{blocks[:12], blocks[12:]}
	const global = "请核对全文的活动名称。"
	const pending = "参观次序仍需核对。"
	note := strings.Repeat("请对照校历核验。", 10)
	var sourceID, brief string
	var calls []string
	var events []model.ArticleReviewEvent
	var historyErr error
	svc := New(Dependencies{
		ActiveUser:    func(context.Context, uint64) bool { return true },
		Permissions:   func(uint64) ([]string, error) { return []string{"ai:seo", "ai:body", "pages:write", "pages:read"}, nil },
		Page:          func(context.Context, uint64) (model.Page, error) { return page, nil },
		Policies:      func(context.Context) Policies { return &adoptionStore{} },
		QueueResearch: func(context.Context, []string) {},
		Transaction: func(_ context.Context, save func(SaveTx) error) error {
			return save(SaveTx{
				LockPage: func(uint64) (model.Page, error) { return page, nil },
				AddReviewEvent: func(event model.ArticleReviewEvent) error {
					if historyErr != nil {
						return historyErr
					}
					var detail dto.ReviewHistoryDetail
					if event.Detail == nil || json.Unmarshal([]byte(*event.Detail), &detail) != nil ||
						len(detail.Checks) != event.Missing || len(detail.Issues) == 0 {
						t.Fatal("多批待核位置或整篇问题未持久化", event)
					}
					event.Detail = nil // 明细单独验证，下面核对事件、计数与底稿绑定。
					events = append(events, event)
					return nil
				},
			})
		},
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
			Skills:   func(context.Context, []string) (map[string]model.AISkillVersion, error) { return nil, nil },
			Complete: func(_ context.Context, run ai.Run, system, user string, parse func(string) (string, error)) (string, error) {
				run.Reserved()
				var p struct {
					Mode, Stage, Brief string
					Part               int
					Units              []reviewUnit
					Blocks             []dto.WritingBlock
					Source             struct {
						Overview, Issues []string
						Checks           []feedbackGroup
					} `json:"source_review"`
				}
				if err := json.Unmarshal([]byte(user), &p); err != nil {
					t.Fatal(err)
				}
				calls = append(calls, p.Stage)
				if p.Brief != brief || strings.Contains(system+user, sourceID) || strings.Contains(user, `"task_id"`) {
					t.Fatalf("%s 混入任务编号或改写了手填意见", p.Stage)
				}
				if p.Stage == "plan" {
					size := utf8.RuneCountInString(strings.Join(p.Source.Overview, ""))
					if p.Mode == "optimize" && (size == 0 || size > 2000 || len(p.Source.Checks)+len(p.Source.Issues) != 0) {
						t.Fatal("策划应只传待核摘要")
					}
					return parse(`{"question":"如何安排访校","outline":["参观次序"],"references":[]}`)
				}
				if p.Mode == "optimize" {
					want := parts[p.Part-1]
					if !slices.Equal(p.Source.Issues, []string{global}) || len(p.Source.Checks) != len(want) {
						t.Fatalf("%s 第%d批未保留全篇意见或本批检查项数不符", p.Stage, p.Part)
					}
					for i, c := range p.Source.Checks {
						if c.Status != "unverified" || c.Reason != want[i].Text+note || !slices.Equal(c.Refs, []string{want[i].ID + ".S1"}) {
							t.Fatalf("%s 第%d批问题错位或被截断 %+v", p.Stage, p.Part, c)
						}
					}
				}
				if p.Stage == "optimize" || p.Stage == "revise" {
					raw, _ := json.Marshal(writingDraft{ArticleTitle: page.Title, Blocks: p.Blocks, Issues: []string{}})
					return parse(string(raw))
				}
				report := writingReport{Issues: []string{}}
				for _, u := range p.Units {
					c := writingAssessment{Ref: u.Ref, Text: u.Text, Verdict: "context", Reason: "参观建议"}
					if p.Mode == "review" && u.Ref != "H1" {
						c.Verdict, c.Reason = "unverified", u.Text+note
					}
					report.Checks = append(report.Checks, c)
				}
				if p.Mode == "review" {
					report.Issues = []string{global}
				} else if p.Part == 2 && (p.Stage == "review" || brief == "") {
					report.Issues = []string{pending}
				}
				raw, _ := marshalTestReport(testBatch(user), report)
				return parse(string(raw))
			},
			Generate: func(_ context.Context, run ai.Run) (seo.Result, error) {
				run.Reserved()
				if run.Input.Subject != page.Title || run.Input.Excerpt != writingText(parts) {
					t.Fatal("SEO 未使用复审通过的正文")
				}
				calls = append(calls, "seo")
				return seo.Result{Status: "keep"}, nil
			},
		},
	})
	rev := func(task dto.WritingTask) uint64 {
		v, err := strconv.ParseUint(task.Revision, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	finish := func(task dto.WritingTask, stages string) dto.WritingTask {
		t.Helper()
		for task.State == "ready" {
			next, err := svc.StepWriting(ctx, 3, task.TaskID, rev(task), "continue", 0)
			if err != nil || next.State == "failed" {
				t.Fatalf("%s 第%d批失败 %v %s", task.Stage, task.Part, err, next.Reason)
			}
			task = next
		}
		if task.Calls != len(calls) || strings.Join(calls, " ") != stages {
			t.Fatalf("调用计数 %d，实际阶段 %v，预期 %s", task.Calls, calls, stages)
		}
		calls = nil
		return task
	}
	base := snapshot.Page(page)
	review := func() dto.WritingTask {
		t.Helper()
		initial := slices.Clone(blocks)
		for i := range initial {
			initial[i].ID = fmt.Sprintf("B%d", i+1)
		}
		task, err := svc.StartWriting(ctx, 3, dto.WritingInput{
			ClientRequestID: uuid.NewString(), Mode: "review", Scene: "seo-news", Subject: page.Title,
			PageID: page.ID, BaseRevision: base, PartCount: 2, Budget: 4, Blocks: initial[:24],
		})
		if err != nil {
			t.Fatal(err)
		}
		task, err = svc.AddWritingPart(ctx, 3, task.TaskID, rev(task), 2, initial[24:])
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	first := review()
	sourceID = first.TaskID
	source := finish(first, "plan review review")
	if source.State != "needs_review" || source.BodyApproved {
		t.Fatal("原文应停在待核")
	}
	original := model.ArticleReviewEvent{
		PageID: page.ID, ActorID: 3, Digest: fmt.Sprintf("%x", page.ReviewDigest()),
		Action: "candidate", Result: "evidence", Total: 26, Assessed: 26, Missing: 25,
	}
	if !slices.Equal(events, []model.ArticleReviewEvent{original}) {
		t.Fatalf("原文两批应合并登记一次 %+v", events)
	}
	if _, err := svc.StepWriting(ctx, 3, sourceID, rev(source), "continue", 0); err != ai.ErrConflict {
		t.Fatalf("不可重复执行已完成的待核任务 %v", err)
	}
	for _, brief = range []string{"", strings.Repeat("保留标题", 500)} {
		task, err := svc.StartWriting(ctx, 3, dto.WritingInput{
			ClientRequestID: uuid.NewString(), Mode: "optimize", Scene: "seo-news", Subject: page.Title,
			PageID: page.ID, BaseRevision: base, Brief: brief, PartCount: 2, Budget: 10, Blocks: parts[0],
			SourceReview: &dto.WritingReviewRef{TaskID: sourceID, Revision: source.Revision},
		})
		if err != nil {
			t.Fatal(err)
		}
		task, err = svc.AddWritingPart(ctx, 3, task.TaskID, rev(task), 2, parts[1])
		if err != nil {
			t.Fatal(err)
		}
		const stages = "plan optimize optimize review review revise revise recheck recheck"
		if brief == "" {
			task = finish(task, stages)
			if task.State != "needs_review" || task.BodyApproved || task.SEO != nil || !slices.Contains(task.Issues, pending) {
				t.Fatal("复审仍有问题时应阻止采用和 SEO")
			}
		} else {
			task = finish(task, stages+" seo")
			if task.State != "done" || !task.BodyApproved || task.SEO == nil {
				t.Fatal("复审通过后未正常生成 SEO")
			}
		}
	}
	candidate := original
	candidate.Result, candidate.Missing = "revise", 0
	if !slices.Equal(events, []model.ArticleReviewEvent{original, candidate}) {
		t.Fatalf("仅记录最终待核结果，通过未采用不能计入 %+v", events)
	}
	brief = ""
	historyErr = fmt.Errorf("模拟数据库错误")
	failed := finish(review(), "plan review review")
	if failed.State != "needs_review" || !strings.Contains(failed.Reason, "未写入审查历史") ||
		strings.Contains(failed.Reason, historyErr.Error()) || len(failed.Checks) != 26 || len(events) != 2 {
		t.Fatalf("记录失败应保留完整结论、返回明确提示 %s %s", failed.State, failed.Reason)
	}
}
