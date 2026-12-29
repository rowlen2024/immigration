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
	"mygo-immigration/backend/internal/service/identity"
	"mygo-immigration/backend/internal/service/writing"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWritingSkillScopeMySQL 逐一切换生效技能，核对在途 SEO 任务的版本绑定。
func TestWritingSkillScopeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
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
