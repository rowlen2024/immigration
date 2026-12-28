//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策发布、选证、写作审校和采用保存集成测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/service/writing"
	"mygo-immigration/backend/internal/servicetest"
)

// writingProbe 通过写作服务的公开任务操作核对政策变化，只替换账号和模型调用。
type writingProbe struct {
	// service 复用生产的检索、复验、审核及页面保存流程。
	service *writing.Service
	// task 是最近一次执行所返回的任务版本。
	task dto.WritingTask
	// catalogue 保存策划提示词实际提供的政策范围。
	catalogue []repository.WritingScope
	// reply 为当前阶段的模型返回内容。
	reply string
}

// newWritingProbe 为新稿和编辑稿复审共用生产仓储和模拟模型。
func newWritingProbe(t *testing.T, repos *repository.Repository, subject string, id uint64) *writingProbe {
	t.Helper()
	probe := &writingProbe{}
	deps := writing.BindRepositories(repos, writing.Dependencies{
		Permissions: func(uint64) ([]string, error) {
			return []string{"ai:seo", "ai:body", "pages:write", "pages:read"}, nil
		},
		Category: func(context.Context, uint64, uint64) (ai.CategoryPreview, error) {
			t.Fatal("公开政策材料不应调用类目预览")
			return ai.CategoryPreview{}, nil
		},
		QueueResearch: func(ctx context.Context, questions []string) {
			QueueResearch(repos.Policies.ForRequest(ctx), questions)
		},
		AdoptionTime: time.Now,
	})
	deps.Models.RetryAt = func(uint64) time.Time { return time.Time{} }
	deps.ActiveUser = func(context.Context, uint64) bool { return true }
	deps.Models.Settings = func(context.Context) (model.AISettings, error) {
		return model.AISettings{Enabled: true}, nil
	}
	deps.Models.Skills = func(_ context.Context, keys []string) (map[string]model.AISkillVersion, error) {
		versions := make(map[string]model.AISkillVersion, len(keys))
		for _, key := range keys {
			versions[key] = model.AISkillVersion{
				SkillKey: key,
				Version:  1,
			}
		}
		return versions, nil
	}
	deps.EmbeddingModel = func(context.Context) (string, error) { return "", nil }
	deps.Models.Generate = func(_ context.Context, run ai.Run) (seo.Result, error) {
		run.Reserved()
		return seo.Result{Status: "keep"}, nil
	}
	deps.Models.Complete = func(_ context.Context, run ai.Run, _ string, user string, parse func(string) (string, error)) (string, error) {
		run.Reserved()
		if probe.task.Stage == "plan" {
			var input struct {
				// Catalogue 为模型可见的策划目录。
				Catalogue []repository.WritingScope `json:"catalogue"`
			}
			if err := json.Unmarshal([]byte(user), &input); err != nil {
				t.Fatal(err)
			}
			probe.catalogue = input.Catalogue
			refs := []map[string]uint64{}
			if slices.ContainsFunc(input.Catalogue, func(row repository.WritingScope) bool { return row.PolicyID == id }) {
				refs = append(refs, map[string]uint64{"key": id})
			}
			body, err := json.Marshal(map[string]any{
				"question":   subject,
				"outline":    []string{"适用范围与条件"},
				"references": refs,
			})
			if err != nil {
				t.Fatal(err)
			}
			return parse(string(body))
		}
		var in struct{ Batch string }
		if err := json.Unmarshal([]byte(user), &in); err != nil {
			t.Fatal(err)
		}
		return parse(strings.ReplaceAll(probe.reply, "TAG", in.Batch))
	}
	probe.service = writing.New(deps)
	return probe
}

// probeWritingPolicy 完成一次真实选证；未命中时由模型明确返回空候选。
func probeWritingPolicy(t *testing.T, repos *repository.Repository, subject string, id uint64) *writingProbe {
	t.Helper()
	probe := newWritingProbe(t, repos, subject, id)
	task, err := probe.service.StartWriting(t.Context(), 7, dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            "create",
		Scene:           "seo-page",
		Subject:         subject,
		Budget:          4,
	})
	if err != nil {
		t.Fatal(err)
	}
	probe.task = task
	probe.step(t, "")
	return probe
}

