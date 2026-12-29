package dto

import "mygo-immigration/backend/internal/model"

type PageListRequest struct {
	PaginationRequest
	PageType string `form:"page_type"`
	Title    string `form:"title"`
	Status   string `form:"status"`
}

// 创建和更新共用整稿字段。创建没有底稿，忽略 BaseRevision。
type CreatePageRequest UpdatePageRequest

type UpdatePageStatusRequest struct {
	Status       string `json:"status"`
	BaseRevision string `json:"base_revision"`
}

// UpdatePageSEORequest 只接收本次人工核对的两个字段，显式空串表示沿用官网回退。
type UpdatePageSEORequest struct {
	// BaseRevision 是打开 SEO 面板时后台列表返回的页面版本。
	BaseRevision string `json:"base_revision" binding:"required"`
	// MetaTitle 用指针区分未提交与主动清空。
	MetaTitle *string `json:"meta_title" binding:"required,max=128"`
	// MetaDescription 用指针区分未提交与主动清空。
	MetaDescription *string `json:"meta_description" binding:"required,max=512"`
}

type AdminPage struct {
	model.Page
	BaseRevision string `json:"base_revision"`
}

// PageAuditSource 为 SEO 工作台提供当前文章的底稿和编辑器列表位置。
type PageAuditSource struct {
	// AdminPage 保留原文及与编辑器一致的底稿版本。
	AdminPage
	// Position 是仅筛选已发布状态时，从 1 开始的列表序号。
	Position int64 `json:"position"`
}
