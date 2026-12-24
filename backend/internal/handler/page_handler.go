package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	pagesvc "mygo-immigration/backend/internal/service/page"
)

func (h *Handler) ListPages(c *gin.Context) {
	pages, _, err := h.svc.Page.ListPublic()
	if err != nil {
		logging.Logger.Error("failed in ListPages", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(pages))
}

func (h *Handler) GetPage(c *gin.Context) {
	slug := strings.TrimPrefix(c.Param("slug"), "/")
	if slug == "" {
		c.JSON(http.StatusBadRequest, dto.Error(400, "slug is required"))
		return
	}

	page, err := h.svc.Page.GetBySlug(slug)
	if err != nil {
		writePublicDetailError(c, "page", err)
		return
	}

	c.JSON(http.StatusOK, dto.Success(page))
}

func (h *Handler) GetRelatedPages(c *gin.Context) {
	slug := c.Query("slug")
	if slug == "" {
		c.JSON(http.StatusBadRequest, dto.Error(400, "slug is required"))
		return
	}

	pages, err := h.svc.Page.GetRelatedBySlug(slug)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, dto.Error(404, "page not found"))
			return
		}
		logging.Logger.Error("failed in GetRelatedPages", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(pages))
}

func (h *Handler) PreviewPage(c *gin.Context) {
	slug := c.Query("slug")
	if slug == "" {
		c.JSON(http.StatusBadRequest, dto.Error(400, "slug is required"))
		return
	}

	page, err := h.svc.Page.GetBySlugPreview(slug)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.Error(404, "page not found"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(page))
}

func (h *Handler) AdminListPages(c *gin.Context) {
	var req dto.PageListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid query params"))
		return
	}

	pages, total, err := h.svc.Page.List(req)
	if err != nil {
		logging.Logger.Error("failed in AdminListPages", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	if req.Page > 0 && req.PerPage > 0 {
		c.JSON(http.StatusOK, dto.SuccessPaginated(pages, req.Page, req.PerPage, total))
	} else {
		c.JSON(http.StatusOK, dto.Success(pages))
	}
}

// AdminPageAuditSources 按复查清单提供的编号定位后台已发布文章。
func (h *Handler) AdminPageAuditSources(c *gin.Context) {
	var req dto.PageAuditSourceRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "请提供 1 至 20 个用逗号分隔的正整数文章编号"))
		return
	}
	items, err := h.svc.Page.AuditSources(req.IDs)
	if err != nil {
		logging.Logger.Error("读取待复查文章底稿失败", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}
	c.JSON(http.StatusOK, dto.Success(items))
}

func (h *Handler) CreatePage(c *gin.Context) {
	var req dto.CreatePageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logging.Logger.Warn("invalid request in CreatePage", "error", err)
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid request"))
		return
	}

	if req.AIAdoption != nil {
		created, err := h.svc.Writing.SaveWritingPage(c.Request.Context(), c.GetUint64("user_id"), 0, dto.UpdatePageRequest(req))
		if err != nil {
			aiReply(c, nil, err)
			return
		}
		c.JSON(http.StatusCreated, dto.Success(created))
		return
	}
	created, err := h.svc.Page.Create(&req)
	if err != nil {
		logging.Logger.Warn("business error in CreatePage", "error", err)
		c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
		return
	}

	c.JSON(http.StatusCreated, dto.Success(created))
}

func (h *Handler) UpdatePage(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid page id"))
		return
	}

	var req dto.UpdatePageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid request"))
		return
	}

	if req.AIAdoption != nil {
		updated, err := h.svc.Writing.SaveWritingPage(c.Request.Context(), c.GetUint64("user_id"), id, req)
		aiReply(c, updated, err)
		return
	}
	updated, err := h.svc.Page.Update(id, req)
	pageWriteReply(c, updated, err)
}

// UpdatePageSEO 校验站内审核提交的标题、描述及版本，不接受整稿作为更新依据。
func (h *Handler) UpdatePageSEO(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid page id"))
		return
	}
	var req dto.UpdatePageSEORequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "请提交底稿版本、SEO 标题（最多 128 字）和描述（最多 512 字）"))
		return
	}
	pageWriteReply(c, nil, h.svc.Page.UpdateSEO(id, req.BaseRevision, *req.MetaTitle, *req.MetaDescription))
}

func (h *Handler) UpdatePageStatus(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid page id"))
		return
	}
	var req dto.UpdatePageStatusRequest
	fields, ok := readJSONObject(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if !ok || len(fields) != 2 || json.Unmarshal(fields["status"], &req.Status) != nil ||
		json.Unmarshal(fields["base_revision"], &req.BaseRevision) != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "请仅提交页面状态和底稿版本"))
		return
	}
	pageWriteReply(c, nil, h.svc.Page.UpdateStatus(id, req))
}

func pageWriteReply(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, dto.Success(data))
	case errors.Is(err, pagesvc.ErrPageConflict):
		c.JSON(http.StatusConflict, dto.Error(409, pagesvc.ErrPageConflict.Error()))
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, dto.Error(404, "page not found"))
	case errors.Is(err, pagesvc.ErrPageInput):
		c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
	default:
		logging.Logger.Error("failed to update page", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
	}
}

func (h *Handler) DeletePage(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid page id"))
		return
	}

	if err := h.svc.Page.Delete(id); err != nil {
		logging.Logger.Warn("business error in DeletePage", "error", err)
		c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
		return
	}

	c.JSON(http.StatusOK, dto.Success(nil))
}
