package handler

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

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
	data, err := h.svc.Policies.Workbench(c.Request.Context(), filter, *cfg)
	aiReply(c, data, err)
}
