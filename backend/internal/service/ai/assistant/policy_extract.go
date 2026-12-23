//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策草稿的模型计量和技能版本复验
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"

	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
)

// ExtractPolicy 使用政策专用提示词和当前编辑的调用额度，避免依赖无关写作规则。
func (s *Service) ExtractPolicy(ctx context.Context, uid uint64, system, user string, parse func(string) (string, error)) (string, error) {
	cfg, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return "", err
	}
	versions, err := s.activeWritingSkills(ctx, skills.Policy())
	if err != nil {
		return "", err
	}
	run := ai.Run{
		User:     uid,
		Kind:     "body",
		Scene:    "policy-extract",
		Settings: cfg,
		Common:   versions[writingCommonSkill],
		Skill:    versions["writing-review"],
	}
	id, err := s.complete(ctx, run, system, user, parse)
	if err != nil {
		return "", err
	}
	if err := s.recheckPolicyRun(ctx, run); err != nil {
		return "", err
	}
	return id, nil
}

// recheckPolicyRun 在模型响应返回后复查计量绑定的版本，防止在途变更后采纳旧结果。
func (s *Service) recheckPolicyRun(ctx context.Context, run ai.Run) error {
	cfg, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return ai.ErrDisabled
	}
	if cfg.Version != run.Settings.Version {
		return ai.ErrConflict
	}
	return s.recheckPolicySkills(ctx, run)
}

// recheckPolicySkills 仅比较本次政策调用绑定的两个已发布版本。
func (s *Service) recheckPolicySkills(ctx context.Context, run ai.Run) error {
	active, err := s.activeWritingSkills(ctx, skills.Policy())
	if err != nil {
		return err
	}
	if active[writingCommonSkill].Version != run.Common.Version || active["writing-review"].Version != run.Skill.Version {
		return ai.ErrConflict
	}
	return nil
}
