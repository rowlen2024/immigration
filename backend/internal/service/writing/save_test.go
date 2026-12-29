//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  采用 SEO 建议时的事务顺序、锁内复核和凭证重试测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
)

// adoptionStore 模拟读取、锁定底稿和提交页面的事务。
type adoptionStore struct {
	// page 是加锁前读取的底稿。
	page model.Page
	// readErr 模拟任务复验读取底稿失败。
	readErr error
	// locked 是进入事务时读到的底稿。
	locked model.Page
	// writes 为实际进入页面写入步骤的次数。
	writes int
}

// Create 模拟页面创建后的保存结果。
func (s *adoptionStore) Create(req *dto.CreatePageRequest) (*model.Page, error) {
	s.writes++
	return &model.Page{
		ID:              10,
		Title:           req.Title,
		Content:         req.Content,
		PageType:        req.PageType,
		MetaTitle:       req.MetaTitle,
		MetaDescription: req.MetaDescription,
	}, nil
}

// UpdateWithOriginal 模拟页面服务的锁内版本检查，返回本次保存内容与原稿。
func (s *adoptionStore) UpdateWithOriginal(id uint64, req dto.UpdatePageRequest) (*model.Page, model.Page, error) {
	if id == 0 || id != s.locked.ID {
		return nil, model.Page{}, gorm.ErrRecordNotFound
	}
	if req.BaseRevision != snapshot.Page(s.locked) {
		return nil, model.Page{}, page.ErrPageConflict
	}
	s.writes++
	return &model.Page{
		ID:              id,
		Title:           req.Title,
		Content:         req.Content,
		PageType:        req.PageType,
		MetaTitle:       req.MetaTitle,
		MetaDescription: req.MetaDescription,
	}, s.locked, nil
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
			Generate: func(context.Context, ai.Run) (seo.Result, error) {
				panic("未预期的 SEO 调用")
			},
			RetryAt: func(uint64) time.Time { panic("不应触发限频") },
		},
		ActiveUser:   func(context.Context, uint64) bool { return true },
		Permissions:  func(uint64) ([]string, error) { return []string{"ai:seo", "pages:write", "pages:read"}, nil },
		Page:         func(context.Context, uint64) (*model.Page, error) { return &live.page, live.readErr },
		Category:     func(context.Context, uint64, uint64) (ai.CategoryPreview, error) { panic("不应读取类目") },
		AdoptionTime: time.Now,
		Transaction: func(context.Context, func(Pages) error) error {
			panic("未预期的保存事务")
		},
	}
}

