//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  评价头像变体
//
//  Date: 2026-12-23
//  Author: mixlinker

package card

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/media"
)

// PopulateAvatars 为后台评价列表中的每条评价填充头像图片变体。
func PopulateAvatars(items []model.Testimonial) {
	for i := range items {
		items[i].AvatarVariants = media.ResolveImageVariants(items[i].AvatarURL, media.UploadContextTestimonial)
	}
}

// Testimonials 按查询顺序组装公开客户评价。
func Testimonials(rows []model.Testimonial) []dto.PublicTestimonial {
	items := make([]dto.PublicTestimonial, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicTestimonial{
			ID:             row.ID,
			ProjectID:      row.ProjectID,
			AvatarURL:      row.AvatarURL,
			Nickname:       row.Nickname,
			Rating:         row.Rating,
			Content:        row.Content,
			SortOrder:      row.SortOrder,
			CreatedAt:      row.CreatedAt,
			UpdatedAt:      row.UpdatedAt,
			AvatarVariants: media.ResolveImageVariants(row.AvatarURL, media.UploadContextTestimonial),
		}
	}
	return items
}
