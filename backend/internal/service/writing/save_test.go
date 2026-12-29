//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作采用的事务顺序、锁内复核和凭证重试测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// adoptionStore 区分请求读和事务内读到的版本，并记录锁和落库的顺序。
type adoptionStore struct {
	// page 为当前编辑底稿。
	page model.Page
	// version 为当前读视图中的政策版本。
	version repository.VersionState
	// events 记录本次流程使用的仓储方法。
	events []string
}

// WritingCatalogue 只提供本次测试明确使用的政策。
func (s *adoptionStore) WritingCatalogue() ([]repository.VersionState, error) {
	return []repository.VersionState{s.version}, nil
}

// ImpactVersions 记录完整版本核对发生的时点。
func (s *adoptionStore) ImpactVersions(ids []uint64) ([]repository.VersionState, error) {
	if !slices.Equal(ids, []uint64{s.version.PolicyID}) {
		return nil, fmt.Errorf("引用编号异常 %v", ids)
	}
	s.events = append(s.events, "复核")
	return []repository.VersionState{s.version}, nil
}

// Create 记录新稿的保存顺序。
func (s *adoptionStore) Create(req *dto.CreatePageRequest) (*model.Page, error) {
	s.events = append(s.events, "保存")
	page := s.page
	page.Title = req.Title
	page.Content = req.Content
	return &page, nil
}

// Update 拒绝将创作任务用于修改已有文章。
func (s *adoptionStore) Update(uint64, dto.UpdatePageRequest) (*model.Page, error) {
	panic("未预期的页面更新")
}

// writingTestDependencies 注入完整的测试依赖，具体用例只开放预期发生的模型调用与保存事务。
func writingTestDependencies(live *adoptionStore) Dependencies {
	return Dependencies{
		Models: Models{
			Settings: func(context.Context) (model.AISettings, error) { return model.AISettings{Enabled: true}, nil },
			Skills: func(_ context.Context, keys []string) (map[string]model.AISkillVersion, error) {
				versions := make(map[string]model.AISkillVersion, len(keys))
				for _, key := range keys {
					versions[key] = model.AISkillVersion{
						SkillKey: key,
						Version:  1,
					}
				}
				return versions, nil
			},
			Complete: func(context.Context, ai.Run, string, string, func(string) (string, error)) (string, error) {
				panic("未预期的写作调用")
			},
			Generate: func(context.Context, ai.Run) (seo.Result, error) {
				panic("未预期的 SEO 调用")
			},
			RetryAt: func(uint64) time.Time { panic("不应触发限频") },
		},
		ActiveUser:     func(context.Context, uint64) bool { return true },
		Permissions:    func(uint64) ([]string, error) { return []string{"ai:seo", "ai:body", "pages:write", "pages:read"}, nil },
		Page:           func(context.Context, uint64) (model.Page, error) { return live.page, nil },
		Category:       func(context.Context, uint64, uint64) (ai.CategoryPreview, error) { panic("不应读取类目") },
		Projects:       func(context.Context, []uint64) ([]repository.AIProjectMaterial, error) { panic("不应读取项目") },
		Policies:       func(context.Context) Policies { return live },
		EmbeddingModel: func(context.Context) (string, error) { panic("未预期的重排") },
		QueueResearch:  func(context.Context, []string) { panic("未预期的政策补证") },
		AdoptionTime:   time.Now,
		Transaction: func(context.Context, func(SaveTx) error) error {
			panic("未预期的保存事务")
		},
	}
}

