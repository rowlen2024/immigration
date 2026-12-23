//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证写作模式与技能快照的依赖矩阵
//
//  Date: 2026-12-22
//  Author: mixlinker

package assistant

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/identity"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/extraction"
	"mygo-immigration/backend/internal/service/writing"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWritingSkillScopeMySQL 逐一切换生效技能，核对在途任务和采用前复验的依赖。
func TestWritingSkillScopeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	models := New(repos.AI, &config.Config{})
	rbac := identity.NewRBACService(repos.RBAC, repos.User)
	writer := writing.New(WritingDependencies(repos, models, rbac.EffectivePermissions, time.Now))
	client, g := officialTestGateway(t, repos.Policies)
	models.vault = client.vault
	models.gateway = g
	// uid 是本测试事务内的写作账号。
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
	for _, mode := range []string{"seo", "create", "optimize"} {
		in := dto.WritingInput{
			ClientRequestID: uuid.NewString(),
			Mode:            mode,
			Scene:           "seo-page",
			Budget:          4,
			Subject:         "文件归档准备",
		}
		expected := []string{writingCommonSkill, "writing-seo"}
		if mode == "seo" {
			in.Budget = 1
		} else {
			expected = append(expected, "writing-"+mode, "writing-review", "writing-revise")
		}
		if mode == "optimize" {
			in.Blocks = []dto.WritingBlock{{
				ID:   "B1",
				Kind: "paragraph",
				Text: "文件按日期归档。",
			}}
		}
		start, err := writer.StartWriting(ctx, uid, in)
		if err != nil {
			t.Fatal(mode, err)
		}
		for _, key := range writingSkillOrder {
			// 使用与原版相同的规则，只改变已发布版本，排除材料和文案差异。
			var row model.AISkillVersion
			if err := tx.Where("skill_key=? AND version=1", key).Take(&row).Error; err != nil {
				t.Fatal(err)
			}
			row.Version = 2
			if err := tx.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			if err := tx.Exec("UPDATE ai_skills SET active_version=2 WHERE skill_key=?", key).Error; err != nil {
				t.Fatal(err)
			}
			_, err = writer.GetWriting(ctx, uid, start.TaskID)
			if slices.Contains(expected, key) && err != ai.ErrConflict || !slices.Contains(expected, key) && err != nil {
				t.Errorf("%s 切换 %s 后结果错误 %v", mode, key, err)
			}
			if err := tx.Exec("UPDATE ai_skills SET active_version=1 WHERE skill_key=?", key).Error; err != nil {
				t.Fatal(err)
			}
			if err := tx.Delete(&row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(g.requests) != 0 {
		t.Fatal("任务快照校验发起了模型调用")
	}
}

// TestPolicySkillScopeMySQL 验证固定提示词只绑定通用和审核，拒绝在途变更且不重复计量。
func TestPolicySkillScopeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	sources := officialTestSources(t)
	policies := repository.New(tx).Policies
	s, g := officialTestGateway(t, policies)
	ctx := t.Context()
	// editor 是使用独立个人日额度的提取账号。
	const editor = 71942
	if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key NOT IN ('writing-common','writing-review')").Error; err != nil {
		t.Fatal(err)
	}
	// accept 代表提取结果解析成功，验证调用链不依赖其他写作技能。
	accept := func(string) (string, error) { return "proposal", nil }
	if _, err := s.ExtractPolicy(ctx, editor, extraction.Instruction, "材料", accept); err != nil {
		t.Fatal(err)
	}
	settings := activeAutomation(t, policies)
	if out, err := s.AssessOfficial(ctx, settings, nil, sources, policytest.OfficialDay); err != nil || out.Action != "create" {
		t.Fatal(out, err)
	}
	// 第一轮已产生调用，第二轮前停用审核技能，不得发送第二次请求。
	g.onExtract = func() {
		if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key='writing-review'").Error; err != nil {
			t.Fatal(err)
		}
	}
	if out, err := s.AssessOfficial(ctx, settings, nil, sources, policytest.OfficialDay); err != ai.ErrDisabled || out.Action != "" || len(g.requests) != 4 {
		t.Fatal("停用审核后仍核验或采纳", out, err, len(g.requests))
	}
	if _, err := s.ExtractPolicy(ctx, editor, extraction.Instruction, "材料", accept); err != ai.ErrDisabled {
		t.Fatal("停用审核后仍提取", err)
	}
	if err := tx.Exec("UPDATE ai_skills SET active_version=1 WHERE skill_key='writing-review'").Error; err != nil {
		t.Fatal(err)
	}
	// 模型响应在途时替换通用规则版本，已付费的旧结果不能返回给编辑。
	_, err := s.ExtractPolicy(ctx, editor, extraction.Instruction, "材料", func(string) (string, error) {
		var row model.AISkillVersion
		if err := tx.Where("skill_key=? AND version=1", writingCommonSkill).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		row.Version = 2
		if err := tx.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Exec("UPDATE ai_skills SET active_version=2 WHERE skill_key=?", writingCommonSkill).Error; err != nil {
			t.Fatal(err)
		}
		return "proposal", nil
	})
	if err != ai.ErrConflict || len(g.requests) != 5 {
		t.Fatal("在途变更后采纳旧结果或额外调用", err, len(g.requests))
	}
	for uid, want := range map[uint64]int{
		editor: 2,
		0:      3,
	} {
		var calls int
		if err := tx.Raw("SELECT COALESCE(SUM(calls),0) FROM ai_daily_usage WHERE user_id=?", uid).Scan(&calls).Error; err != nil || calls != want {
			t.Fatal("调用计量不符", uid, calls, want, err)
		}
	}
}
