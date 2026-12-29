package router

import (
	"fmt"
	"testing"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWorkbenchHTTPMySQL 使用真实路由、权限中间件和独立数据库验证大批量文章的全站检查和翻页开销。
func TestWorkbenchHTTPMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	role := model.Role{Code: "workbench-test", Name: "测试审查"}
	user := model.User{Username: "workbench-test", Role: role.Code}
	for _, v := range []any{&role, &user} {
		if err := tx.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	const prefix = "workbench-http-"
	pages := make([]model.Page, 896)
	for i := range pages {
		name := fmt.Sprintf("%s%d", prefix, i)
		pages[i] = model.Page{Title: name, Slug: name, MetaTitle: fmt.Sprintf("检验%d", i), MetaDescription: name, Content: "<p>正文</p>", PageType: "news", Status: "published"}
	}
	pages[895].MetaTitle = pages[0].MetaTitle
	if err := tx.CreateInBatches(&pages, 100).Error; err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	perms := []string{"pages:read", "projects:read", "settings:read"}
	group := engine.Group("/admin", func(c *gin.Context) { c.Set("user_id", user.ID); c.Set("permissions", perms) })
	registerWritingRoutes(group, handler.New(tx, &config.Config{}))
	measureWorkbenchCheck(t, tx, engine, prefix)
}
