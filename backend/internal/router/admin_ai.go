package router

import (
	"github.com/gin-gonic/gin"

	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/middleware"
)

func registerAdminAIRoutes(admin *gin.RouterGroup, h *handler.Handler) {
	settings := admin.Group("/ai-settings", middleware.RBAC("ai:manage"), h.RequireActiveAIUser)
	settings.GET("", h.AISettings)
	settings.POST("/test", h.TestAISettings)
	settings.PUT("", h.ChangeAISettings)

	skills := admin.Group("/ai-writing/skills", middleware.RBAC("ai:skills"))
	skills.GET("", h.RequireActiveAIUser, h.AIWritingSkills)
	policy := skills.Group("/policy-correction", middleware.RBAC("ai:seo"), middleware.RBAC("ai:body"), middleware.RBAC("pages:read"), middleware.RBAC("pages:write"), h.RequireActiveAIUser)
	policy.GET("/articles", h.TrialArticles)
	policy.GET("/articles/:id/revision", h.TrialRevision)
	policy.POST("/test", h.TestPolicySkill)

	skills.GET("/:key", h.RequireActiveAIUser, h.AISkill)
	skills.PUT("/:key/draft", h.RequireActiveAIUser, h.AIDraft)
	skills.POST("/:key/test", h.RequireActiveAIUser, h.AIWritingTrial)
	skills.GET("/:key/versions", h.RequireActiveAIUser, h.AIHistory)
	skills.GET("/:key/versions/:version", h.RequireActiveAIUser, h.AIHistoryItem)
	skills.POST("/:key/publish", middleware.RBAC("ai:publish"), h.RequireActiveAIUser, h.AIPublish)
	skills.POST("/:key/rollback", middleware.RBAC("ai:publish"), h.RequireActiveAIUser, h.AIRollback)
}
