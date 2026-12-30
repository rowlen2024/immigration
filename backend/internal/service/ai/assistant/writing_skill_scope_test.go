//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证 SEO 任务对通用规范和优化规则的版本依赖
//
//  Date: 2026-12-22
//  Author: mixlinker

package assistant

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/identity"
	"mygo-immigration/backend/internal/service/writing"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWritingSkillScopeMySQL 逐一切换生效技能，核对在途 SEO 任务的版本绑定。
func TestWritingSkillScopeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repos := repository.New(tx)
	models, g := seoTestGateway(t, repos.AI)
	rbac := identity.NewRBACService(repos.RBAC, repos.User)
	writer := writing.New(WritingDependencies(repos, models, rbac.EffectivePermissions, time.Now))
	// uid 是本测试事务内的 SEO 账号。
	const uid = 71942
	if err := tx.Create(&model.User{
		ID:       uid,
		Username: "scope-editor",
		Role:     "admin",
		Status:   1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	in := dto.WritingInput{
		ClientRequestID: uuid.NewString(),
		Mode:            "seo",
		Scene:           "seo-page",
		Budget:          1,
		Subject:         "文件归档准备",
	}
	start, err := writer.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	// 修改纠错版本不会改变 SEO 的执行依赖，也不要求 SEO 用户拥有技能权限。
	if err := tx.Exec("UPDATE ai_skills SET active_version=2 WHERE skill_key=?", skills.Correction).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = writer.GetWriting(ctx, uid, start.TaskID); err != nil {
		t.Fatal("纠错版本影响了 SEO 任务", err)
	}
	for _, key := range writingSkillOrder {
		// 使用与原版相同的规则，只改变已发布版本，排除材料和文案差异。
		var row model.AISkillVersion
		version := installedSkillVersions[key]
		if err := tx.Where("skill_key=? AND version=?", key, version).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		row.Version = version + 1
		if err := tx.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Exec("UPDATE ai_skills SET active_version=? WHERE skill_key=?", row.Version, key).Error; err != nil {
			t.Fatal(err)
		}
		_, err = writer.GetWriting(ctx, uid, start.TaskID)
		if err != ai.ErrConflict {
			t.Errorf("切换 %s 后结果错误 %v", key, err)
		}
		if err := tx.Exec("UPDATE ai_skills SET active_version=? WHERE skill_key=?", version, key).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Delete(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if len(g.calls) != 0 {
		t.Fatal("任务快照校验发起了模型调用")
	}
}

// TestLegacyDraftReadMySQL 核对旧稿展示及原测试凭证，只有主动保存 Markdown 才更新修订。
func TestLegacyDraftReadMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repos := repository.New(tx)
	s, g := seoTestGateway(t, repos.AI)
	ctx := t.Context()
	for _, key := range writingSkillOrder {
		d, err := s.Skill(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		row := model.AISkill{
			SkillKey:      key,
			ActiveVersion: d.ActiveVersion,
			BaseVersion:   d.ActiveVersion,
			DraftRevision: 5,
			Tests:         map[string]model.AITest{},
		}
		old := writingTemplates[key].rules
		old.Steps += "自定义内容"
		row.Draft = &old
		for _, sample := range d.Samples {
			row.Tests[sample.ID] = model.AITest{
				TestID:        sample.ID,
				Passed:        true,
				ActiveVersion: d.ActiveVersion,
				DraftRevision: 5,
				Dependencies:  d.Dependencies,
				SuiteVersion:  writingSuiteVersion,
				UpdatedAt:     time.Now(),
			}
		}
		row.UpdatedAt = time.Now()
		if err := repos.AI.UpdateSkill(&row); err != nil {
			t.Fatal(err)
		}
		view, err := s.Skill(ctx, key)
		if err != nil || view.Draft == nil || *view.Draft != old.Document() || len(view.Tests) != 3 || view.DraftRevision != 5 {
			t.Fatal("展示旧草稿时改变了凭证", key, err)
		}
		var count int64
		if err := tx.Raw("SELECT COUNT(*) FROM ai_skills WHERE skill_key=? AND JSON_LENGTH(draft)=4 AND draft_revision=5 AND JSON_LENGTH(tests)=3", key).Scan(&count).Error; err != nil || count != 1 {
			t.Fatal("查看时写回了旧稿", key, err)
		}
		req := dto.AIDraftRequest{
			Action:        "save",
			ActiveVersion: d.ActiveVersion,
			DraftRevision: &view.DraftRevision,
			Rules:         view.Draft,
		}
		req.Rules.Markdown += "\n> 仅供示例"
		next, err := s.ChangeDraft(ctx, 8, key, req)
		if err != nil || next.DraftRevision != 6 || len(next.Tests) != 0 || *next.Draft != *req.Rules {
			t.Fatal("转换后草稿或凭证错误", key, err)
		}
		req.DraftRevision = &next.DraftRevision
		req.Rules = &old
		if _, err := s.ChangeDraft(ctx, 8, key, req); err == nil {
			t.Fatal("旧表单覆盖了 Markdown")
		}
	}
	if len(g.calls) != 0 {
		t.Fatal("编辑触发了模型调用")
	}
}
