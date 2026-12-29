//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  全站 SEO 检查的官网样例、有效权限、查询和响应回归
//
//  Date: 2026-12-29
//  Author: mixlinker

package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/handler"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWorkbenchCheckMySQL 与官网 SSR 共用样例，并用不同用户的真实授权交替请求同一个服务实例。
func TestWorkbenchCheckMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	// must 在准备样例或变更授权失败时立即终止测试。
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var fixture struct {
		// Site 是官网公开设置。
		Site dto.PublicSiteConfig
		// Page 使用正文回退。
		Page model.Page
		// News 使用明确的搜索文案。
		News model.Page
		// Project 使用项目组合字段。
		Project model.Project
		// Category 是无可见项目的已发布类目。
		Category model.ProjectCategory
		// Withdrawn 用于验证已下架项目。
		Withdrawn model.Project
		// Redirect 记录旧地址和跳转目标。
		Redirect [2]string
		// Rows 依次列出官网路径、标题和描述。
		Rows [][3]string
	}
	data, err := os.ReadFile("../../../scripts/seo-display-fixture.json")
	must(err)
	must(json.Unmarshal(data, &fixture))
	// 在本次回滚事务中只发布样例，保留迁移已有的旧关于页面。
	must(tx.Model(&model.Page{}).Where("status = 'published' AND slug <> 'about'").Update("status", "draft").Error)
	must(tx.Model(&model.Project{}).Where("status = 1").Update("status", 0).Error)
	must(tx.Model(&model.ProjectCategory{}).Where("status = 'published'").Update("status", "draft").Error)
	// setSite 模拟公开配置在两次检查之间更新。
	setSite := func() {
		t.Helper()
		raw, err := json.Marshal(fixture.Site)
		must(err)
		must(tx.Model(&model.SiteSettings{}).Where("id = 1").Updates(map[string]any{
			"config_value": string(raw),
			"revision":     0,
		}).Error)
	}
	setSite()
	fixture.Page.Slug, fixture.Page.Status, fixture.Page.IsPinned = "current", "published", true
	fixture.News.Slug, fixture.News.Status = "bulletin", "published"
	fixture.Project.Slug, fixture.Project.Status = "current", 1
	fixture.Category.Slug, fixture.Category.Status = "current", "published"
	fixture.Withdrawn.ID = 0
	for _, row := range []any{&fixture.Page, &fixture.News, &fixture.Project, &fixture.Category, &fixture.Withdrawn} {
		must(tx.Create(row).Error)
	}
	must(tx.Model(&fixture.Withdrawn).Update("status", 0).Error)
	must(tx.Create(&model.ProjectCategoryMembership{
		CategoryID: fixture.Category.ID,
		ProjectID:  fixture.Withdrawn.ID,
	}).Error)
	cfg := &config.Config{JWTSecret: "workbench-check-test"}
	engine := gin.New()
	registerAdminRoutes(engine.Group("/api/v1"), handler.New(tx, cfg), cfg)
	// account 使用真实账号、角色、令牌及逐请求加载的有效权限。
	account := func(code string, perms ...string) (string, uint64) {
		t.Helper()
		role := model.Role{
			Code: code,
			Name: code,
		}
		user := model.User{
			Username: code,
			Role:     code,
		}
		must(tx.Create(&role).Error)
		must(tx.Create(&user).Error)
		must(repo.RBAC.ReplaceRolePermissions(role.ID, perms))
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, model.JWTClaims{
			UserID:   user.ID,
			Username: user.Username,
			Role:     user.Role,
		}).SignedString([]byte(cfg.JWTSecret))
		must(err)
		return token, user.ID
	}
	full, uid := account("wb-full", "pages:read", "projects:read", "settings:read")
	reader, _ := account("wb-pages", "pages:read")
	projects, _ := account("wb-projects", "projects:read")
	home, _ := account("wb-home", "settings:read")
	ai, _ := account("wb-ai", "ai:seo", "pages:write", "projects:write")
	// get 检查新接口不会发送底稿字段或在浏览器内缓存。
	get := func(token, query string, status int) dto.WorkbenchCheckResult {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/admin/seo-workbench/check?"+query, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		engine.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var reply struct {
			// Data 为已解包的列表结果。
			Data dto.WorkbenchCheckResult `json:"data"`
		}
		if status == 200 {
			if rec.Header().Get("Cache-Control") != "no-store" || bytes.Contains(rec.Body.Bytes(), []byte("底稿标记")) {
				t.Fatal(rec.Header(), rec.Body)
			}
			must(json.Unmarshal(rec.Body.Bytes(), &reply))
			if reply.Data.Items == nil {
				t.Fatal("列表必须返回数组")
			}
		}
		return reply.Data
	}
	for _, invalid := range []string{"kind=other", "kind=news,%20page", "issues=unknown", "page=0", "per_page=21", "indexable=maybe"} {
		get(full, invalid, 400)
	}
	get(ai, "", 403)
	if got := get(home, "", 200); got.Summary.All != 1 || got.Total != 1 || got.Items[0].Kind != "home" {
		t.Fatal(got)
	}
	if got := get(projects, "", 200); got.Summary.All != 2 || got.Total != 2 || got.Items[0].Kind != "category" || got.Items[1].Kind != "project" {
		t.Fatal(got)
	}
	if got := get(reader, "kind=project", 200); got.Summary.All != 3 || got.Total != 0 {
		t.Fatal(got)
	}
	first := get(full, "", 200)
	if first.Summary.All != 6 || first.Summary.Issues["不收录"] != 2 || first.Total != 6 || first.Page != 1 {
		t.Fatal(first)
	}
	var display [][3]string
	for _, item := range first.Items {
		if item.Revision == "" || item.Issues == nil || item.Related == nil {
			t.Fatal(item)
		}
		if item.Path == fixture.Redirect[0] {
			if item.Indexable || item.Title != "" || item.DescriptionSource != "重定向至 "+fixture.Redirect[1] {
				t.Fatal(item)
			}
			continue
		}
		wantIndexable := item.Kind != "category"
		if item.Indexable != wantIndexable {
			t.Fatal(item)
		}
		display = append(display, [3]string{item.Path, item.Title, item.Description})
	}
	if !reflect.DeepEqual(display, fixture.Rows) {
		t.Fatalf("实际文案 %v，官网样例 %v", display, fixture.Rows)
	}
	if got := get(full, "kind=page,news&indexable=true&per_page=1&page=99", 200); got.Total != 2 ||
		got.Page != 2 || got.Items[0].Kind != "news" || !reflect.DeepEqual(got.Summary, first.Summary) {
		t.Fatal(got)
	}
	if got := get(full, "indexable=false&issues="+url.QueryEscape("不收录,标题缺失"), 200); got.Total != 2 {
		t.Fatal(got)
	}
	// 固定更新时间，覆盖空白描述的正文回退和跨来源重复。
	must(tx.Model(&fixture.Page).UpdateColumns(map[string]any{
		"content":          "<p>第二版正文。</p>",
		"meta_description": "\ufeff\t",
	}).Error)
	must(tx.Model(&fixture.News).UpdateColumns(map[string]any{
		"meta_title": fixture.Rows[4][1],
		"content":    "底稿标记",
	}).Error)
	changed := get(full, "kind=page&q=current", 200)
	if changed.Total != 1 || changed.Items[0].Description != "第二版正文" || changed.Items[0].Revision == first.Items[1].Revision {
		t.Fatal(changed)
	}
	must(tx.Model(&fixture.Page).UpdateColumn("content", "<p>第三版正文。</p>").Error)
	if got := get(full, "kind=page&q=current", 200); got.Total != 1 || got.Items[0].Description != "第三版正文" ||
		got.Items[0].Revision == changed.Items[0].Revision {
		t.Fatal(got)
	}
	// checkNews 检查筛选前的跨来源问题不会因切换账号或撤权而泄漏。
	checkNews := func(token string, visible bool) {
		t.Helper()
		got := get(token, "kind=news", 200)
		if got.Total != 1 || slices.Contains(got.Items[0].Issues, "标题重复") != visible {
			t.Fatal(got)
		}
		if visible {
			if got.Summary.Issues["标题重复"] != 2 || len(got.Items[0].Related) != 1 || got.Items[0].Related[0].Kind != "project" {
				t.Fatal(got)
			}
		} else if got.Summary.All != 3 || got.Summary.Issues["标题重复"] != 0 || len(got.Items[0].Related) != 0 {
			t.Fatal(got)
		}
	}
	checkNews(full, true)
	checkNews(reader, false)
	checkNews(full, true)
	must(repo.RBAC.ReplaceUserPermissionOverrides(uid, []repository.PermissionOverrideInput{
		{
			PermissionCode: "projects:read",
			Effect:         "deny",
		},
		{
			PermissionCode: "settings:read",
			Effect:         "deny",
		},
	}))
	checkNews(full, false)
	must(repo.RBAC.ReplaceUserPermissionOverrides(uid, nil))
	member := model.ProjectCategoryMembership{
		CategoryID: fixture.Category.ID,
		ProjectID:  fixture.Project.ID,
	}
	must(tx.Create(&member).Error)
	if got := get(full, "kind=category&indexable=true", 200); got.Total != 1 || !slices.Contains(got.Items[0].Issues, "内容回退") {
		t.Fatal(got)
	}
	editor, _ := account("wb-editor", "pages:read", "pages:write", "projects:read", "projects:write", "ai:seo")
	pagesOnly, _ := account("wb-editor-pages", "pages:read", "pages:write", "ai:seo")
	// request 在真实权限中间件后核对按需查询的状态与字段。
	request := func(token, method, path string, body, target any, status int) {
		t.Helper()
		payload, err := json.Marshal(body)
		must(err)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/admin/seo-workbench/"+path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s 状态码 %d，响应 %s", path, rec.Code, rec.Body)
		}
		if status == 200 {
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(rec.Header())
			}
			var reply struct {
				// Data 是本次被测接口返回的数据。
				Data json.RawMessage `json:"data"`
			}
			must(json.Unmarshal(rec.Body.Bytes(), &reply))
			must(json.Unmarshal(reply.Data, target))
		}
	}
	var paths struct {
		// Items 用于验证路径目录的字段白名单。
		Items []map[string]any `json:"items"`
	}
	request(reader, "GET", "paths", nil, &paths, 200)
	if len(paths.Items) != get(reader, "", 200).Total {
		t.Fatal(paths)
	}
	for _, item := range paths.Items {
		if len(item) != 5 || item["id"] == nil || item["subject"] == nil || item["path"] == nil || item["indexable"] == nil ||
			(item["kind"] != "page" && item["kind"] != "news") {
			t.Fatal(item)
		}
	}
	// ref 从实际列表领取版本，覆盖 SQL 投影与完整模型的版本一致性。
	ref := func(kind string) dto.WorkbenchRef {
		t.Helper()
		row := get(full, "kind="+kind, 200).Items[0]
		return dto.WorkbenchRef{
			Kind:     row.Kind,
			ID:       row.ID,
			Revision: row.Revision,
		}
	}
	category, news, project := ref("category"), ref("news"), ref("project")
	selection := dto.WorkbenchSelection{
		Keys: []dto.WorkbenchKey{
			{
				Kind: category.Kind,
				ID:   category.ID,
			},
			{
				Kind: news.Kind,
				ID:   news.ID,
			},
		},
	}
	var selected dto.WorkbenchCheckResult
	request(reader, "POST", "check?page=10", selection, &selected, 200)
	if selected.Total != 1 || selected.Page != 1 || selected.Items[0].Kind != "news" || selected.Summary.All != len(paths.Items) {
		t.Fatal(selected)
	}
	var drafts []dto.WorkbenchDraft
	mixed := dto.WorkbenchDraftRequest{
		Items: []dto.WorkbenchRef{category, news},
	}
	request(full, "POST", "drafts", mixed, nil, 403)
	request(pagesOnly, "POST", "drafts", mixed, nil, 403)
	request(editor, "POST", "drafts", mixed, &drafts, 200)
	if len(drafts) != 2 || drafts[0].Content != fixture.Category.Intro || drafts[0].BaseRevision == "" || drafts[1].Content != fixture.News.Content {
		t.Fatal(drafts)
	}
	category.BaseRevision = drafts[0].BaseRevision
	var group model.ProjectCategory
	request(editor, "POST", "editor", category, &group, 200)
	if group.ID != category.ID || group.Intro != fixture.Category.Intro {
		t.Fatal(group)
	}
	var projectRow dto.AdminProject
	request(editor, "POST", "editor", project, &projectRow, 200)
	if projectRow.ID != project.ID || !slices.Contains(projectRow.CategoryIDs, category.ID) {
		t.Fatal(projectRow)
	}
	request(reader, "POST", "editor", news, nil, 403)
	request(editor, "POST", "drafts", dto.WorkbenchDraftRequest{Items: []dto.WorkbenchRef{project}}, nil, 400)
	request(editor, "POST", "drafts", dto.WorkbenchDraftRequest{Items: slices.Repeat([]dto.WorkbenchRef{news}, 21)}, nil, 400)
	must(tx.Delete(&member).Error)
	request(editor, "POST", "drafts", mixed, &drafts, 200)
	if len(drafts) != 1 || drafts[0].Kind != "news" {
		t.Fatal(drafts)
	}
	request(editor, "POST", "editor", category, nil, 409)
	if got := get(full, "kind=category&indexable=true", 200); got.Total != 0 || got.Page != 1 {
		t.Fatal(got)
	}
	must(tx.Create(&member).Error)
	must(tx.Model(&fixture.Project).Update("status", 0).Error)
	if got := get(full, "kind=project,category", 200); got.Total != 1 || got.Items[0].Indexable || got.Summary.Issues["标题重复"] != 0 {
		t.Fatal(got)
	}
	must(tx.Model(&fixture.Project).Update("status", 1).Error)
	checkNews(full, true)
	must(tx.Delete(&fixture.Project).Error)
	if got := get(full, "kind=project,category", 200); got.Total != 1 || got.Items[0].Indexable {
		t.Fatal(got)
	}
	fixture.Site.SiteName, fixture.Site.SeoTitle = "星河", ""
	setSite()
	if got := get(full, "kind=home", 200); got.Total != 1 || got.Items[0].Title != "星河" ||
		!slices.Equal(got.Items[0].Issues, []string{"全站回退"}) {
		t.Fatal(got)
	}
	must(tx.Model(&fixture.News).Update("status", "draft").Error)
	if got := get(full, fmt.Sprintf("focus_id=%d", fixture.News.ID), 200); got.Total != 0 {
		t.Fatal(got)
	}
	must(tx.Delete(&fixture.Page).Error)
	if got := get(reader, "", 200); got.Total != 1 || got.Items[0].Path != fixture.Redirect[0] {
		t.Fatal(got)
	}
	must(tx.Model(&model.User{}).Where("id = ?", uid).Update("status", 0).Error)
	get(full, "", 403)
}

