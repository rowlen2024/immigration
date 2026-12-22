package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func (h *Handler) GetHomeConfig(c *gin.Context) {
	configs, err := h.svc.HomeConfig.Get()
	if err != nil {
		logging.Logger.Error("failed in GetHomeConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(configs))
}

// GetAdminHomeConfig returns home config for admin use.
func (h *Handler) GetAdminHomeConfig(c *gin.Context) {
	configs, err := h.svc.HomeConfig.GetAdmin()
	if err != nil {
		logging.Logger.Error("failed in GetAdminHomeConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(configs))
}

func (h *Handler) DashboardStats(c *gin.Context) {
	stats, err := h.svc.Stats()
	if err != nil {
		logging.Logger.Error("failed in DashboardStats", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(stats))
}

func (h *Handler) GetPublicSiteConfig(c *gin.Context) {
	cfg, err := h.svc.HomeConfig.GetPublicSiteConfig()
	if err != nil {
		logging.Logger.Error("failed in GetPublicSiteConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(cfg))
}

func (h *Handler) GetSiteConfig(c *gin.Context) {
	cfg, err := h.svc.HomeConfig.GetSiteConfig()
	if err != nil {
		logging.Logger.Error("failed in GetSiteConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(cfg))
}

func (h *Handler) UpdateSiteConfig(c *gin.Context) {
	fields, ok := readJSONObject(c.Request.Body)
	var revision *uint64
	if !ok || json.Unmarshal(fields["revision"], &revision) != nil || revision == nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "缺少有效的网站设置版本，请刷新后重试"))
		return
	}
	var cfg service.SiteConfig
	body, err := json.Marshal(fields)
	if err != nil || json.Unmarshal(body, &cfg) != nil || cfg.Revision != *revision || binding.Validator.ValidateStruct(&cfg) != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid request body"))
		return
	}

	if err := h.svc.HomeConfig.UpdateSiteConfig(&cfg, c.GetUint64("user_id")); err != nil {
		if errors.Is(err, service.ErrSiteConflict) {
			c.JSON(http.StatusConflict, dto.Error(409, err.Error()))
			return
		}
		logging.Logger.Error("failed in UpdateSiteConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "保存网站设置失败"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(gin.H{"revision": cfg.Revision}))
}

func (h *Handler) UpdateHomeConfig(c *gin.Context) {
	configs, ok := readJSONObject(c.Request.Body)
	if !ok {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid request"))
		return
	}

	if err := h.svc.HomeConfig.Update(configs); err != nil {
		if errors.Is(err, service.ErrInvalidHomeSection) {
			c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
			return
		}
		logging.Logger.Error("failed in UpdateHomeConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "保存首页配置失败"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(nil))
}
