//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证正文依据、SEO 复核范围与旧审核记录的兼容
//
//  Date: 2026-12-22
//  Author: mixlinker

package service

import (
	"fmt"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// TestPolicySEOReview 验证仅改搜索信息时仍然优先提示撤回与实质政策变化。
func TestPolicySEOReview(t *testing.T) {
	// today 固定政策匹配时点。
	const today = "2026-12-20"
	r := examplePolicy()
	old := writingVersion(1, r)
	page := model.Page{
		ID:       71,
		Title:    "香港进修受养人就业条件",
		PageType: "news",
		Content:  "<p>就业条件</p>",
	}
	ref := model.PagePolicyRef{
		PageID:      page.ID,
		PolicyID:    7,
		Version:     1,
		Scope:       r.Scope,
		Quote:       page.Title,
		SavedDigest: fmt.Sprintf("%x", page.ReviewDigest()),
		BodyDigest:  fmt.Sprintf("%x", page.BodyDigest()),
	}
	// classify 使用与政策影响列表一致的时点和原引用。
	classify := func(versions ...repository.VersionState) dto.PolicyPageReview {
		return classifyPolicyPages(repository.PolicyReviewsQuery{Today: today}, []model.Page{page}, []model.PagePolicyRef{ref}, versions)[0]
	}
	page.SortOrder = 7
	page.CoverImage = "cover.webp"
	if got := classify(old); got.Status != writingUnchanged {
		t.Fatal(got)
	}
	ref.Stale = true
	for _, text := range []string{"品牌", "就业条件！", "费用 100 元", "截至 2030 年", "每月改为每年", "不能就业"} {
		page.MetaTitle = text
		if got := classify(old); got.Status != writingReview || !strings.Contains(got.Reason, "仅 SEO 待核") {
			t.Fatal(text, got)
		}
	}
	savedBody := ref.BodyDigest
	ref.BodyDigest = "损坏"
	if got := classify(old); got.Status != writingReview || strings.Contains(got.Reason, "仅 SEO") {
		t.Fatal("正文摘要损坏后仍复用旧审核", got)
	}
	ref.BodyDigest = savedBody
	scope := repository.PolicyReviewsQuery{
		Today:    today,
		PolicyID: ref.PolicyID,
	}
	scoped := classifyPolicyPages(scope, []model.Page{page}, []model.PagePolicyRef{ref}, []repository.VersionState{old})[0]
	if scoped.Status != writingReview || !strings.Contains(scoped.Reason, "其他引用") {
		t.Fatal("单项政策不能替整页下结论", scoped)
	}
	r.ValidFrom = "2026-01-01"
	r.Conclusion = "适用条件发生变化。"
	next := writingVersion(2, r)
	if got := classify(old, next); got.Status != writingRevise || got.Suggestion == "" || !strings.Contains(got.Reason, "搜索标题") {
		t.Fatal(got)
	}
	old.Withdrawn = true
	if got := classify(old, next); got.Status != writingReview || strings.Contains(got.Reason, "仅 SEO") || !strings.Contains(got.Reason, "撤回") {
		t.Fatal(got)
	}
	old.Withdrawn = false
	page.Content = "<p>实质修改</p>"
	if got := classify(old); got.Status != writingReview || strings.Contains(got.Reason, "仅 SEO") {
		t.Fatal(got)
	}
}

// TestPolicySEOLegacyMySQL 通过实际页面行锁、摘要补录和待复查筛选验证旧稿升级。
func TestPolicySEOLegacyMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	pages := NewPageService(repo.Page, repo.Nav)
	policies := NewPolicyService(repo.Policies)
	for i, kind := range []string{"有效旧稿", "已标旧", "损坏摘要", "已审新稿"} {
		page := model.Page{
			Title:    "整理材料",
			Content:  "<p>分类归档</p>",
			PageType: "default",
			Slug:     fmt.Sprintf("scope-test-%d", i),
			Template: "default",
			Status:   "draft",
		}
		if err := tx.Create(&page).Error; err != nil {
			t.Fatal(err)
		}
		ref := model.PagePolicyRef{
			PageID:      page.ID,
			SavedDigest: fmt.Sprintf("%x", factDigest([]string{page.PageType, page.Title, page.Content, "", ""})),
			Stale:       kind == "已标旧",
		}
		if kind == "损坏摘要" {
			ref.SavedDigest = "损坏"
		}
		if kind == "已审新稿" {
			ref.BodyDigest = fmt.Sprintf("%x", page.BodyDigest())
		}
		if err := tx.Create(&ref).Error; err != nil {
			t.Fatal(err)
		}
		// change 按编辑器读取的最新版本保存，不直接修改引用。
		change := func(description, content string) {
			t.Helper()
			current, err := repo.Page.WritingPage(t.Context(), page.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			_, err = pages.Update(page.ID, dto.UpdatePageRequest{
				BaseRevision:    writingRevision(current),
				Title:           page.Title,
				Content:         content,
				PageType:        page.PageType,
				Slug:            page.Slug,
				Template:        page.Template,
				Status:          page.Status,
				MetaDescription: description,
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		// check 既检查待核提示，也检查整稿摘要未被 SEO 编辑覆盖。
		check := func(onlySEO bool) {
			t.Helper()
			var saved model.PagePolicyRef
			if err := tx.First(&saved, ref.ID).Error; err != nil || !saved.Stale || saved.SavedDigest != ref.SavedDigest {
				t.Fatal(kind, saved, err)
			}
			result, err := policies.ReviewPages(t.Context(), 0, 0, "review", 1, 100)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range result.Items {
				if v.PageID == page.ID {
					if strings.Contains(v.Reason, "仅 SEO 待核") != onlySEO {
						t.Fatal(kind, v)
					}
					return
				}
			}
			t.Fatalf("%s 未进入待核列表", kind)
		}
		for _, text := range []string{"新描述", "新描述！"} {
			change(text, page.Content)
			check(kind == "有效旧稿" || kind == "已审新稿")
		}
		change("修改后的描述", "<p>正文也已更新</p>")
		check(false)
	}
}
