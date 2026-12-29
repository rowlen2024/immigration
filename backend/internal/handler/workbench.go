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
	if c.Request.Method == "POST" {
		var selection dto.WorkbenchSelection
		if c.ShouldBindJSON(&selection) != nil {
			invalidAIRequest(c)
			return
		}
		filter.Scope = make(map[dto.WorkbenchKey]bool, len(selection.Keys))
		for _, key := range selection.Keys {
			filter.Scope[key] = true
		}
	}
	cfg, _, err := h.svc.Site.GetPublicSiteConfig()
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	var progress *dto.WorkbenchProgress
	if filter.Correction != "" {
		filter.Corrections, progress, err = h.svc.Corrections.Workbench(c.Request.Context(), c.GetUint64("user_id"))
		if err != nil {
			aiReply(c, nil, err)
			return
		}
	}
	data, err := h.svc.Workbench.Check(c.Request.Context(), filter, c.GetStringSlice("permissions"), *cfg)
	data.Progress = progress
	aiReply(c, data, err)
}

// WorkbenchPaths 在用户查看搜索表现时提供当前有权匹配的路径。
func (h *Handler) WorkbenchPaths(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	cfg, _, err := h.svc.Site.GetPublicSiteConfig()
	if err != nil {
		aiReply(c, nil, err)
		return
	}
	data, err := h.svc.Workbench.Paths(c.Request.Context(), c.GetStringSlice("permissions"), *cfg)
	aiReply(c, data, err)
}

// WorkbenchDrafts 合并读取勾选项的原始材料或复验发送前的底稿。
func (h *Handler) WorkbenchDrafts(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req dto.WorkbenchDraftRequest
	if c.ShouldBindJSON(&req) != nil {
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.Workbench.Drafts(c.Request.Context(), req.Items, c.GetStringSlice("permissions"))
	aiReply(c, data, err)
}

// WorkbenchEditor 在目标编辑器中按版本领取一条后台记录。
func (h *Handler) WorkbenchEditor(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var ref dto.WorkbenchRef
	if c.ShouldBindJSON(&ref) != nil {
		invalidAIRequest(c)
		return
	}
	data, err := h.svc.Workbench.Editor(c.Request.Context(), ref, c.GetStringSlice("permissions"))
	aiReply(c, data, err)
}
