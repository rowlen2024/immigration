package handler

import (
	"errors"
	"net/http"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func writePublicDetailError(c *gin.Context, resource string, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, dto.Error(404, resource+" not found"))
		return
	}
	logging.Logger.Error("failed to load public detail", "resource", resource, "error", err)
	c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
}
