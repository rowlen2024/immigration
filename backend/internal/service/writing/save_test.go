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
	"mygo-immigration/backend/internal/service/snapshot"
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

// Create 拒绝为已有底稿另建页面。
func (s *adoptionStore) Create(*dto.CreatePageRequest) (*model.Page, error) {
	panic("未预期的新建页面")
}

// Update 检查页面更新只使用由凭证绑定的版本。
func (s *adoptionStore) Update(id uint64, req dto.UpdatePageRequest) (*model.Page, error) {
	if id != s.page.ID || req.BaseRevision != snapshot.Page(s.page) {
		return nil, ai.ErrConflict
	}
	s.events = append(s.events, "保存")
	page := s.page
	page.Title = req.Title
	page.Content = req.Content
	return &page, nil
}

// TestWritingAdoptionTransaction 模拟锁前依据有效、锁内被撤回，验证失败不能写入且重试必须重新核验。
func TestWritingAdoptionTransaction(t *testing.T) {
	t.Run("优化后采用", func(t *testing.T) { checkWritingAdoptionTransaction(t, "optimize") })
	t.Run("手改复审后采用", func(t *testing.T) { checkWritingAdoptionTransaction(t, "review") })
}

// checkWritingAdoptionTransaction 验证两条路径均按送审稿件和复查后的依据保存。
func checkWritingAdoptionTransaction(t *testing.T, mode string) {
	t.Helper()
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
	var historyErr error
	replies := []string{
		`{"question":"适用范围","outline":["核对适用条件"],"references":[{"key":7}]}`,
		fmt.Sprintf(`{"article_title":%q,"blocks":[{"id":"B1","kind":"paragraph","text":%q}],"changes":[],"issues":[]}`, title, rule.Conclusion),
		fmt.Sprintf(`{"checks":[{"ref":"H1","text":%q,"verdict":"context","evidence_ids":[],"reason":"标题列出主题"},{"ref":"B1.S1","text":%q,"verdict":"supported","evidence_ids":["K7V1"],"reason":"范围和原文吻合"}],"issues":[]}`, title, rule.Conclusion),
	}
	// 人工修订稿只需策划、审核和 SEO 三次调用，不能要求模型生成新的候选正文。
	stages := []string{"plan", "optimize", "review"}
	if mode == "review" {
		replies = slices.Delete(replies, 1, 2)
		stages = slices.Delete(stages, 1, 2)
	}
	budget := len(stages) + 1
	svc := New(Dependencies{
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
			Complete: func(_ context.Context, run ai.Run, _ string, material string, parse func(string) (string, error)) (string, error) {
				run.Reserved()
				if !strings.Contains(material, `"stage":"`+stages[0]+`"`) || !strings.Contains(material, `"brief":"复核适用例外"`) ||
					!strings.Contains(material, `"materials":"青岚人才计划说明"`) {
					t.Fatalf("未按阶段携带修订材料 %s", material)
				}
				if stages[0] == "plan" && run.Skill.SkillKey != "writing-optimize" {
					t.Fatalf("旧稿策划使用错误技能 %s", run.Skill.SkillKey)
				}
				stages = stages[1:]
				answer := replies[0]
				replies = replies[1:]
				return parse(answer)
			},
			Generate: func(_ context.Context, run ai.Run) (seo.Result, error) {
				run.Reserved()
				if len(stages) != 0 || run.Input.Subject != title || run.Input.Excerpt != rule.Conclusion || len(run.Input.Extra.Policies) != 1 {
					t.Fatalf("SEO 未基于已审文章和依据 %+v", run.Input)
				}
				return seo.Result{Status: "keep"}, nil
			},
			RetryAt: func(uint64) time.Time { panic("不应触发限频") },
		},
		ActiveUser:     func(context.Context, uint64) bool { return true },
		Permissions:    func(uint64) ([]string, error) { return []string{"ai:seo", "ai:body", "pages:write", "pages:read"}, nil },
		Page:           func(context.Context, uint64) (model.Page, error) { return live.page, nil },
		Category:       func(context.Context, uint64, uint64) (ai.CategoryPreview, error) { panic("不应读取类目") },
		Projects:       func(context.Context, []uint64) ([]repository.AIProjectMaterial, error) { panic("不应读取项目") },
		Policies:       func(context.Context) Policies { return live },
		EmbeddingModel: func(context.Context) (string, error) { panic("单条候选不应重排") },
		QueueResearch:  func(context.Context, []string) { panic("已有证据不应入队") },
		AdoptionTime:   time.Now,
		Transaction: func(_ context.Context, save func(SaveTx) error) error {
			locked.events = nil
			return save(SaveTx{
				LockPolicies: func() error { locked.events = append(locked.events, "政策锁"); return nil },
				LockPage: func(uint64) (model.Page, error) {
					locked.events = append(locked.events, "页面锁")
					return locked.page, nil
				},
				Versions: &locked,
				Pages:    &locked,
				ReplaceRefs: func(id uint64, refs []model.PagePolicyRef) error {
					if id != locked.page.ID || len(refs) != 1 || refs[0].PolicyID != 7 || refs[0].Version != 1 {
						t.Fatalf("保存了错误引用 %+v", refs)
					}
					locked.events = append(locked.events, "替换引用")
					return nil
				},
				AddReviewEvent: func(event model.ArticleReviewEvent) error {
					want := model.ArticleReviewEvent{
						PageID: locked.page.ID, ActorID: 3, Digest: fmt.Sprintf("%x", locked.page.ReviewDigest()),
						Action: "adopt", Result: "approved", Total: 2, Assessed: 2,
					}
					if event != want {
						t.Fatalf("整稿采用记录不符 %+v", event)
					}
					locked.events = append(locked.events, "登记历史")
					return historyErr
				},
			})
		},
	})
	input := dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            mode,
		Scene:           "seo-page",
		Subject:         title,
		Brief:           "复核适用例外",
		References:      "青岚人才计划说明",
		PageID:          live.page.ID,
		BaseRevision:    snapshot.Page(live.page),
		Budget:          budget,
		Blocks: []dto.WritingBlock{{
			ID:   "B1",
			Kind: "paragraph",
			Text: rule.Conclusion,
		}},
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
	if task.State != "done" || !task.BodyApproved || task.ArticleTitle != input.Subject || !slices.Equal(task.Blocks, input.Blocks) {
		t.Fatalf("送审稿与通过核验的内容不一致 %+v", task)
	}
	adoption, err := svc.VerifyWriting(ctx, 3, task.TaskID, rev, []string{"body"})
	if err != nil {
		t.Fatal(err)
	}
	save := func() error {
		_, err := svc.SaveWritingPage(ctx, 3, live.page.ID, dto.UpdatePageRequest{
			AIAdoption:   &adoption,
			BaseRevision: "不可使用请求中的替换版本",
			Title:        title,
			Content:      live.page.Content,
		})
		return err
	}
	if err := save(); err != ai.ErrConflict || !slices.Equal(locked.events, []string{"政策锁", "页面锁", "复核"}) {
		t.Fatalf("锁内政策撤回后仍继续写入 %v %v", locked.events, err)
	}
	locked.version.Withdrawn = false
	historyErr = fmt.Errorf("历史写入失败，必须回滚整稿和引用")
	if err := save(); err != historyErr {
		t.Fatalf("记录失败后未回滚 %v", err)
	}
	historyErr = nil
	if err := save(); err != nil || !slices.Equal(locked.events, []string{"政策锁", "页面锁", "复核", "保存", "替换引用", "登记历史"}) {
		t.Fatalf("采用顺序错误 %v %v", locked.events, err)
	}
	if err := save(); err != ai.ErrConflict {
		t.Fatalf("已保存凭证可重复使用 %v", err)
	}
}
