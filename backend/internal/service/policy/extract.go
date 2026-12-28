//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策提取前后原件授权和修订号核对
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/source"
)

// usablePolicySource 核对指定修订号与采集结果，并使用本次读取的授权清单。
func (cfg policySettings) usablePolicySource(row model.PolicySource, revision uint64) bool {
	return row.Revision == revision && row.CheckedAt != nil && row.AttemptedAt != nil && !row.CheckedAt.Before(*row.AttemptedAt) &&
		row.Status != "failed" && cfg.trustedURL(row.URL) && row.Material != ""
}

// DraftSource 在提取前和采纳建议前分别重读来源与配置，拒绝在途撤权和版本变化。
func (s *Service) DraftSource(ctx context.Context, id, revision uint64) (model.PolicySource, error) {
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
		return model.PolicySource{}, ai.ErrConflict
	}
	row.Material = policyfetch.PolicyText(row.Material)
	return row, nil
}
