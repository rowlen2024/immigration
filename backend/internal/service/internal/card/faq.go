//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  常见问题公开字段
//
//  Date: 2026-12-23
//  Author: mixlinker

package card

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// FAQ 生成常见问题与站内搜索共用的问答展示字段。
func FAQ(f *model.FAQ) dto.FAQItem {
	return dto.FAQItem{
		ID:        f.ID,
		Question:  f.Question,
		Answer:    f.Answer,
		ProjectID: f.ProjectID,
		IsGlobal:  f.IsGlobal,
	}
}