// measureWorkbenchCheck 按同一批文章比较首次检查、翻页、返回和手动刷新，不以机器耗时作为通过条件。
func measureWorkbenchCheck(t *testing.T, tx *gorm.DB, engine *gin.Engine, prefix string) {
	t.Helper()
	var tables []string
	// record 只统计处理器的读取，不包含测试装配、权限装载和事务管理语句。
	record := func(db *gorm.DB) {
		tables = append(tables, db.Statement.Table)
	}
	if err := tx.Callback().Query().After("gorm:query").Register("test:count_workbench", record); err != nil {
		t.Fatal(err)
	}
	var first []byte
	for _, query := range []string{"page=1", "page=2", "page=1", "page=1&refresh=true"} {
		tables = nil
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/admin/seo-workbench/check?q="+prefix+"&"+query, nil)
		start := time.Now()
		engine.ServeHTTP(rec, req)
		t.Logf("全站检查 %s，查询 %d 次，耗时 %v，响应 %d 字节", query, len(tables), time.Since(start), rec.Body.Len())
		if rec.Code != 200 || !slices.Equal(tables, []string{"site_settings", "pages", "project_categories", "projects"}) {
			t.Fatal(rec.Code, tables)
		}
		var reply struct {
			// Data 为全站筛选结果。
			Data dto.WorkbenchCheckResult `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || reply.Data.Total != 896 || len(reply.Data.Items) != 20 {
			t.Fatal(err, reply.Data.Total)
		}
		if first == nil {
			first = rec.Body.Bytes()
		} else if query == "page=2" {
			if reply.Data.Page != 2 || bytes.Equal(rec.Body.Bytes(), first) {
				t.Fatal("未切换到第二页")
			}
		} else if !bytes.Equal(rec.Body.Bytes(), first) {
			t.Fatal("相同来源的第一页结果发生变化", query)
		}
	}
}
