package handler

import (
	"log/slog"
	"net/http"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/operationlog"

	"github.com/gin-gonic/gin"
)

func (h *Handler) OperationLogs() *operationlog.Service { return h.svc.OperationLogs }

func (h *Handler) ListOperationLogs(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var query dto.OperationLogQuery
	if err := c.ShouldBindQuery(&query); err != nil || (query.From != nil && query.To != nil && !query.From.Before(*query.To)) {
		c.JSON(http.StatusBadRequest, dto.Error(400, "操作日志查询条件无效"))
		return
	}
	rows, total, err := h.svc.OperationLogs.List(c.Request.Context(), query)
	if err != nil {
		slog.Error("查询操作日志失败", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "查询操作日志失败"))
		return
	}
	c.JSON(http.StatusOK, dto.SuccessPaginated(rows, query.Page, query.PerPage, total))
}
