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

type AdminPage struct {
	model.Page
	BaseRevision string `json:"base_revision"`
}
