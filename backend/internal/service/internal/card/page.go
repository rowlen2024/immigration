//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  关联页面卡片
//
//  Date: 2026-12-23
//  Author: mixlinker

package card

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/media"
)

// RelatedPages 返回搜索结果、项目资讯与页面相关推荐所需的展示字段。
func RelatedPages(pages []model.Page) []dto.RelatedPage {
	items := make([]dto.RelatedPage, 0, len(pages))
	for _, page := range pages {
		items = append(items, dto.RelatedPage{
			ID:                 page.ID,
			Title:              page.Title,
			Slug:               page.Slug,
			CoverImage:         page.CoverImage,
			CoverImageVariants: media.ResolveImageVariants(page.CoverImage, media.UploadContextPageCover),
			CreatedAt:          page.CreatedAt,
		})
	}
	return items
}
