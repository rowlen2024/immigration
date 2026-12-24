package router

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/middleware"
)

func registerWritingRoutes(admin *gin.RouterGroup, h *handler.Handler) {
	admin.GET("/ai-writing/pages/:id/revision", middleware.RBAC("ai:seo"), middleware.RBAC("pages:read"), middleware.RBAC("pages:write"), h.RequireActiveAIUser, h.WritingRevision)
	original := admin.Group("/ai-writing", middleware.RBAC("ai:seo"), middleware.RBAC("ai:body"), middleware.RBAC("pages:read"), middleware.RBAC("pages:write"), h.RequireActiveAIUser)
	original.POST("/pages/:id/original-review", h.StartOriginalReview)
	original.POST("/tasks/:id/record-review", h.RecordOriginalReview)
	group := admin.Group("/ai-writing", middleware.RBAC("ai:seo"), h.RequireActiveAIUser)
	group.POST("/tasks", h.StartWriting)
	group.GET("/tasks/:id", h.GetWriting)
	group.POST("/tasks/:id/parts", h.AddWritingPart)
	group.POST("/tasks/:id/step", h.StepWriting)
	group.POST("/tasks/:id/verify", h.VerifyWriting)
	group.POST("/tasks/:id/cancel", h.CancelWriting)
}