// TestWritingAdoptionTransaction 模拟锁前依据有效、锁内被撤回，验证失败不能写入且重试必须重新核验。
func TestWritingAdoptionTransaction(t *testing.T) {
	ctx := t.Context()
	rule := policytest.Example()
	rule.Program = "青岚人才计划"
	rule.Conditions = "保证人持有效签证"
	rule.Exceptions = "事先取得许可者除外"
	rule.Conclusion = "青岚人才计划规定，保证人持有效签证时，受养人不得受雇，事先取得许可者除外。"
	rule.Sources[0].Quote = rule.Conclusion
	const title = "香港青岚人才计划受养人就业要求"
	live := &adoptionStore{
		page: model.Page{
			ID:       10,
			Title:    title,
			Content:  "<p>" + rule.Conclusion + "</p>",
			PageType: "default",
		},
		version: policytest.Version(1, rule, evidence.ScopeIndex(rule.Scope)),
	}
	locked := *live
	locked.version.Withdrawn = true
	var refsErr error
	replies := []string{
		`{"question":"适用范围","outline":["核对适用条件"],"references":[{"key":7}]}`,
		fmt.Sprintf(`{"article_title":%q,"blocks":[{"id":"B1","kind":"paragraph","text":%q}],"changes":[],"issues":[]}`, title, rule.Conclusion),
		`{"batch":"TAG","context":[1],"supported":[{"n":2,"evidence_ids":["K7V1"]}],"issues":[],"next":"complete"}`,
	}
	stages := []string{"plan", "create", "review"}
	budget := len(stages) + 1
	deps := writingTestDependencies(live)
	deps.Models.Complete = func(_ context.Context, run ai.Run, _ string, material string, parse func(string) (string, error)) (string, error) {
		run.Reserved()
		if !strings.Contains(material, `"stage":"`+stages[0]+`"`) || !strings.Contains(material, `"brief":"复核适用例外"`) ||
			!strings.Contains(material, `"materials":"青岚人才计划说明"`) {
			t.Fatalf("未按阶段携带修订材料 %s", material)
		}
		if stages[0] == "plan" && run.Skill.SkillKey != "writing-create" {
			t.Fatalf("新稿策划使用错误技能 %s", run.Skill.SkillKey)
		}
		stages = stages[1:]
		answer := replies[0]
		replies = replies[1:]
		return parse(strings.ReplaceAll(answer, "TAG", testBatch(material)))
	}
	deps.Models.Generate = func(_ context.Context, run ai.Run) (seo.Result, error) {
		run.Reserved()
		if len(stages) != 0 || run.Input.Subject != title || run.Input.Body != rule.Conclusion || len(run.Input.Extra.Policies) != 1 {
			t.Fatalf("SEO 未基于已审文章和依据 %+v", run.Input)
		}
		return seo.Result{Status: "keep"}, nil
	}
	deps.Transaction = func(_ context.Context, save func(SaveTx) error) error {
		locked.events = nil
		return save(SaveTx{
			LockPolicies: func() error { locked.events = append(locked.events, "政策锁"); return nil },
			LockPage: func(uint64) (model.Page, error) {
				panic("新稿不应锁定已有页面")
			},
			Versions: &locked,
			Pages:    &locked,
			ReplaceRefs: func(id uint64, refs []model.PagePolicyRef) error {
				if id != locked.page.ID || len(refs) != 1 || refs[0].PolicyID != 7 || refs[0].Version != 1 {
					t.Fatalf("保存了错误引用 %+v", refs)
				}
				locked.events = append(locked.events, "替换引用")
				return refsErr
			},
		})
	}
	svc := New(deps)
	input := dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            "create",
		Scene:           "seo-page",
		Subject:         title,
		Brief:           "复核适用例外",
		References:      "青岚人才计划说明",
		Budget:          budget,
	}
	task, err := svc.StartWriting(ctx, 3, input)
	if err != nil {
		t.Fatal(err)
	}
	var rev uint64 = 1
	for i := 0; i < budget; i++ {
		task, err = svc.StepWriting(ctx, 3, task.TaskID, rev, "continue", 0)
		if err != nil || task.State == "failed" || task.State == "needs_review" {
			t.Fatalf("阶段版本 %d 处理失败 %+v %v", rev, task, err)
		}
		rev += 2
	}
	if task.State != "done" || !task.BodyApproved || task.ArticleTitle != input.Subject || len(task.Blocks) != 1 || task.Blocks[0].Text != rule.Conclusion {
		t.Fatalf("送审稿与通过核验的内容不一致 %+v", task)
	}
	adoption, err := svc.VerifyWriting(ctx, 3, task.TaskID, rev, []string{"body"})
	if err != nil {
		t.Fatal(err)
	}
	save := func() error {
		_, err := svc.SaveWritingPage(ctx, 3, 0, dto.UpdatePageRequest{
			AIAdoption: &adoption,
			Title:      title,
			Content:    live.page.Content,
		})
		return err
	}
	if err := save(); err != ai.ErrConflict || !slices.Equal(locked.events, []string{"政策锁", "复核"}) {
		t.Fatalf("锁内政策撤回后仍继续写入 %v %v", locked.events, err)
	}
	locked.version.Withdrawn = false
	refsErr = fmt.Errorf("引用写入失败，必须回滚整稿和引用")
	if err := save(); err != refsErr {
		t.Fatalf("记录失败后未回滚 %v", err)
	}
	refsErr = nil
	if err := save(); err != nil || !slices.Equal(locked.events, []string{"政策锁", "复核", "保存", "替换引用"}) {
		t.Fatalf("采用顺序错误 %v %v", locked.events, err)
	}
	if err := save(); err != ai.ErrConflict {
		t.Fatalf("已保存凭证可重复使用 %v", err)
	}
}
