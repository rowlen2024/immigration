package handler

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

// WorkbenchCheck 使用本次请求的有效权限和官网公开配置执行只读检查。
func (h *Handler) WorkbenchCheck(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var filter dto.WorkbenchCheckFilter
	if c.ShouldBindQuery(&filter) != nil {
		invalidAIRequest(c)
		return
	}
	cfg, _, err := h.svc.Site.GetPublicSiteConfig()
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	data, err := h.svc.Workbench.Check(c.Request.Context(), filter, c.GetStringSlice("permissions"), *cfg)
	aiReply(c, data, err)
}

// WorkbenchArticles 按页面读取权限返回已发布文章及 SEO 检查结果。
func (h *Handler) WorkbenchArticles(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var filter dto.WorkbenchFilter
	if c.ShouldBindQuery(&filter) != nil {
		invalidAIRequest(c)
		return
	}
	cfg, _, err := h.svc.Site.GetPublicSiteConfig()
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	data, err := h.svc.Workbench.Articles(c.Request.Context(), filter, *cfg)
	aiReply(c, data, err)
}
