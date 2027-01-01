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
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWorkbenchCheckMySQL 与官网 SSR 共用样例，并用不同用户的真实授权交替请求同一个服务实例。
func TestWorkbenchCheckMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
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
	for _, invalid := range []string{"kind=other", "kind=news,%20page", "issues=unknown", "page=0", "per_page=21", "indexable=maybe", "correction=unknown", "handling=unknown-state"} {
		get(full, invalid, 400)
	}
	t.Run("纠错按本人最新可见任务筛选且不污染全站索引", func(t *testing.T) {
		get(reader, "correction=unchecked", 403)
		get(reader, "handling=pending", 403)
		// 轻量轮询与完整检查的跨页基准一致，响应只允许三个任务字段。
		checkActive := func(token string, want ...dto.ActiveCorrection) {
			t.Helper()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/api/v1/admin/ai-corrections/active", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			engine.ServeHTTP(rec, req)
			var reply struct{ Data json.RawMessage }
			must(json.Unmarshal(rec.Body.Bytes(), &reply))
			want = append([]dto.ActiveCorrection{}, want...)
			expected, err := json.Marshal(gin.H{"items": want})
			must(err)
			if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || !bytes.Equal(reply.Data, expected) {
				t.Fatalf("活动任务不符，得到 %d %s，期望 %s", rec.Code, rec.Body, expected)
			}
			progress := get(token, "correction=all&kind=page&per_page=1", 200).Progress
			if progress == nil || progress.Active != len(want) || !reflect.DeepEqual(progress.ActiveTasks, want) {
				t.Fatalf("完整检查与活动任务不一致: %+v", progress)
			}
		}
		perms := []string{"pages:read", "pages:write", "ai:seo", "ai:body"}
		editor, owner := account("wb-correction", perms...)
		other, otherID := account("wb-other", perms...)
		var news model.Page
		must(tx.First(&news, fixture.News.ID).Error)
		add := func(uid, pid uint64, status, revision string, linked bool) uint64 {
			task := model.CorrectionTask{UserID: uid, PageID: pid, RequestID: fmt.Sprintf("%d-%s-%t", uid, status, linked),
				Status: status, BaseRevision: revision, RequiresProjects: linked}
			must(tx.Create(&task).Error)
			return task.ID
		}
		add(owner, news.ID, "expired", "", false)
		add(owner, fixture.Page.ID, "failed", "", false)
		draft := model.Page{Title: "草稿不进入工作台", Slug: "wb-draft", Status: "draft", PageType: "news"}
		must(tx.Create(&draft).Error)
		add(owner, draft.ID, "running", "", false)
		if got := get(editor, "correction=recheck&per_page=1&page=2", 200); got.Total != 2 || got.Page != 2 ||
			got.Progress == nil || got.Progress.Recheck != 2 || got.Items[0].ID != news.ID {
			t.Fatal(got)
		}
		base := snapshot.Page(news)
		add(owner, news.ID, "completed", base, false)
		current := add(owner, news.ID, "partial", base, false)
		add(owner, news.ID, "running", base, true)
		queued := add(otherID, news.ID, "queued", base, false)
		checkActive(editor)
		newsTask := dto.ActiveCorrection{ID: queued, PageID: news.ID, Status: "queued"}
		checkActive(other, newsTask)
		got := get(editor, "correction=partial&kind=news", 200)
		if got.Total != 1 || got.Summary.All != 3 || got.Items[0].Correction.ID != current ||
			got.Progress.Today != 1 || got.Progress.Active != 0 || got.Progress.Recheck != 1 {
			t.Fatal(got)
		}
		if got = get(other, "correction=unchecked", 200); got.Total != 1 || got.Items[0].ID != fixture.Page.ID ||
			got.Progress.Today != 0 || got.Progress.Active != 1 || got.Progress.Recheck != 0 {
			t.Fatal(got)
		}
		if got = get(editor, "correction=all", 200); got.Total != 3 || got.Progress == nil {
			t.Fatal(got)
		}
		// 关联项目后丧失纠错资格，原有 SEO 行仍可见，不得误显示为「未检查」。
		link := model.ProjectNews{ProjectID: fixture.Project.ID, PageID: news.ID}
		must(tx.Create(&link).Error)
		checkActive(other)
		if got = get(editor, "correction=all&kind=news", 200); got.Total != 1 || got.Items[0].Correction != nil || got.Progress.Today != 0 {
			t.Fatal("关联项目可见性不符", got)
		}
		must(tx.Where("project_id=? AND page_id=?", link.ProjectID, link.PageID).Delete(&model.ProjectNews{}).Error)
		running := add(otherID, fixture.Page.ID, "running", "", false)
		pageTask := dto.ActiveCorrection{ID: running, PageID: fixture.Page.ID, Status: "running"}
		add(otherID, news.ID, "completed", base, true)
		checkActive(other, pageTask, newsTask)
		add(otherID, news.ID, "failed", base, false)
		checkActive(other, pageTask)
		if got = get(reader, "", 200); got.Progress != nil || slices.ContainsFunc(got.Items, func(i dto.WorkbenchItem) bool { return i.Correction != nil }) {
			t.Fatal("账号状态进入共享索引", got)
		}
		staleID := add(owner, news.ID, "partial", "old", true)
		var role model.Role
		must(tx.Where("code=?", "wb-correction").First(&role).Error)
		must(repo.RBAC.ReplaceRolePermissions(role.ID, append(perms, "projects:read")))
		checkActive(editor)
		if got = get(editor, "correction=partial&kind=news", 200); got.Total != 1 || !got.Items[0].Correction.Stale || got.Progress.Recheck != 1 || got.Progress.Partial != 1 {
			t.Fatal("后续编辑不应覆盖报告结果", got)
		}
		if got.Progress.Handling["unavailable"] != 1 {
			t.Fatal("受限无建议应单列", got)
		}
		must(tx.Model(&model.CorrectionTask{}).Where("id=?", staleID).Update("finding_count", 2).Error)
		must(tx.Create(&model.CorrectionReport{TaskID: staleID, Body: []byte("工作台不得读取密文")}).Error)
		items := []model.CorrectionFinding{{TaskID: staleID, Decision: "accepted"}, {TaskID: staleID, Decision: "ignored"}}
		must(tx.Create(&items).Error)
		for _, c := range []struct {
			decision, handling string
			saved              int
		}{
			{"accepted", "unknown", 0}, {"selected", "pending", 0}, {"saved", "handled", 1}, {"ignored", "handled", 0},
		} {
			must(tx.Model(&items[0]).Update("decision", c.decision).Error)
			got = get(editor, "correction=partial&handling="+c.handling, 200)
			if got.Total != 1 || got.Progress.Handling[c.handling] != 1 || got.Progress.Partial != 1 || got.Progress.Recheck != 1 {
				t.Fatal(c, got)
			}
			item := got.Items[0].Correction
			if item.ID != staleID || !item.Stale || item.SavedCount != c.saved || item.Status != "partial" || item.HandlingState != c.handling || item.IgnoredCount < 1 {
				t.Fatal(c, item)
			}
			if other := get(editor, "correction=completed&handling="+c.handling, 200); other.Total != 0 {
				t.Fatal("两类筛选必须取交集", other)
			}
		}
		if got = get(editor, "handling=handled", 200); got.Total != 1 || got.Items[0].Correction.IgnoredCount != 2 {
			t.Fatal("仅筛选处理状态", got)
		}
	})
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
	request(reader, "POST", "check?correction=recheck", selection, nil, 403)
	checker, _ := account("wb-scope-correction", "pages:read", "pages:write", "ai:seo", "ai:body", "projects:read")
	request(checker, "POST", "check?correction=unchecked&page=2", selection, &selected, 200)
	if selected.Page != 1 || selected.Total != 1 || selected.Items[0].Kind != "news" || selected.Items[0].Correction.State != "unchecked" {
		t.Fatal("搜索表现选中范围未与纠错筛选取交集", selected)
	}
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