// step 通过公开接口推进一个阶段，并断言模型输出可被正式解析器消费。
func (p *writingProbe) step(t *testing.T, reply string) {
	t.Helper()
	rev, err := strconv.ParseUint(p.task.Revision, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	p.reply = reply
	task, err := p.service.StepWriting(t.Context(), 7, p.task.TaskID, rev, "continue", 0)
	if err != nil || task.State == "failed" {
		t.Fatalf("写作阶段 %s 返回 %+v，错误 %v", p.task.Stage, task, err)
	}
	p.task = task
}

// revalidate 让实际任务读取入口重新核对已绑定版本。
func (p *writingProbe) revalidate(t *testing.T) error {
	t.Helper()
	_, err := p.service.GetWriting(t.Context(), 7, p.task.TaskID)
	return err
}

// TestWritingEvidenceMySQL 贯通真实发布、选证、审校、保存与撤回，所有模型回复均来自测试替身。
func TestWritingEvidenceMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repos := repository.New(tx)
	repo := repos.Policies
	svc := New(repo)
	rule := examplePolicy()
	rule.Program = "青岚人才计划"
	rule.Conditions = "保证人持有效签证"
	rule.Exceptions = "事先取得许可者除外"
	rule.Conclusion = "青岚人才计划规定，保证人持有效签证时，受养人不得受雇，事先取得许可者除外。"
	rule.Sources[0].Quote = rule.Conclusion
	const uid = uint64(7)
	row, err := svc.Create(ctx, uid, dto.PolicyCreate{
		Key:   "proof-" + uuid.NewString(),
		Draft: &rule,
	})
	if err != nil {
		t.Fatal(err)
	}
	const subject = "香港青岚人才计划受养人就业要求"
	edit := func(action string, target uint64) {
		t.Helper()
		var err error
		row, err = svc.Edit(ctx, uid, row.ID, action, dto.PolicyEdit{
			BaseVersion:   row.BaseVersion,
			DraftRevision: row.DraftRevision,
			Reviewed:      true,
			Reason:        "隔离测试",
			TargetVersion: target,
		})
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	scopes := func(want int) *writingProbe {
		t.Helper()
		p := probeWritingPolicy(t, repos, subject, row.ID)
		count := 0
		for _, v := range p.catalogue {
			if v.PolicyID == row.ID {
				count++
				if v.Scope != rule.Scope {
					t.Fatalf("范围错误 %+v", v)
				}
			}
		}
		if count != want || len(p.task.Evidence) != want {
			t.Fatalf("目录和任务证据不符 %+v %+v", p.catalogue, p.task.Evidence)
		}
		return p
	}
	scopes(0)
	edit("submit", 0)
	scopes(0)
	edit("publish", 0)
	p := scopes(1)
	proof := p.task.Evidence[0]
	if proof.ID != fmt.Sprintf("K%dV1", row.ID) || proof.Conclusion != rule.Conclusion {
		t.Fatal(proof)
	}
	p.step(t, fmt.Sprintf(`{"article_title":%q,"blocks":[{"id":"B1","kind":"paragraph","text":%q}],"changes":[],"issues":[]}`, subject, rule.Conclusion))
	if len(p.task.Evidence) != 1 {
		t.Fatalf("产生草稿后证据丢失 %+v", p.task)
	}
	if err := p.revalidate(t); err != nil {
		t.Fatal(err)
	}
	p.step(t, fmt.Sprintf(`{"batch":"TAG","context":[1],"supported":[{"n":2,"evidence_ids":[%q]}],"issues":[],"next":"complete"}`, proof.ID))
	if !p.task.BodyApproved || p.task.Coverage == nil || p.task.Coverage.Status != "supported" {
		t.Fatalf("审核失败 %+v", p.task)
	}
	p.step(t, "")
	adoption, err := p.service.VerifyWriting(ctx, uid, p.task.TaskID, 9, []string{"body"})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := p.service.SaveWritingPage(ctx, uid, 0, dto.UpdatePageRequest{
		AIAdoption: &adoption,
		Title:      subject,
		Slug:       uuid.NewString(),
		PageType:   "default",
		Content:    "<p>" + rule.Conclusion + "</p>",
		Status:     "draft",
	})
	if err != nil {
		t.Fatal(err)
	}
	var links []model.PagePolicyRef
	if err := tx.Where("page_id=?", saved.ID).Find(&links).Error; err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].PolicyID != row.ID || links[0].Version != 1 || links[0].Quote == "" {
		t.Fatalf("页面引用不符 %+v", links)
	}
	impact := func(want string) {
		t.Helper()
		versions, err := repo.ImpactVersions([]uint64{row.ID})
		if err != nil {
			t.Fatal(err)
		}
		items := evidence.ClassifyPages(repository.PolicyReviewsQuery{Today: evidence.Day(row.Current.PublishedAt)}, []model.Page{*saved}, links, versions)
		if len(items) != 1 || items[0].Status != want {
			t.Fatalf("impact: %+v want %s", items, want)
		}
	}
	impact(evidence.Unchanged)
	edit("withdraw", 1)
	impact(evidence.Review)
	scopes(0)
	if err := p.revalidate(t); err != ai.ErrConflict {
		t.Fatalf("withdrawn receipt: %v", err)
	}
}

