package handler

import (
	"net/http"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"

	"github.com/gin-gonic/gin"
)

func (h *Handler) GetSitemapResources(c *gin.Context) {
	resources, err := h.svc.Sitemap.Resources()
	if err != nil {
		logging.Logger.Error("failed in GetSitemapResources", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(resources))
}
