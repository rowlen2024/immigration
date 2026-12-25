package router

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWorkbenchHTTPMySQL 使用真实路由、权限中间件和独立数据库重现从第 45 页找出一篇通过稿件的操作。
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
	p := pages[0]
	if err := tx.Create(&model.PagePolicyRef{PageID: p.ID, SavedDigest: fmt.Sprintf("%x", p.ReviewDigest())}).Error; err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	perms := []string{"pages:read", "ai:seo", "ai:body"}
	group := engine.Group("/admin", func(c *gin.Context) { c.Set("user_id", user.ID); c.Set("permissions", perms) })
	registerAdminPolicyRoutes(group, handler.New(tx, &config.Config{}))
	get := func(suffix string, expect int) dto.WorkbenchResult {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/admin/seo-workbench/articles?q="+prefix+suffix, nil)
		engine.ServeHTTP(w, req)
		if w.Code != expect || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("接口 %q 状态码 %d", suffix, w.Code)
		}
		var reply struct {
			Data dto.WorkbenchResult `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Data
	}
	top := get("&page=1", 200)
	last := get("&page=45", 200)
	if top.Total != 896 || len(top.Items) != 20 || len(last.Items) != 16 || last.Page != 45 ||
		top.Summary.All != last.Summary.All || top.Summary.Approved == nil || *top.Summary.Approved != *last.Summary.Approved || *top.Summary.Approved == 0 {
		t.Fatal(top.Total, last.Total, top.Summary, last.Summary)
	}
	one := get("&page=45&state=approved&issues="+url.QueryEscape("标题重复,描述缺失"), 200)
	if one.Total != 1 || one.Page != 1 || len(one.Items) != 1 || one.Items[0].Source.ID != p.ID || len(one.Items[0].Related) != 1 || one.Items[0].Review.Status != "approved" || one.Items[0].Source.BaseRevision == "" {
		t.Fatal(one.Total, one.Summary)
	}
	perms = perms[:1]
	get("&state=approved", 403)
	anonymous := get("&page=1", 200)
	if anonymous.Summary.Approved != nil || anonymous.Items[0].Review != nil || anonymous.Summary.Pending != nil || anonymous.Summary.Reasons != nil {
		t.Fatal("无审核权限时暴露了审核状态")
	}
}
