package handler

import (
	"errors"
	"math"
	"net/http"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service/page"
)

func (h *Handler) AdminListPageProjects(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, dto.Error(400, "无效的新闻 ID"))
		return
	}
	var req dto.PageProjectListRequest
	if err := c.ShouldBindQuery(&req); err != nil || req.Page-1 > math.MaxInt/req.PerPage {
		c.JSON(http.StatusBadRequest, dto.Error(400, "无效的项目查询参数"))
		return
	}
	items, total, err := h.svc.Page.ListProjects(id, req)
	if err != nil {
		respondPageProjectError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.SuccessPaginated(items, req.Page, req.PerPage, total))
}

func (h *Handler) AddPageProjects(c *gin.Context) {
	id, err := parseIDParam(c, "id")
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, dto.Error(400, "无效的新闻 ID"))
		return
	}
	var req dto.AddPageProjectsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "请选择有效的项目"))
		return
	}
	if err := h.svc.Page.AddProjects(id, req.ProjectIDs); err != nil {
		respondPageProjectError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.Success(nil))
}

func respondPageProjectError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, dto.Error(404, "新闻不存在"))
	case errors.Is(err, page.ErrInvalidPageProjects):
		c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
	default:
		logging.Logger.Error("page project request failed", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
	}
}
