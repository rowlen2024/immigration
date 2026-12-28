package handler

import (
	"slices"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

// WorkbenchArticles 纯 SEO 读取沿用页面读权限。审核维度与待复查接口要求一致。
func (h *Handler) WorkbenchArticles(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var filter dto.WorkbenchFilter
	if c.ShouldBindQuery(&filter) != nil {
		invalidAIRequest(c)
		return
	}
	perms := c.GetStringSlice("permissions")
	reviews := slices.Contains(perms, "ai:seo") && slices.Contains(perms, "ai:body")
	ctx := c.Request.Context()
	if reviews {
		actor := c.GetUint64("user_id")
		if actor == 0 || !h.svc.AI.ActiveUser(ctx, actor) {
			c.AbortWithStatusJSON(403, dto.Error(403, "账号或角色不可用"))
			return
		}
	} else if filter.State != "" || len(filter.Reasons) > 0 {
		c.AbortWithStatusJSON(403, dto.Error(403, "没有复查权限"))
		return
	}
	cfg, _, err := h.svc.Site.GetPublicSiteConfig()
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	data, err := h.svc.Policies.Workbench(ctx, filter, reviews, *cfg)
	if err == nil && reviews && slices.Contains(perms, "pages:write") {
		h.svc.Writing.AttachProgress(c.GetUint64("user_id"), slices.Contains(perms, "projects:read"), data.Items)
	}
	aiReply(c, data, err)
}

func (h *Handler) ArticleReviewHistory(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	page, size, ok := policyPage(c)
	if !ok {
		return
	}
	data, err := h.svc.Policies.ReviewHistory(c.Request.Context(), id, page, size)
	aiReply(c, data, err)
}

func (h *Handler) ArticleReviewDetail(c *gin.Context) {
	id := policyNumber(c, "id")
	if id == 0 {
		return
	}
	event := policyNumber(c, "event")
	if event == 0 {
		return
	}
	projects := slices.Contains(c.GetStringSlice("permissions"), "projects:read")
	data, err := h.svc.Policies.ReviewDetail(c.Request.Context(), id, event, projects)
	aiReply(c, data, err)
}

func (h *Handler) ArticleReviewMetrics(c *gin.Context) {
	data, err := h.svc.Policies.ReviewMetrics(c.Request.Context(), c.Query("from"), c.Query("to"))
	aiReply(c, data, err)
}

func (h *Handler) WorkbenchReviews(c *gin.Context) {
	var req dto.PageAuditSourceRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.Policies.WorkbenchReviews(c.Request.Context(), req.IDs)
	aiReply(c, data, err)
}
