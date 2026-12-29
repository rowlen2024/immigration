//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  按政策及版本查询历史引用的文章影响
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// ReviewPages 在同一事务中查询单项政策影响。
func (s *Service) ReviewPages(ctx context.Context, id, version uint64, page, size int) (dto.PolicyList[dto.PolicyPageReview], error) {
	var out dto.PolicyList[dto.PolicyPageReview]
	today := evidence.Day(time.Now())
	q := repository.PolicyReviewsQuery{
		PolicyID: id,
		Version:  version,
		Page:     page,
		Size:     size,
	}
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if version != 0 {
			if _, err := r.Version(id, version); err != nil {
				return policyError(err)
			}
		} else {
			if _, err := r.Get(id, false); err != nil {
				return policyError(err)
			}
		}
		var err error
		out, err = r.ReviewPages(q, func(rows []model.Page, refs []model.PagePolicyRef, versions []repository.VersionState) []dto.PolicyPageReview {
			return evidence.ClassifyPages(today, rows, refs, versions)
		})
		return err
	})
	return out, err
}
