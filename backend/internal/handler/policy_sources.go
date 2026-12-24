package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

func (h *Handler) PolicySources(c *gin.Context) {
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.Sources(c.Request.Context(), page, size)
	aiReply(c, data, err)
}

func (h *Handler) SavePolicySource(c *gin.Context) {
	var in dto.PolicySourceEdit
	var id uint64
	keys := []string{"title", "url", "interval_hours", "enabled"}
	if c.Param("id") != "" {
		id = policyNumber(c, "id")
		if id == 0 {
			return
		}
		keys = append(keys, "revision")
	}
	if !aiRead(c, &in, keys...) {
		return
	}
	data, err := h.svc.Policies.SaveSource(c.Request.Context(), c.GetUint64("user_id"), id, in)
	aiReply(c, data, err)
}

func (h *Handler) CheckPolicySource(c *gin.Context) {
	id := policyNumber(c, "id")
	var in struct {
		Revision uint64 `json:"revision"`
	}
	if id == 0 || !aiRead(c, &in, "revision") {
		return
	}
	if in.Revision == 0 {
		invalidAIRequest(c)
		return
	}
	extendAIWriteDeadline(c)
	data, err := h.svc.Policies.CheckSource(c.Request.Context(), c.GetUint64("user_id"), id, in.Revision)
	aiReply(c, data, err)
}

func (h *Handler) ExtractPolicyDraft(c *gin.Context) {
	var in dto.PolicyExtract
	if !aiRead(c, &in, "scope", "budget") {
		return
	}
	extendAIWriteDeadline(c)
	data, err := h.svc.PolicyDrafts.Extract(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, data, err)
}

func (h *Handler) PolicyImpact(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	var version uint64
	if raw, exists := c.GetQuery("version"); exists {
		var err error
		version, err = strconv.ParseUint(raw, 10, 64)
		if err != nil || version == 0 {
			invalidAIRequest(c)
			return
		}
	}
	data, err := h.svc.Policies.ReviewPages(c.Request.Context(), id, version, dto.PolicyReviewFilter{}, page, size)
	aiReply(c, data, err)
}

func (h *Handler) PolicyReviews(c *gin.Context) {
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	var filter dto.PolicyReviewFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.Policies.ReviewPages(c.Request.Context(), 0, 0, filter, page, size)
	aiReply(c, data, err)
}

// ConfirmPageSEOReview 只接收复核清单中的页面版本，不允许客户端提交新的 SEO 内容或审核结论。
func (h *Handler) ConfirmPageSEOReview(c *gin.Context) {
	id := policyNumber(c, "id")
	var in struct {
		// BaseRevision 是审核人核对的完整页面版本。
		BaseRevision string `json:"base_revision"`
	}
	if id == 0 || !aiRead(c, &in, "base_revision") {
		return
	}
	if in.BaseRevision == "" {
		invalidAIRequest(c)
		return
	}
	err := h.svc.Policies.ConfirmPageSEOReview(c.Request.Context(), c.GetUint64("user_id"), id, in.BaseRevision)
	aiReply(c, nil, err)
}
