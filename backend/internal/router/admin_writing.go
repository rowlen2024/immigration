package router

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/middleware"
)

func registerWritingRoutes(admin *gin.RouterGroup, h *handler.Handler) {
	workbench := admin.Group("/seo-workbench", middleware.RBACAny("pages:read", "projects:read", "settings:read"))
	workbench.GET("/check", h.WorkbenchCheck)
	workbench.POST("/check", h.WorkbenchCheck)
	workbench.GET("/paths", h.WorkbenchPaths)
	workbench.POST("/drafts", middleware.RBAC("ai:seo"), h.WorkbenchDrafts)
	workbench.POST("/editor", h.WorkbenchEditor)
	admin.GET("/ai-writing/pages/:id/revision", middleware.RBAC("ai:seo"), middleware.RBAC("pages:read"), middleware.RBAC("pages:write"), h.RequireActiveAIUser, h.WritingRevision)
	corrections := admin.Group("/ai-corrections", middleware.RBAC("ai:seo"), middleware.RBAC("ai:body"), middleware.RBAC("pages:read"), middleware.RBAC("pages:write"), h.RequireActiveAIUser)
	corrections.POST("/batches", h.BatchCorrections)
	corrections.POST("/statuses", h.CorrectionStatuses)
	corrections.GET("/active", h.CorrectionActive)
	corrections.GET("/tasks", h.CorrectionTasks)
	corrections.GET("/tasks/:id", h.CorrectionDetail)
	corrections.GET("/tasks/:id/page", h.CorrectionPage)
	corrections.POST("/tasks/:id/cancel", h.CorrectionCancel)
	corrections.POST("/tasks/:id/retry", h.CorrectionRetry)
	corrections.POST("/tasks/:id/draft", h.CorrectionDraft)
	corrections.POST("/tasks/:id/save", h.CorrectionSave)
	corrections.POST("/findings/:id/decision", h.CorrectionDecision)
	corrections.POST("/pages/:id", h.StartCorrection)
	corrections.GET("/pages/:id/report", h.CorrectionLatest)
	corrections.GET("/pages/:id/history", h.CorrectionTasks)
	group := admin.Group("/ai-writing", middleware.RBAC("ai:seo"), h.RequireActiveAIUser)
	group.POST("/tasks", h.StartWriting)
	group.GET("/tasks/:id", h.GetWriting)
	group.POST("/tasks/:id/step", h.StepWriting)
	group.POST("/tasks/:id/verify", h.VerifyWriting)
	group.POST("/tasks/:id/cancel", h.CancelWriting)
}