// TestWritingAdoptionTransaction 验证新建与已有页面均按复验字段保存，事务失败时可重试。
func TestWritingAdoptionTransaction(t *testing.T) {
	for _, id := range []uint64{0, 10} {
		ctx := t.Context()
		live := &adoptionStore{
			page: model.Page{
				ID:       id,
				Title:    "文件归档",
				PageType: "default",
				Content:  "<p>先核对在职证明，再整理工资记录。</p>",
			},
		}
		live.locked = live.page
		now := time.Now()
		deps := writingTestDependencies(live)
		deps.AdoptionTime = func() time.Time { return now }
		deps.Models.Generate = func(_ context.Context, run ai.Run) (seo.Result, error) {
			run.Reserved()
			return seo.Result{
				Status: "suggested",
				Suggestion: &seo.Suggestion{
					Title:       "归档前如何核对在职证明",
					Description: "按顺序整理在职证明与工资记录。",
				},
				Apply: &seo.Apply{
					Description: seo.Decision{
						Allowed: true,
					},
					Both: seo.Decision{
						Allowed: true,
					},
				},
			}, nil
		}
		deps.Transaction = func(_ context.Context, save func(Pages) error) error {
			return save(live)
		}
		svc := New(deps)
		in := dto.WritingInput{
			ClientRequestID: uuid.NewString(),
			PageID:          id,
			Mode:            "seo",
			Scene:           "seo-page",
			Subject:         live.page.Title,
			Budget:          1,
			SEO: dto.WritingSEO{
				Body: "先核对在职证明，再整理工资记录。",
			},
		}
		if id != 0 {
			in.BaseRevision = snapshot.Page(live.page)
		}
		task, err := svc.StartWriting(ctx, 3, in)
		if err != nil {
			t.Fatal(err)
		}
		task, err = svc.StepWriting(ctx, 3, task.TaskID, 1, "continue", 0)
		if err != nil || task.State != "done" || task.Revision != "3" {
			t.Fatal("生成 SEO 失败", task, err)
		}
		for _, fields := range [][]string{nil, {"body"}, {"description", "description"}, {"title"}, {"title", "description", "body"}} {
			if _, err := svc.VerifyWriting(ctx, 3, task.TaskID, 3, fields); err != ai.ErrConflict {
				t.Fatalf("接受了不可采用的字段 %v，错误为 %v", fields, err)
			}
		}
		// verify 复验相同的 SEO 组合，换发采用凭证。
		verify := func() dto.WritingAdoption {
			t.Helper()
			proof, err := svc.VerifyWriting(ctx, 3, task.TaskID, 3, []string{"title", "description"})
			if err != nil {
				t.Fatal(err)
			}
			return proof
		}
		proof := verify()
		req := dto.UpdatePageRequest{
			Title:           live.page.Title,
			Content:         live.page.Content,
			PageType:        live.page.PageType,
			MetaTitle:       task.SEO.Suggestion.Title,
			MetaDescription: task.SEO.Suggestion.Description,
			AIAdoption:      &proof,
		}
		// save 使用当前凭证和页面字段尝试保存。
		save := func() error {
			_, err := svc.SaveWritingPage(ctx, 3, id, req)
			return err
		}
		now = now.Add(15 * time.Minute)
		if err := save(); err != ai.ErrConflict || live.writes != 0 {
			t.Fatal("采用凭证过期仍可写入", err)
		}
		proof = verify()
		proof.Fields[0] = "body"
		if err := save(); err != ai.ErrConflict || live.writes != 0 {
			t.Fatal("采用凭证中的字段被替换后仍可写入", err)
		}
		proof.Fields[0] = "title"
		if id != 0 {
			live.readErr = gorm.ErrRecordNotFound
			if _, err := svc.VerifyWriting(ctx, 3, task.TaskID, 3, proof.Fields); err != ai.ErrConflict {
				t.Fatal("已删除的底稿应使复验失效", err)
			}
			live.readErr = errors.New("读取底稿失败")
			if _, err := svc.VerifyWriting(ctx, 3, task.TaskID, 3, proof.Fields); !errors.Is(err, live.readErr) {
				t.Fatal("底稿读取故障被误报为版本冲突", err)
			}
			// 保存直接使用锁内原稿，不再读取锁外底稿，也不能信任普通表单版本。
			req.BaseRevision = "与凭证无关的表单版本"
			live.locked.ID = 0
			if err := save(); err != ai.ErrConflict || live.writes != 0 {
				t.Fatal("锁内底稿不存在仍可写入", err)
			}
			live.locked = live.page
			live.locked.Title = "并发编辑"
			if err := save(); err != ai.ErrConflict || live.writes != 0 {
				t.Fatal("锁内底稿变化后仍可写入", err)
			}
			live.locked = live.page
		}
		req.MetaTitle += "已修改"
		if err := save(); err != ai.ErrConflict {
			t.Fatal("改动后的标题不能使用原凭证", err)
		}
		req.MetaTitle = task.SEO.Suggestion.Title
		if err := save(); err != nil {
			t.Fatal("保存失败", err)
		}
		if err := save(); err != ai.ErrConflict {
			t.Fatal("重复保存已使用的凭证", err)
		}
	}
}

// TestWritingOriginalFieldRedaction 验证未替换字段只允许保留底稿已有的联系方式。
func TestWritingOriginalFieldRedaction(t *testing.T) {
	// stored 是底稿中含有网址的字段原值。
	const stored = "详情请见 https://example.org/guide"
	if !writingOriginalMatches(stored, "详情请见", stored) || writingOriginalMatches(stored, "其他主题", stored) || writingOriginalMatches(stored+"2", "详情请见", stored) {
		t.Fatal("未采用的原字段必须与脱敏预览及锁定版本对应")
	}
}