// 编辑稿即使与已发布的正文完全一致，复审和申请采用凭据也不能改页面或登记原文通过。
func TestWritingDraftReviewIsReadOnlyMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repos := repository.New(tx)
	article := model.Page{
		Title:           "交流活动如何准备",
		Slug:            uuid.NewString(),
		Status:          "published",
		PageType:        "news",
		Content:         `<p><strong> 先把活动记录按时间整理好。</strong></p><img src="/uploads/example.jpg">`,
		MetaTitle:       "活动记录",
		MetaDescription: "交流活动的准备工作",
	}
	if err := tx.Create(&article).Error; err != nil {
		t.Fatal(err)
	}
	load := func() model.Page {
		t.Helper()
		page, err := repos.Page.WritingPage(ctx, article.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	before := load()
	base := snapshot.Page(before)
	p := newWritingProbe(t, repos, before.Title, 0)
	task, err := p.service.StartWriting(ctx, 7, dto.WritingInput{
		ClientRequestID: uuid.NewString(), BaseRevision: base, PageID: article.ID, Mode: "review",
		Scene: "seo-news", Subject: before.Title, PartCount: 1, Budget: 3,
		Blocks: []dto.WritingBlock{{ID: "W1.1", Kind: "paragraph", Text: "先把活动记录按时间整理好。"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p.task = task
	p.step(t, "")
	p.step(t, `{"batch":"TAG","context":[1,2],"issues":[],"next":"complete"}`)
	p.step(t, "")
	rev, err := strconv.ParseUint(p.task.Revision, 10, 64)
	if err != nil || !p.task.BodyApproved || p.task.State != "done" {
		t.Fatalf("候选稿未通过审核 %+v %v", p.task, err)
	}
	for i := 0; i < 2; i++ {
		proof, err := p.service.VerifyWriting(ctx, 7, p.task.TaskID, rev, []string{"body"})
		if err != nil || proof.BaseRevision != base || proof.AdoptionRevision == "" {
			t.Fatal("候选稿未获得版本绑定凭证", err)
		}
		page := load()
		if snapshot.Page(page) != base || page.Content != article.Content || !page.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("候选稿复审修改了页面 %+v", page)
		}
		refs, _, err := repos.Policies.ReviewData([]uint64{article.ID}, 0, 0)
		if err != nil || len(refs) != 0 {
			t.Fatalf("未保存的候选稿写入了审核引用 %+v %v", refs, err)
		}
		var events int64
		if err := tx.Model(&model.ArticleReviewEvent{}).Where("page_id = ?", article.ID).Count(&events).Error; err != nil || events != 0 {
			t.Fatalf("候选稿不能直接登记为原文审核通过 %d %v", events, err)
		}
	}
}
