package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/site"
)

func (h *Handler) GetHomeConfig(c *gin.Context) {
	configs, err := h.svc.HomeConfig.Get()
	if err != nil {
		logging.Logger.Error("failed in GetHomeConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.Header("X-Public-Version", configs.Version)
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
	stats, err := h.svc.Dashboard.Stats()
	if err != nil {
		logging.Logger.Error("failed in DashboardStats", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(stats))
}

func (h *Handler) GetPublicSiteConfig(c *gin.Context) {
	cfg, version, err := h.svc.Site.GetPublicSiteConfig()
	if err != nil {
		logging.Logger.Error("failed in GetPublicSiteConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.Header("X-Public-Version", version)
	c.JSON(http.StatusOK, dto.Success(cfg))
}

// GetSiteConfig 按当前账号的有效读权限返回后台配置。
func (h *Handler) GetSiteConfig(c *gin.Context) {
	cfg, err := h.svc.Site.GetAdminSiteConfig(c.GetStringSlice("permissions"))
	if err != nil {
		logging.Logger.Error("failed in GetSiteConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "internal server error"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(cfg))
}

// gaTrackingID 仅接受以 G- 开头的 GA4 衡量标识。
var gaTrackingID = regexp.MustCompile(`^G-[a-zA-Z0-9]+$`)

// baiduTrackingID 只接受统计脚本查询部分的站点标识。
var baiduTrackingID = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// validateSiteValues 只校验本次提交的值，留空可停用通知和内置统计脚本。
func validateSiteValues(values *site.Config) error {
	if binding.Validator.ValidateStruct(values) != nil {
		return errors.New("运营通知邮箱格式无效")
	}
	// 首选域名只接受站点根地址；不把路径、凭证或参数带入全站规范链接。
	if base := values.CanonicalBase; base != "" {
		origin, err := url.Parse(base)
		if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
			origin.Hostname() == "" || origin.User != nil || strings.ContainsAny(base, "?#%") ||
			(origin.Path != "" && origin.Path != "/") {
			return errors.New("首选域名须为 http 或 https 站点根地址")
		}
		if port := origin.Port(); port != "" {
			if _, err := strconv.ParseUint(port, 10, 16); err != nil {
				return errors.New("首选域名端口无效")
			}
		}
	}
	if values.GATrackingID != "" && !gaTrackingID.MatchString(values.GATrackingID) {
		return errors.New("Google Analytics ID 应以 G- 开头，后接字母或数字")
	}
	if values.BaiduTongjiID != "" && !baiduTrackingID.MatchString(values.BaiduTongjiID) {
		return errors.New("百度统计 ID 只能包含字母和数字")
	}
	return nil
}

// UpdateSiteConfig 校验修订号及提交字段，成功时仅回传新版本。
func (h *Handler) UpdateSiteConfig(c *gin.Context) {
	fields, ok := readJSONObject(c.Request.Body)
	var revision *uint64
	if !ok || json.Unmarshal(fields["revision"], &revision) != nil || revision == nil || *revision >= 1<<53 {
		c.JSON(http.StatusBadRequest, dto.Error(400, "缺少有效的网站设置版本，请刷新后重试"))
		return
	}
	delete(fields, "revision")
	patch, err := site.ParsePatch(fields, c.GetStringSlice("permissions"))
	if errors.Is(err, site.ErrForbidden) {
		c.JSON(http.StatusForbidden, dto.Error(403, err.Error()))
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
		return
	}
	patch.Values.Revision = *revision
	if err := validateSiteValues(&patch.Values); err != nil {
		c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
		return
	}
	next, err := h.svc.Site.PatchSiteConfig(patch, c.GetUint64("user_id"))
	if err != nil {
		if errors.Is(err, site.ErrConflict) {
			c.JSON(http.StatusConflict, dto.Error(409, err.Error()))
			return
		}
		logging.Logger.Error("failed in UpdateSiteConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "保存网站设置失败"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(gin.H{
		"revision": next,
	}))
}

func (h *Handler) UpdateHomeConfig(c *gin.Context) {
	configs, ok := readJSONObject(c.Request.Body)
	if !ok {
		c.JSON(http.StatusBadRequest, dto.Error(400, "invalid request"))
		return
	}

	if err := h.svc.HomeConfig.Update(configs); err != nil {
		if errors.Is(err, homepage.ErrInvalidHomeSection) {
			c.JSON(http.StatusBadRequest, dto.Error(400, err.Error()))
			return
		}
		logging.Logger.Error("failed in UpdateHomeConfig", "error", err)
		c.JSON(http.StatusInternalServerError, dto.Error(500, "保存首页配置失败"))
		return
	}

	c.JSON(http.StatusOK, dto.Success(nil))
}
