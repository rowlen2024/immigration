package router

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/middleware"
)

func registerAdminPolicyRoutes(admin *gin.RouterGroup, h *handler.Handler) {
	policies := admin.Group("/ai-policies", middleware.RBAC("ai:policy"))
	active := h.RequireActiveAIUser
	admin.GET("/seo-workbench/articles", middleware.RBAC("pages:read"), h.WorkbenchArticles)
	workbench := admin.Group("/seo-workbench", middleware.RBAC("pages:read"), middleware.RBAC("ai:seo"), middleware.RBAC("ai:body"), active)
	workbench.GET("/articles/:id/history", h.ArticleReviewHistory)
	workbench.GET("/metrics", h.ArticleReviewMetrics)
	workbench.GET("/reviews", h.WorkbenchReviews)
	publish := middleware.RBAC("ai:policy-publish")
	policies.GET("", active, h.Policies)
	policies.POST("", active, h.CreatePolicy)
	policies.GET("/:id", active, h.Policy)
	policies.PUT("/:id/draft", active, h.EditPolicy("draft"))
	policies.POST("/:id/review", active, h.EditPolicy("review"))
	policies.POST("/:id/publish", publish, active, h.EditPolicy("publish"))
	policies.POST("/:id/withdraw", publish, active, h.EditPolicy("withdraw"))
	policies.POST("/:id/rollback", publish, active, h.EditPolicy("rollback"))
	policies.GET("/:id/versions", active, h.PolicyHistory)
	policies.GET("/:id/versions/:version", active, h.PolicyVersion)
	policies.GET("/:id/impact", middleware.RBAC("pages:read"), active, h.PolicyImpact)

	writing := admin.Group("/ai-writing")
	// 复核清单和人工确认共享阅读及复核权限，写入审核结果还要求页面写权限。
	reviews := writing.Group("/reviews", middleware.RBAC("pages:read"), middleware.RBAC("ai:seo"), middleware.RBAC("ai:body"))
	reviews.GET("", active, h.PolicyReviews)
	reviews.POST("/:id/confirm-seo", middleware.RBAC("pages:write"), active, h.ConfirmPageSEOReview)
	writing.POST("/policy-drafts/extract", middleware.RBAC("ai:policy"), active, h.ExtractPolicyDraft)
	sources := writing.Group("/sources", middleware.RBAC("ai:policy"))
	manage := middleware.RBAC("ai:manage")
	sources.GET("", active, h.PolicySources)
	sources.POST("", publish, manage, active, h.SavePolicySource)
	sources.PUT("/:id", publish, manage, active, h.SavePolicySource)
	sources.POST("/:id/check", publish, manage, active, h.CheckPolicySource)
	sources.POST("/:id/confirm", publish, manage, active, h.ConfirmPolicySource)

	knowledge := writing.Group("/knowledge", middleware.RBAC("ai:policy"))
	knowledge.GET("", active, h.PolicyKnowledge)
	knowledge.GET("/settings", publish, manage, active, h.PolicySettings)
	knowledge.PUT("/settings", publish, manage, active, h.SavePolicySettings)
	knowledge.POST("/verify", publish, active, h.VerifyPolicyKnowledge)
	knowledge.POST("/:id/maintenance", publish, manage, active, h.MaintainPolicy)
	knowledge.GET("/links", active, h.PolicySourceLinks)
	knowledge.POST("/links/:id", publish, manage, active, h.DecidePolicyLink)
	knowledge.GET("/research", active, h.PolicyResearch)
	knowledge.POST("/research/:id/resolve", publish, active, h.ResolvePolicyResearch)
}
