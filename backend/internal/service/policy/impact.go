//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面引用影响范围与复审处理
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// ReviewPages 在同一事务中查询单项政策影响，或按工作台给定的文章范围复查全部引用。
func (s *Service) ReviewPages(ctx context.Context, id, version uint64, filter dto.PolicyReviewFilter, page, size int) (dto.PolicyList[dto.PolicyPageReview], error) {
	var out dto.PolicyList[dto.PolicyPageReview]
	status := filter.Status
	if id > 0 && status != "" || id == 0 && version > 0 || !slices.Contains([]string{"", "untracked", evidence.Review, evidence.Revise}, status) {
		return out, ai.ErrBadRequest
	}
	q := repository.PolicyReviewsQuery{
		PolicyID:  id,
		Version:   version,
		Today:     evidence.Day(time.Now()),
		Page:      page,
		Size:      size,
		Status:    status,
		PageIDs:   filter.IDs,
		Published: filter.Published,
	}
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if version != 0 {
			if _, err := r.Version(id, version); err != nil {
				return policyError(err)
			}
		} else if id != 0 {
			if _, err := r.Get(id, false); err != nil {
				return policyError(err)
			}
		}
		var err error
		out, err = r.ReviewPages(q, func(rows []model.Page, refs []model.PagePolicyRef, versions []repository.VersionState) []dto.PolicyPageReview {
			return evidence.ClassifyPages(q, rows, refs, versions)
		})
		return err
	})
	return out, err
}

// ConfirmPageSEOReview 在页面版本及整页引用均仍符合单独复核条件时记录人工确认。
func (s *Service) ConfirmPageSEOReview(ctx context.Context, actor, id uint64, revision string) error {
	return s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		// 遵循整稿采用的加锁顺序。政策库为空时也可能已有不含政策主张的已审文章。
		if err := r.LockRelease(); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		page, err := r.LockReviewPage(id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &ai.Error{
				Code:    404,
				Message: "复核页面不存在",
			}
		}
		if err != nil {
			return err
		}
		refs, versions, err := r.ReviewData([]uint64{id}, 0, 0)
		if err != nil {
			return err
		}
		// 不接受单项政策的局部结论；重新汇总所有引用，避免确认时抹去撤回、修订或其他待核原因。
		q := repository.PolicyReviewsQuery{Today: evidence.Day(time.Now())}
		item := evidence.ClassifyPages(q, []model.Page{page}, refs, versions)[0]
		if item.SEOReview == nil || item.SEOReview.BaseRevision != revision {
			return ai.ErrConflict
		}
		return r.SaveSEOReview(page, actor)
	})
}
