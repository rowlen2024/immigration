package router

import (
	"time"

	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/middleware"

	"github.com/gin-gonic/gin"
)

func registerPublicRoutes(api *gin.RouterGroup, h *handler.Handler) {
	api.GET("/health", h.Health)
	api.POST("/leads", middleware.RateLimit(10, time.Minute), h.CreateLead)

	// 项目下架后，公开数据和版本检查都必须重新取数。独立分组不影响后台。
	api = api.Group("", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
	})
	api.GET("/public-versions", h.PublicVersions)
	api.GET("/sitemap-resources", h.GetSitemapResources)
	api.GET("/projects", h.ListProjects)
	api.GET("/projects/options", h.ListProjectOptions)
	api.GET("/projects/compare", h.CompareProjects)
	api.GET("/project-regions", h.ListPublishedProjectRegions)
	api.GET("/project-categories", h.ListPublishedProjectCategories)
	api.GET("/project-categories/:slug", h.GetPublishedProjectCategory)
	api.GET("/projects/:slug", h.GetProject)
	api.GET("/faqs/projects", h.ListFAQProjects)
	api.GET("/faqs", h.ListFAQs)
	api.GET("/related-pages", h.GetRelatedPages)
	api.GET("/pages", h.ListPages)
	api.GET("/pages/*slug", h.GetPage)
	api.GET("/cases/:slug", h.GetCase)
	api.GET("/cases", h.ListCases)
	api.GET("/testimonials", h.ListAllTestimonials)
	api.GET("/lawyers", h.ListLawyers)
	api.GET("/home-config", h.GetHomeConfig)
	api.GET("/navigation", h.GetNavigation)
	api.GET("/search", h.Search)
	api.GET("/site-config", h.GetPublicSiteConfig)
}
