//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  读取 SEO 技能版本和依赖
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"slices"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
)

// writingSuiteVersion 标识两项技能各覆盖三种 SEO 场景的发布套件。
const writingSuiteVersion = 5

// writingSkillOrder 仅包含同步测试和 SEO 生成的依赖。
var writingSkillOrder = skills.SEO()

// managedSkills 在 SEO 之外列出独立发布的政策纠错技能。
var managedSkills = append(skills.SEO(), skills.Correction)

// isWritingSkill 标识有内置 SEO 套件的技能。
func isWritingSkill(key string) bool {
	_, ok := writingTemplates[key]
	return ok
}

// activeWritingSkills 只读取本次业务流程绑定的技能，缺少任一指定版本即停止。
func (s *Service) activeWritingSkills(ctx context.Context, keys []string) (map[string]model.AISkillVersion, error) {
	rows, err := s.repo.ForRequest(ctx).ActiveSkillRules(keys)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.AISkillVersion, len(keys))
	for _, row := range rows {
		if !slices.Contains(keys, row.SkillKey) || row.Version == 0 || ai.ValidateRules(row.Rules) != nil {
			return nil, ai.ErrDisabled
		}
		out[row.SkillKey] = row
	}
	if len(out) != len(keys) {
		return nil, ai.ErrDisabled
	}
	return out, nil
}

// 初始规则来自数据库中安装的版本。这里仅保留展示信息和版本号。
var writingTemplates = map[string]struct {
	name, scope    string
	initialVersion uint64
}{
	skills.Common:       {name: "通用文案规范", scope: "三类 SEO 场景的通用文案规范", initialVersion: 1},
	skills.Optimization: {name: "SEO 优化", scope: "普通页面、新闻资讯、项目类目", initialVersion: 2},
}
