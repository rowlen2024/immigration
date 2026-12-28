//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  编辑稿复审凭据与版本校验测试
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"strconv"
	"strings"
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

// 编辑稿正文通过但 SEO 失败时可申请仅正文采用，仍需核对账号、底稿和政策版本。
func TestReviewAdoptionAfterSEOFailure(t *testing.T) {
	ctx := t.Context()
	rule := policytest.Example()
	rule.Program = "青岚人才计划"
	rule.Conditions = "保证人持有效签证"
	rule.Exceptions = "事先取得许可者除外"
	rule.Conclusion = "青岚人才计划规定，保证人持有效签证时，受养人不得受雇，事先取得许可者除外。"
	rule.Sources[0].Quote = rule.Conclusion
	page := model.Page{
		ID: 10, PageType: "default", Status: "published",
		Title:     "香港青岚人才计划受养人就业要求",
		Content:   "<p> <strong>" + rule.Conclusion + "</strong></p>",
		MetaTitle: "核对就业条件", MetaDescription: "依据 ABC XY-2024-18，核对具体条件。",
	}
	live := &adoptionStore{page: page, version: policytest.Version(1, rule, evidence.ScopeIndex(rule.Scope))}
	enabled := true
	seoFailure := true
	replies := []string{
		`{"question":"适用范围","outline":["核对适用条件"],"references":[{"key":7}]}`,
		`{"batch":"TAG","context":[1],"supported":[{"n":2,"evidence_ids":["K7V1"]}],"issues":[],"next":"complete"}`,
	}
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
			Complete: func(_ context.Context, run ai.Run, _, material string, parse func(string) (string, error)) (string, error) {
				run.Reserved()
				if run.Kind != "body" || len(replies) == 0 {
					t.Fatal("未预期的模型调用", run.Kind)
				}
				reply := replies[0]
				replies = replies[1:]
				return parse(strings.ReplaceAll(reply, "TAG", testBatch(material)))
			},
			Generate: func(_ context.Context, run ai.Run) (seo.Result, error) {
				if run.Input.Description != "" || run.Input.Title != page.MetaTitle || run.Input.Subject != page.Title {
					t.Fatal("SEO 步骤擅自读取了编辑稿未提交的历史字段")
				}
				run.Reserved()
				if seoFailure {
					return seo.Result{}, errors.New("模拟 SEO 暂时不可用")
				}
				return seo.Result{Status: "keep"}, nil
			},
		},

		Transaction: func(context.Context, func(SaveTx) error) error {
			t.Fatal("申请采用前不得修改原页面或引用")
			return nil
		},
	})
	input := dto.WritingInput{
		ClientRequestID: uuid.NewString(), Mode: "review", Subject: page.Title, Scene: "seo-page", PageID: page.ID, BaseRevision: snapshot.Page(page),
		PartCount: 1, Budget: 3, Blocks: []dto.WritingBlock{{ID: "W1.1", Kind: "paragraph", Text: rule.Conclusion}},
		SEO: dto.WritingSEO{Title: page.MetaTitle},
	}
	task, err := svc.StartWriting(ctx, 3, input)
	if err != nil {
		t.Fatal(err)
	}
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

	verify := func(uid, revision uint64, want error) {
		t.Helper()
		got, err := svc.VerifyWriting(ctx, uid, id, revision, []string{"body"})
		if err != want || err == nil && (got.BaseRevision != input.BaseRevision || got.AdoptionRevision == "") {
			t.Fatalf("采用凭据结果 %v, 预期 %v", err, want)
		}
	}
	step("continue", 0)
	restored, err := svc.ReviewProgress(ctx, 3, id)
	if err != nil || restored.Original || restored.SEO != input.SEO || len(restored.Blocks) != 1 {
		t.Fatal("恢复后编辑稿内容发生变化", err)
	}
	verify(3, rev(), ai.ErrConflict)
	step("continue", 0)
	verify(3, rev(), ai.ErrConflict)
	step("continue", 0)
	if task.State != "failed" || !task.BodyApproved || task.Stage != "seo" {
		t.Fatalf("预期仅 SEO 失败 %+v", task)
	}
	verify(4, rev(), ai.ErrNotFound)
	verify(3, rev()-1, ai.ErrConflict)
	enabled = false
	verify(3, rev(), ErrDenied)
	enabled = true
	live.page.MetaDescription = "描述有变动"
	verify(3, rev(), ai.ErrConflict)
	live.page = page
	live.page.Content = "<p>另一个版本。</p>"
	verify(3, rev(), ai.ErrConflict)
	live.page = page
	live.version.Withdrawn = true
	verify(3, rev(), ai.ErrConflict)
	live.version.Withdrawn = false
	verify(3, rev(), nil)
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
		t.Fatal("编辑稿仅正文通过后仍应能重试 SEO", task)
	}
	verify(3, rev(), nil)
	expired, err := svc.tasks.Lock(3, id)
	if err != nil {
		t.Fatal(err)
	}
	expired.Expires = time.Now().Add(-time.Second)
	expired.Unlock()
	verify(3, rev(), ai.ErrNotFound)
}
