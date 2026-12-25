//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原文审核凭据、版本校验与引用记录测试
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/snapshot"
)

// TestWritingOriginalRecord 验证原文记录与采用互斥，SEO 失败仍可只记录通过的正文。
func TestWritingOriginalRecord(t *testing.T) {
	ctx := t.Context()
	rule := policytest.Example()
	rule.Program = "青岚人才计划"
	rule.Conditions = "保证人持有效签证"
	rule.Exceptions = "事先取得许可者除外"
	rule.Conclusion = "青岚人才计划规定，保证人持有效签证时，受养人不得受雇，事先取得许可者除外。"
	rule.Sources[0].Quote = rule.Conclusion
	page := model.Page{
		ID: 10, PageType: "default", Status: "published",
		Title:   "香港青岚人才计划受养人就业要求",
		Content: "<p> <strong>" + rule.Conclusion + "</strong></p>",
	}
	live := &adoptionStore{page: page, version: policytest.Version(1, rule, evidence.ScopeIndex(rule.Scope))}
	locked := *live
	enabled := true
	seoFailure := true
	replies := []string{
		`{"question":"适用范围","outline":["核对适用条件"],"references":[{"key":7}]}`,
		fmt.Sprintf(`{"checks":[{"ref":"H1","text":%q,"verdict":"context","evidence_ids":[],"reason":"标题列出主题"},{"ref":"B1.S1","text":%q,"verdict":"supported","evidence_ids":["K7V1"],"reason":"原文与依据吻合"}],"issues":[]}`, page.Title, rule.Conclusion),
	}
	var saveErr, historyErr error
	var transactions int
	svc := New(Dependencies{
		ActiveUser: func(context.Context, uint64) bool { return enabled },
		Permissions: func(uint64) ([]string, error) {
			return []string{"ai:seo", "ai:body", "pages:write", "pages:read"}, nil
		},
		Page:         func(context.Context, uint64) (model.Page, error) { return live.page, nil },
		Policies:     func(context.Context) Policies { return live },
		AdoptionTime: time.Now,
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
			Skills: func(context.Context, []string) (map[string]model.AISkillVersion, error) {
				return nil, nil
			},
			Complete: func(_ context.Context, run ai.Run, _, _ string, parse func(string) (string, error)) (string, error) {
				run.Reserved()
				if run.Kind != "body" || len(replies) == 0 {
					t.Fatal("未预期的模型调用", run.Kind)
				}
				reply := replies[0]
				replies = replies[1:]
				return parse(reply)
			},
			Generate: func(_ context.Context, run ai.Run) (seo.Result, error) {
				run.Reserved()
				if seoFailure {
					return seo.Result{}, errors.New("模拟 SEO 暂时不可用")
				}
				return seo.Result{Status: "keep"}, nil
			},
		},
		Transaction: func(_ context.Context, save func(SaveTx) error) error {
			transactions++
			locked.events = nil
			return save(SaveTx{
				LockPolicies: func() error { locked.events = append(locked.events, "政策锁"); return nil },
				LockPage: func(uint64) (model.Page, error) {
					locked.events = append(locked.events, "页面锁")
					return locked.page, nil
				},
				Versions: &locked,
				ReplaceRefs: func(id uint64, refs []model.PagePolicyRef) error {
					if id != page.ID || len(refs) != 1 || refs[0].PolicyID != 7 || refs[0].Version != 1 ||
						refs[0].Quote == "" || refs[0].SavedDigest != fmt.Sprintf("%x", page.ReviewDigest()) ||
						refs[0].BodyDigest != fmt.Sprintf("%x", page.BodyDigest()) {
						t.Fatalf("记录没有绑定原文与已核实的政策 %+v", refs)
					}
					locked.events = append(locked.events, "替换引用")
					return saveErr
				},
				AddReviewEvent: func(event model.ArticleReviewEvent) error {
					want := model.ArticleReviewEvent{
						PageID: page.ID, ActorID: 3, Digest: fmt.Sprintf("%x", page.ReviewDigest()),
						Action: "original", Result: "approved", Total: 2, Assessed: 2,
					}
					if event != want {
						t.Fatalf("原文通过记录不符 %+v", event)
					}
					locked.events = append(locked.events, "登记历史")
					return historyErr
				},
			})
		},
	})
	preview, err := svc.StartOriginalReview(ctx, 3, page.ID, dto.OriginalReviewInput{
		ClientRequestID: uuid.NewString(), BaseRevision: snapshot.Page(page),
	})
	if err != nil {
		t.Fatal(err)
	}
	task := preview.Task
	id := task.TaskID
	rev := func() uint64 {
		v, err := strconv.ParseUint(task.Revision, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	step := func(action string, extra int) {
		t.Helper()
		task, err = svc.StepWriting(ctx, 3, id, rev(), action, extra)
		if err != nil {
			t.Fatal(err)
		}
	}
	record := func(want error) {
		t.Helper()
		if err := svc.RecordOriginalReview(ctx, 3, id, rev()); err != want {
			t.Fatalf("记录结果 %v，预期 %v", err, want)
		}
	}
	step("continue", 0)
	record(ai.ErrConflict)
	step("continue", 0)
	record(ai.ErrConflict)
	step("continue", 0)
	if task.State != "failed" || !task.BodyApproved || task.Stage != "seo" {
		t.Fatalf("预期仅 SEO 失败 %+v", task)
	}
	if _, err := svc.VerifyWriting(ctx, 3, id, rev(), []string{"body"}); err != ai.ErrConflict {
		t.Fatalf("原文任务不能签发普通采用凭证 %v", err)
	}
	if err := svc.RecordOriginalReview(ctx, 4, id, rev()); err != ai.ErrNotFound {
		t.Fatal(err)
	}
	if err := svc.RecordOriginalReview(ctx, 3, id, rev()-1); err != ai.ErrConflict {
		t.Fatal(err)
	}
	enabled = false
	record(ErrDenied)
	enabled = true
	live.page.Content = "<p>另一个版本。</p>"
	record(ai.ErrConflict)
	live.page = page
	// 在服务器任务副本上分别模拟普通复审任务、审核缺页和候选文字被替换。
	mutate := func(change func(*writingWork)) {
		t.Helper()
		item, err := svc.tasks.Lock(3, id)
		if err != nil {
			t.Fatal(err)
		}
		defer item.Unlock()
		change(&item.Work)
	}
	mutate(func(w *writingWork) { w.fromDatabase = false })
	record(ai.ErrConflict)
	mutate(func(w *writingWork) {
		w.fromDatabase = true
		w.coverage.Assessed--
	})
	record(ai.ErrConflict)
	if transactions != 0 {
		t.Fatal("不满足条件的任务进入了事务")
	}
	mutate(func(w *writingWork) {
		w.coverage.Assessed++
		w.candidate[0][0].Text = "替换正文。"
	})
	record(ai.ErrConflict)
	mutate(func(w *writingWork) { w.candidate[0][0].Text = rule.Conclusion })
	locked.page.SortOrder++
	record(ai.ErrConflict)
	locked.page = page
	locked.version.Withdrawn = true
	record(ai.ErrConflict)
	if !slices.Equal(locked.events, []string{"政策锁", "页面锁", "复核"}) {
		t.Fatal("未在事务内复核政策", locked.events)
	}
	locked.version.Withdrawn = false
	saveErr = errors.New("模拟事务写入失败")
	record(saveErr)
	saveErr = nil
	historyErr = errors.New("历史写入失败，必须回滚引用")
	record(historyErr)
	historyErr = nil
	record(nil)
	if !slices.Equal(locked.events, []string{"政策锁", "页面锁", "复核", "替换引用", "登记历史"}) {
		t.Fatal("记录顺序不正确", locked.events)
	}
	before := transactions
	record(nil)
	seoFailure = false
	generate := svc.deps.Models.Generate
	svc.deps.Models.Generate = func(context.Context, ai.Run) (seo.Result, error) {
		return seo.Result{}, ai.ErrRateLimited
	}
	svc.deps.Models.RetryAt = func(uint64) time.Time { return time.Now().Add(-time.Second) }
	step("retry", 1)
	if task.State != "waiting" {
		t.Fatal("SEO 重试遇到限流未保留任务", task)
	}
	svc.deps.Models.Generate = generate
	step("continue", 0)
	if task.State != "done" {
		t.Fatal("记录正文后仍应能重试 SEO", task)
	}
	record(nil)
	if transactions != before {
		t.Fatal("重试重复替换了审核记录")
	}
	expired, err := svc.tasks.Lock(3, id)
	if err != nil {
		t.Fatal(err)
	}
	expired.Expires = time.Now().Add(-time.Second)
	expired.Unlock()
	record(ai.ErrNotFound)
}
