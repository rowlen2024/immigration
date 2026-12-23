//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  评价头像变体
//
//  Date: 2026-12-23
//  Author: mixlinker

package card

import (
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/media"
)

// PopulateAvatars 为项目与评价列表中的每条评价填充头像图片变体。
func PopulateAvatars(items []model.Testimonial) {
	for i := range items {
		items[i].AvatarVariants = media.ResolveImageVariants(items[i].AvatarURL, media.UploadContextTestimonial)
	}
}
