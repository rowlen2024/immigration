package handler

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

func (h *Handler) PolicySettings(c *gin.Context) {
	data, err := h.svc.Policies.Settings(c.Request.Context())
	aiReply(c, data, err)
}

func (h *Handler) SavePolicySettings(c *gin.Context) {
	var in dto.PolicySettings
	if !aiRead(c, &in, "revision", "source_urls", "source_prefixes", "monitor_enabled", "auto_review", "model_daily_limit", "embed_model") {
		return
	}
	data, err := h.svc.Policies.SaveSettings(c.Request.Context(), c.GetUint64("user_id"), in)
	aiReply(c, data, err)
}
