//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  公开页面与后台响应字段对照
//
//  Date: 2026-12-23
//  Author: mixlinker

package page

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/internal/testimage"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/snapshot"
)

// TestPagePublicFields 固定公开列表、详情、关联卡片、预览和后台的字段及展示差异。
func TestPagePublicFields(t *testing.T) {
	testimage.Prepare(t, "cover.png", 320, 240)
	project := model.PageProject{
		ID:   8,
		Name: "关联项目",
		Slug: "project",
	}
	page := model.Page{
		ID:              12,
		ProjectID:       &project.ID,
		Title:           "新政",
		Slug:            "news/test",
		Content:         `<img src="/uploads/cover.png">`,
		CoverImage:      "/uploads/cover.png",
		Tags:            []string{" 政策 ", "政策", "资讯"},
		MetaTitle:       "政策标题",
		MetaDescription: "政策说明",
		Template:        "default",
		PageType:        "news",
		Status:          "published",
		SortOrder:       15,
		IsPinned:        true,
		CreatedAt:       time.Unix(100, 0).UTC(),
		UpdatedAt:       time.Unix(200, 0).UTC(),
	}
	var filter repository.PageFilter
	repo := &testfixture.PageRepo{
		FindAllFn: func(f repository.PageFilter) ([]model.Page, int64, error) {
			filter = f
			return []model.Page{page}, 1, nil
		},
		FindBySlugPublishedFn: func(string) (*model.Page, error) { return &page, nil },
		FindBySlugFn:          func(string) (*model.Page, error) { return &page, nil },
		FindProjectsByPageIDFn: func(uint64) ([]model.PageProject, error) {
			return []model.PageProject{project}, nil
		},
	}
	s := newTestPage(t, repo)
	// fields 固定旧版列表和详情的必返字段，避免随存储模型扩列。
	const fields = "id project_id title slug content cover_image tags meta_title meta_description template page_type status sort_order is_pinned created_at updated_at"
	// 逐字节对照原模型响应，覆盖空值、内容和时间序列化。
	check := func(got any, want model.Page, keys string) {
		t.Helper()
		testfixture.AssertCardFields(t, got, keys)
		actual, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := json.Marshal(want)
		if err != nil || !bytes.Equal(actual, expected) {
			t.Fatalf("响应不符，实际 %s，期望 %s，错误 %v", actual, expected, err)
		}
	}
	list, total, err := s.ListPublic()
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatal(list, total, err)
	}
	if filter != (repository.PageFilter{Public: true}) {
		t.Fatalf("公开列表应全量读取已发布文章，实际筛选为 %+v", filter)
	}
	want := page
	want.Tags = []string{"政策", "资讯"}
	want.CoverImageVariants = media.ResolveImageVariants(page.CoverImage, media.UploadContextPageCover)
	check(list[0], want, fields+" cover_image_variants")
	admin, _, err := s.List(dto.PageListRequest{})
	if err != nil || len(admin) != 1 || admin[0].BaseRevision != snapshot.Page(page) || admin[0].Content != page.Content {
		t.Fatal(admin, err)
	}
	if filter.Public {
		t.Fatal("后台列表不应使用公开筛选")
	}
	testfixture.AssertCardFields(t, admin[0], fields+" cover_image_variants base_revision")
	testfixture.AssertCardFields(t, card.RelatedPages([]model.Page{page})[0], "id title slug cover_image created_at cover_image_variants")
	detail, err := s.GetBySlug(page.Slug)
	if err != nil || len(detail.Projects) != 1 {
		t.Fatal(detail, err)
	}
	testfixture.AssertCardFields(t, detail.Projects[0], "id name slug")
	want.Content = media.DisplayRichText(page.Content)
	want.Projects = []model.PageProject{project}
	check(detail, want, fields+" cover_image_variants projects")
	preview, err := s.GetBySlugPreview(page.Slug)
	if err != nil {
		t.Fatal(err)
	}
	want.Projects = nil
	want.CoverImageVariants = nil
	check(preview, want, fields)
	page.ProjectID, page.CoverImage, page.Tags = nil, "", nil
	repo.FindProjectsByPageIDFn = func(uint64) ([]model.PageProject, error) { return []model.PageProject{}, nil }
	empty, err := s.GetBySlug(page.Slug)
	if err != nil {
		t.Fatal(err)
	}
	want.ProjectID, want.CoverImage, want.Tags = nil, "", []string{}
	check(empty, want, fields)
}
