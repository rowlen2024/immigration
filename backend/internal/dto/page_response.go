//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  公开文章列表和详情的响应字段
//
//  Date: 2026-12-22
//  Author: mixlinker

package dto

import (
	"time"

	"mygo-immigration/backend/internal/model"
)

// PageListItem 是官网文章列表的既有展示字段，含正文，不含后台底稿版本。
type PageListItem struct {
	ID                 uint64                            `json:"id"`                             // 页面编号。
	ProjectID          *uint64                           `json:"project_id"`                     // 旧版关联项目编号，未关联或项目不可见时为 null。
	Title              string                            `json:"title"`                          // 页面标题。
	Slug               string                            `json:"slug"`                           // 页面路径，支持多段。
	Content            string                            `json:"content"`                        // 列表保留原正文，详情补充图片展示属性。
	CoverImage         string                            `json:"cover_image"`                    // 封面原图地址。
	Tags               []string                          `json:"tags"`                           // 整理后的展示标签。
	CoverImageVariants map[string]model.ImageVariantInfo `json:"cover_image_variants,omitempty"` // 封面可用的图片规格。
	MetaTitle          string                            `json:"meta_title"`                     // 页面 SEO 标题。
	MetaDescription    string                            `json:"meta_description"`               // 页面 SEO 描述。
	Template           string                            `json:"template"`                       // 页面展示模板。
	PageType           string                            `json:"page_type"`                      // 普通页面或新闻类型。
	Status             string                            `json:"status"`                         // 公开页面的发布状态。
	SortOrder          int                               `json:"sort_order"`                     // 同一置顶级别内的排序值。
	IsPinned           bool                              `json:"is_pinned"`                      // 是否置顶。
	CreatedAt          time.Time                         `json:"created_at"`                     // 页面创建时间。
	UpdatedAt          time.Time                         `json:"updated_at"`                     // 页面更新时间。
}

// PageDetail 在公开列表字段上补充详情关联，不嵌入页面存储模型。
type PageDetail struct {
	PageListItem                     // 公开文章的共同展示字段。
	Projects     []model.PageProject `json:"projects,omitempty"` // 可见项目的编号、名称和路径，按编号升序排列。
}
