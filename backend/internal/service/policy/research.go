//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  查询与关闭知识库的历史待补项
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// Research 分页查询尚未处理的历史待补项，仅展示仍可核验的原文。
func (s *Service) Research(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicyResearchItem], error) {
	out := dto.PolicyList[dto.PolicyResearchItem]{Items: []dto.PolicyResearchItem{}}
	r := s.repo.ForRequest(ctx)
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return out, err
	}
	rows, total, err := r.ResearchResults(page, size)
	if err != nil {
		return out, err
	}
	out.Total = total
	now := time.Now()
	for _, row := range rows {
		item := dto.PolicyResearchItem{
			ID:          row.ID,
			Question:    row.Question,
			Occurrences: row.Occurrences,
			UpdatedAt:   row.UpdatedAt,
		}
		src := row.Source
		if row.SourceID != 0 && row.SourceRevision == src.Revision && src.Enabled && source.Recent(src, now) && cfg.trustedURL(src.URL) && evidence.Text(row.Excerpt, 600) {
			item.SourceID, item.SourceRevision, item.SourceTitle, item.URL, item.Excerpt = row.SourceID, row.SourceRevision, src.Title, src.URL, row.Excerpt
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// ResolveResearch 按列表读取时的次数关闭待补项。
func (s *Service) ResolveResearch(ctx context.Context, id uint64, n int) error {
	if n < 1 {
		return ai.ErrBadRequest
	}
	ok, err := s.repo.ForRequest(ctx).ResolveResearch(id, n)
	if err != nil {
		return err
	}
	if !ok {
		return ai.ErrConflict
	}
	return nil
}
