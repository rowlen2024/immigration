package handler

import "github.com/gin-gonic/gin"

func (h *Handler) CategorySEOContext(c *gin.Context) {
	var req struct {
		ID uint64 `json:"category_id"`
	}
	if !aiRead(c, &req, "category_id") {
		return
	}
	data, err := h.svc.AI.CategoryPreview(c.Request.Context(), c.GetUint64("user_id"), req.ID)
	aiReply(c, data, err)
}
