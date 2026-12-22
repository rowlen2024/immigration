package service

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/policy/source"
)

// usablePolicySource 核对指定修订号与采集结果，并使用本次读取的授权清单。
func (cfg policySettings) usablePolicySource(row model.PolicySource, revision uint64) bool {
	return row.Revision == revision && row.CheckedAt != nil && row.AttemptedAt != nil && !row.CheckedAt.Before(*row.AttemptedAt) &&
		row.Status != "failed" && cfg.trustedURL(row.URL) && row.Material != ""
}

// draftSource 在提取前和采纳建议前分别重读来源与配置，拒绝在途撤权和版本变化。
func (s *PolicyService) draftSource(ctx context.Context, id, revision uint64) (model.PolicySource, error) {
	r := s.repo.ForRequest(ctx)
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return model.PolicySource{}, err
	}
	row, err := r.Source(id)
	if err != nil {
		return model.PolicySource{}, policyError(err)
	}
	if !cfg.usablePolicySource(row, revision) || !source.Recent(row, time.Now()) {
		return model.PolicySource{}, aiConflict
	}
	return row, nil
}

// ExtractPolicy 使用政策专用提示词和当前编辑的调用额度，避免依赖无关写作规则。
func (s *AIService) ExtractPolicy(ctx context.Context, uid uint64, system, user string, parse func(string) (string, error)) (string, error) {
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
func (s *AIService) recheckPolicyRun(ctx context.Context, run ai.Run) error {
	cfg, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return aiDisabled
	}
	if cfg.Version != run.Settings.Version {
		return aiConflict
	}
	return s.recheckPolicySkills(ctx, run)
}

// recheckPolicySkills 仅比较本次政策调用绑定的两个已发布版本。
func (s *AIService) recheckPolicySkills(ctx context.Context, run ai.Run) error {
	active, err := s.activeWritingSkills(ctx, skills.Policy())
	if err != nil {
		return err
	}
	if active[writingCommonSkill].Version != run.Common.Version || active["writing-review"].Version != run.Skill.Version {
		return aiConflict
	}
	return nil
}
