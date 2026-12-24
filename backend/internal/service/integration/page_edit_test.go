//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  文章保存、审核和版本竞争回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPageAuditSourcesMySQL 复查列表按编号取稿时，交接位置和底稿必须与编辑器完全一致。
func TestPageAuditSourcesMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	svc := page.New(repos.Page, repos.Nav, repos.PublicVersion)
	prefix := fmt.Sprintf("audit-sources-%d", time.Now().UnixNano())
	rows := make([]model.Page, 23)
	for i := range rows {
		rows[i] = model.Page{
			Title:     fmt.Sprintf("文章 %d", i),
			Slug:      fmt.Sprintf("%s-%d", prefix, i),
			Content:   "<p>原稿</p>",
			Tags:      []string{"旧标签 ", "旧标签"},
			Status:    "published",
			IsPinned:  i > 0,
			SortOrder: i,
		}
	}
	rows[21].Status = "draft"
	if err := tx.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&rows[22]).Error; err != nil {
		t.Fatal(err)
	}
	// 首篇未置顶，至少排在 20 篇置顶文章之后；请求顺序刻意与列表顺序相反。
	items, err := svc.AuditSources([]uint64{rows[0].ID, rows[21].ID, rows[22].ID, rows[1].ID, rows[0].ID})
	if err != nil || len(items) != 2 || items[0].ID != rows[0].ID || items[1].ID != rows[1].ID || items[0].Position < 21 {
		t.Fatal("跨页定位未遵循请求顺序或已发布范围", items, err)
	}
	for _, item := range items {
		offset := int(item.Position) - 1
		list, _, err := svc.List(dto.PageListRequest{
			Status: "published",
			PaginationRequest: dto.PaginationRequest{
				Page:    offset/20 + 1,
				PerPage: 20,
			},
		})
		if err != nil || offset < 0 || offset%20 >= len(list) || !reflect.DeepEqual(list[offset%20], item.AdminPage) {
			t.Fatalf("文章 %d 的序号 %d 或底稿与编辑列表不符，错误 %v", item.ID, item.Position, err)
		}
	}
}

func TestPageEditAndStatusMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{})
	slug := fmt.Sprintf("edit-news-%d", time.Now().UnixNano())
	editor := model.User{
		Username: slug,
		Role:     "admin",
		Status:   1,
	}
	project := model.Project{
		Slug:   slug,
		Name:   slug,
		Status: 1,
	}
	row := model.Page{
		Slug:     slug,
		Title:    slug,
		Content:  "<p>旧稿</p>",
		PageType: "news",
		Status:   "draft",
		Tags:     []string{" old ", "old"},
	}
	for _, item := range []any{&editor, &project, &row} {
		if err := tx.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	read := func() model.Page {
		t.Helper()
		p, err := repos.Page.FindByID(row.ID)
		if err != nil {
			t.Fatal(err)
		}
		return *p
	}
	revision := func() string {
		t.Helper()
		all, total, err := svc.Page.List(dto.PageListRequest{Title: slug})
		if err != nil || total != 1 || len(all) != 1 {
			t.Fatal(total, err)
		}
		base, err := svc.Writing.WritingPageRevision(t.Context(), editor.ID, row.ID)
		if err != nil || all[0].BaseRevision == "" || all[0].BaseRevision != base["base_revision"] {
			t.Fatal("后台列表与 AI 底稿版本不一致", err)
		}
		return all[0].BaseRevision
	}
	status := func(value, base string, want error) {
		t.Helper()
		err := svc.Page.UpdateStatus(row.ID, dto.UpdatePageStatusRequest{
			Status:       value,
			BaseRevision: base,
		})
		if !errors.Is(err, want) {
			t.Fatalf("切换为 %s: %v，预期 %v", value, err, want)
		}
	}
	// 两名编辑打开同一旧稿，第二名先保存新稿并建立核验引用和项目关联。
	old := revision()
	draft := dto.UpdatePageRequest{
		BaseRevision:    old,
		Slug:            slug,
		Title:           slug + " 新稿",
		Content:         "<p>已核验的新稿</p>",
		Status:          "published",
		PageType:        "news",
		ProjectID:       &project.ID,
		MetaTitle:       "新标题",
		MetaDescription: "新摘要",
		Tags:            []string{" 公告 ", "公告", "分析"},
		CoverImage:      "/uploads/edit-cover.jpg",
		Template:        "default",
		SortOrder:       9,
		IsPinned:        true,
	}
	if _, err := svc.Page.Update(row.ID, draft); err != nil {
		t.Fatal(err)
	}
	if err := repos.Page.AddNewsProjects(row.ID, []uint64{project.ID}); err != nil {
		t.Fatal(err)
	}
	current := read()
	if !reflect.DeepEqual(current.Tags, []string{"公告", "分析"}) || current.ProjectID == nil || *current.ProjectID != project.ID {
		t.Fatal("整稿更新丢失标签或关联", current)
	}
	ref := model.PagePolicyRef{
		PageID:      row.ID,
		PolicyID:    71008,
		Version:     2,
		Scope:       policytest.Example().Scope,
		Quote:       "已核验的新稿",
		SavedDigest: fmt.Sprintf("%x", current.ReviewDigest()),
	}
	if err := tx.Create(&ref).Error; err != nil {
		t.Fatal(err)
	}
	check := func(want model.Page, stale bool) {
		t.Helper()
		if got := read(); !reflect.DeepEqual(got, want) {
			t.Fatalf("页面被意外改写，实际 %+v，预期 %+v", got, want)
		}
		var saved []model.PagePolicyRef
		expected := ref
		expected.Stale = stale
		if err := tx.Where("page_id=?", row.ID).Find(&saved).Error; err != nil || !reflect.DeepEqual(saved, []model.PagePolicyRef{expected}) {
			t.Fatal("政策引用与预期不符", saved, err)
		}
		var links []model.ProjectNews
		if err := tx.Where("page_id=?", row.ID).Find(&links).Error; err != nil || len(links) != 1 || links[0].ProjectID != project.ID {
			t.Fatal("项目关联与预期不符", links, err)
		}
	}
	latest := revision()
	if old == latest {
		t.Fatal("整稿修改未更新版本")
	}
	if _, err := svc.Page.Update(row.ID, dto.UpdatePageRequest{
		BaseRevision: old,
		Title:        slug,
		Content:      row.Content,
	}); !errors.Is(err, page.ErrPageConflict) {
		t.Fatal("旧编辑窗口覆盖新稿", err)
	}
	status("draft", old, page.ErrPageConflict)
	status("published", old, page.ErrPageConflict)
	status("published", latest, nil)
	check(current, false)
	public := func(visible bool) string {
		t.Helper()
		if p, err := svc.Page.GetBySlug(slug); visible {
			if err != nil || p.Content != current.Content || len(p.Projects) != 1 {
				t.Fatal(p, err)
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatal("下架后仍可公开访问", err)
		}
		key := "public:page:" + slug
		versions, err := svc.PublicVersion.Resolve([]string{key})
		if err != nil || versions[key] == "" {
			t.Fatal(versions, err)
		}
		return versions[key]
	}
	published := public(true)
	status("draft", latest, nil)
	current.Status, current.UpdatedAt = "draft", read().UpdatedAt
	check(current, false)
	hidden := public(false)
	if hidden == published {
		t.Fatal("下架未使公开版本失效")
	}
	status("published", latest, page.ErrPageConflict)
	status("published", revision(), nil)
	current.Status, current.UpdatedAt = "published", read().UpdatedAt
	check(current, false)
	if public(true) == hidden {
		t.Fatal("重新发布未刷新公开版本")
	}
	// 真正改变正文的整稿更新仍应标记引用待核验。
	draft.BaseRevision, draft.Content = revision(), "<p>改写后的正文</p>"
	if _, err := svc.Page.Update(row.ID, draft); err != nil {
		t.Fatal(err)
	}
	// 首次改动有效旧稿时补录修改前的正文摘要，避免恢复原稿后仍被列为待复核。
	ref.BodyDigest = fmt.Sprintf("%x", current.BodyDigest())
	current.Content, current.UpdatedAt = draft.Content, read().UpdatedAt
	check(current, true)
	last := revision()
	if err := tx.Delete(&row).Error; err != nil {
		t.Fatal(err)
	}
	status("draft", last, gorm.ErrRecordNotFound)
	draft.BaseRevision = last
	if _, err := svc.Page.Update(row.ID, draft); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("已删除页面不应被恢复", err)
	}
}

// 不同连接必须看见同一份初稿，因此使用隔离测试库中独立的临时记录。
func TestPageEditConcurrentMySQL(t *testing.T) {
	db := servicetest.Open(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := page.New(repos.Page, repos.Nav, repos.PublicVersion)
	row := model.Page{
		Slug:    fmt.Sprintf("concurrent-page-%d", time.Now().UnixNano()),
		Title:   "原稿",
		Content: "<p>原稿正文</p>",
		Status:  "draft",
	}
	if err := repos.Page.Create(&row); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := repos.Page.Delete(row.ID); err != nil {
			t.Error(err)
		}
	}()
	saved, err := repos.Page.FindByID(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	base := snapshot.Page(*saved)
	start := make(chan struct{})
	results := make(chan error, 3)
	for _, title := range []string{"编辑甲", "编辑乙"} {
		go func() {
			<-start
			_, err := svc.Update(row.ID, dto.UpdatePageRequest{
				BaseRevision: base,
				Title:        title,
				Content:      title,
				Slug:         row.Slug,
				Status:       "draft",
				PageType:     "default",
				Template:     "default",
			})
			results <- err
		}()
	}
	go func() {
		<-start
		results <- svc.UpdateStatus(row.ID, dto.UpdatePageStatusRequest{
			Status:       "published",
			BaseRevision: base,
		})
	}()
	close(start)
	success := 0
	for range 3 {
		if err := <-results; err == nil {
			success++
		} else if !errors.Is(err, page.ErrPageConflict) {
			t.Error(err)
		}
	}
	if success != 1 {
		t.Fatalf("同一底稿有 %d 次并发写入成功，预期 1", success)
	}
	last, err := repos.Page.FindByID(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !(last.Status == "published" && last.Title == row.Title && last.Content == row.Content) &&
		!(last.Status == "draft" && last.Title != row.Title && last.Content == last.Title) {
		t.Fatalf("混入了另一份写入: %+v", last)
	}
}
