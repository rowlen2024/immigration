//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证正文依据、SEO 复核范围与旧审核记录的兼容
//
//  Date: 2026-12-22
//  Author: mixlinker

package policy

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	pagesvc "mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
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
		return evidence.ClassifyPages(repository.PolicyReviewsQuery{Today: today}, []model.Page{page}, []model.PagePolicyRef{ref}, versions)[0]
	}
	page.SortOrder = 7
	page.CoverImage = "cover.webp"
	if got := classify(old); got.Status != evidence.Unchanged {
		t.Fatal(got)
	}
	ref.Stale = true
	if got := classify(old); got.Status != evidence.Unchanged || got.SEOReview != nil {
		t.Fatal("已恢复原稿仍被误判为待核", got)
	}
	for _, text := range []string{"品牌", "就业条件！", "费用 100 元", "截至 2030 年", "每月改为每年", "不能就业"} {
		page.MetaTitle = text
		if got := classify(old); got.Status != evidence.Review || !strings.Contains(got.Reason, "仅 SEO 待核") ||
			got.SEOReview == nil || got.SEOReview.Title != text || got.SEOReview.BaseRevision != snapshot.Page(page) {
			t.Fatal(text, got)
		}
	}
	savedBody := ref.BodyDigest
	ref.BodyDigest = "损坏"
	if got := classify(old); got.Status != evidence.Review || got.SEOReview != nil || strings.Contains(got.Reason, "仅 SEO") {
		t.Fatal("正文摘要损坏后仍复用旧审核", got)
	}
	ref.BodyDigest = savedBody
	scope := repository.PolicyReviewsQuery{
		Today:    today,
		PolicyID: ref.PolicyID,
	}
	scoped := evidence.ClassifyPages(scope, []model.Page{page}, []model.PagePolicyRef{ref}, []repository.VersionState{old})[0]
	if scoped.Status != evidence.Review || scoped.SEOReview != nil || !strings.Contains(scoped.Reason, "其他引用") {
		t.Fatal("单项政策不能替整页下结论", scoped)
	}
	r.ValidFrom = "2026-01-01"
	r.Conclusion = "适用条件发生变化。"
	next := writingVersion(2, r)
	if got := classify(old, next); got.Status != evidence.Revise || got.SEOReview != nil || got.Suggestion == "" || !strings.Contains(got.Reason, "搜索标题") {
		t.Fatal(got)
	}
	old.Withdrawn = true
	if got := classify(old, next); got.Status != evidence.Review || got.SEOReview != nil || strings.Contains(got.Reason, "仅 SEO") || !strings.Contains(got.Reason, "撤回") {
		t.Fatal(got)
	}
	old.Withdrawn = false
	page.Content = "<p>实质修改</p>"
	if got := classify(old); got.Status != evidence.Review || got.SEOReview != nil || strings.Contains(got.Reason, "仅 SEO") {
		t.Fatal(got)
	}
}

// TestPolicySEOLegacyMySQL 通过实际页面行锁、摘要补录和待复查筛选验证旧稿升级。
func TestPolicySEOLegacyMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	pages := pagesvc.New(repo.Page, repo.Nav, repo.PublicVersion)
	policies := New(repo.Policies)
	for i, kind := range []string{"有效旧稿", "已标旧", "损坏摘要", "已审新稿", "先改正文的旧稿"} {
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
			SavedDigest: fmt.Sprintf("%x", snapshot.Digest([]string{page.PageType, page.Title, page.Content, "", ""})),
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
				BaseRevision:    snapshot.Page(current),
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
			result, err := policies.ReviewPages(t.Context(), 0, 0, dto.PolicyReviewFilter{Status: "review"}, 1, 100)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range result.Items {
				if v.PageID == page.ID {
					if strings.Contains(v.Reason, "仅 SEO 待核") != onlySEO || (v.SEOReview != nil) != onlySEO {
						t.Fatal(kind, v)
					}
					return
				}
			}
			t.Fatalf("%s 未进入待核列表", kind)
		}
		if kind == "先改正文的旧稿" {
			change("", "<p>临时改稿</p>")
			check(false)
			change("", page.Content)
			var saved model.PagePolicyRef
			if err := tx.First(&saved, ref.ID).Error; err != nil || saved.Stale || saved.BodyDigest != fmt.Sprintf("%x", page.BodyDigest()) {
				t.Fatal("先改正文再恢复未能识别有效旧稿", saved, err)
			}
		}
		for _, text := range []string{"新描述", "新描述！"} {
			change(text, page.Content)
			check(kind == "有效旧稿" || kind == "已审新稿" || kind == "先改正文的旧稿")
		}
		change("修改后的描述", "<p>正文也已更新</p>")
		check(false)
		change("", page.Content)
		if kind == "已标旧" || kind == "损坏摘要" {
			check(false)
			continue
		}
		var restored model.PagePolicyRef
		if err := tx.First(&restored, ref.ID).Error; err != nil || restored.Stale || restored.SavedDigest != ref.SavedDigest {
			t.Fatal("恢复正文及 SEO 后未恢复原审核", kind, restored, err)
		}
		change("仅改描述", page.Content)
		check(true)
		change("", page.Content)
		if err := tx.First(&restored, ref.ID).Error; err != nil || restored.Stale {
			t.Fatal("仅恢复 SEO 后仍然待核", kind, restored, err)
		}
		change("人工确认的描述", page.Content)
		current, err := repo.Page.WritingPage(t.Context(), page.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := policies.ConfirmPageSEOReview(t.Context(), 19, page.ID, snapshot.Page(current)); err != nil {
			t.Fatal("没有政策主张的已审文章无法确认 SEO", err)
		}
		if err := tx.First(&restored, ref.ID).Error; err != nil || restored.Stale || restored.SavedDigest != fmt.Sprintf("%x", current.ReviewDigest()) {
			t.Fatal("人工确认后未更新摘要", kind, restored, err)
		}
	}
}

// TestPolicySEOConfirmMySQL 核对整页复核、锁内重新判断、引用保持和人工审计。
func TestPolicySEOConfirmMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repo := repository.New(tx)
	s := New(repo.Policies)
	// must 将初始化或读写失败定位到具体调用。
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	rule := examplePolicy()
	now := time.Now()
	head := model.Policy{
		PolicyKey:      "seo-review",
		CurrentVersion: 1,
		State:          "published",
		UpdatedAt:      now,
	}
	indexPolicy(&head, &rule)
	must(repo.Policies.Save(&head))
	version := writingVersion(1, rule).PolicyVersion
	version.PolicyID = head.ID
	must(repo.Policies.Publish(&version))
	run := model.PolicyMaintenance{
		PolicyID:    head.ID,
		Version:     1,
		CheckedOn:   evidence.Day(now),
		ReviewDueAt: evidence.Day(now.AddDate(0, 2, 0)),
	}
	must(tx.Create(&run).Error)
	page := model.Page{
		Title:      "香港进修受养人就业条件",
		Content:    rule.Conclusion,
		PageType:   "news",
		Slug:       "seo-confirm",
		Status:     "published",
		Tags:       []string{"测试"},
		CoverImage: "/uploads/cover.jpg",
	}
	must(tx.Create(&page).Error)
	ref := model.PagePolicyRef{
		PageID:      page.ID,
		PolicyID:    head.ID,
		Version:     1,
		Scope:       rule.Scope,
		Quote:       page.Title + "\n" + page.Content,
		SavedDigest: fmt.Sprintf("%x", page.ReviewDigest()),
		BodyDigest:  fmt.Sprintf("%x", page.BodyDigest()),
	}
	must(tx.Create(&ref).Error)
	// read 直接读取服务器用于编辑的完整页面，独立核对复核版本。
	read := func() model.Page {
		t.Helper()
		p, err := repo.Page.WritingPage(ctx, page.ID, false)
		must(err)
		return p
	}
	// pending 只核对本篇记录，避免其他测试数据影响判断。
	pending := func() *dto.PolicyPageReview {
		t.Helper()
		list, err := s.ReviewPages(ctx, 0, 0, dto.PolicyReviewFilter{Status: "review"}, 1, 100)
		must(err)
		for _, item := range list.Items {
			if item.PageID == page.ID {
				return &item
			}
		}
		return nil
	}
	// confirm 提交审核人看到的版本，拒绝时不能创建审计或修改引用。
	confirm := func(revision string, want error) {
		t.Helper()
		if err := s.ConfirmPageSEOReview(ctx, 19, page.ID, revision); !errors.Is(err, want) {
			t.Fatalf("确认结果为 %v，预期 %v", err, want)
		}
	}
	confirm(snapshot.Page(read()), ai.ErrConflict)
	// 通过真实行锁编辑 SEO，保留之前的正文审核。
	_, err := repo.Page.Edit(page.ID, func(p *model.Page, _ repository.PageRepository, _ repository.NavigationRepository) error {
		p.MetaDescription = "将就业条件与官方依据逐项核对。"
		return nil
	})
	must(err)
	previous := pending()
	if previous == nil || previous.SEOReview == nil || previous.SEOReview.Description != read().MetaDescription {
		t.Fatal("缺少人工复核内容", previous)
	}
	// 复核页打开后只动排序也会生成新的编辑版本。
	must(tx.Model(&page).Update("sort_order", 3).Error)
	confirm(previous.SEOReview.BaseRevision, ai.ErrConflict)
	before := read()
	current := pending()
	if current == nil || current.SEOReview == nil || current.SEOReview.BaseRevision != snapshot.Page(before) {
		t.Fatal("复核版本和页面版本不一致", current)
	}
	revision := current.SEOReview.BaseRevision
	run.Blocked = true
	must(tx.Save(&run).Error)
	confirm(revision, ai.ErrConflict)
	if item := pending(); item == nil || item.SEOReview != nil {
		t.Fatal("暂停的政策仍允许仅确认 SEO", item)
	}
	run.Blocked = false
	must(tx.Save(&run).Error)
	// 新增另一条待核引用，不能只参考原先可复用的单项政策。
	marker := model.PagePolicyRef{
		PageID: page.ID,
		Stale:  true,
	}
	must(tx.Create(&marker).Error)
	confirm(revision, ai.ErrConflict)
	if item := pending(); item == nil || item.SEOReview != nil {
		t.Fatal("忽略了另一条待核引用", item)
	}
	must(tx.Delete(&marker).Error)
	confirm(revision, nil)
	confirm(revision, ai.ErrConflict)
	if item := pending(); item != nil {
		t.Fatal("人工确认后仍在待复核清单", item)
	}
	if !reflect.DeepEqual(read(), before) {
		t.Fatal("人工复核改写了页面")
	}
	refs, err := repo.Policies.ReviewRefs([]uint64{page.ID}, 0, 0)
	must(err)
	ref.SavedDigest = fmt.Sprintf("%x", before.ReviewDigest())
	if !reflect.DeepEqual(refs, []model.PagePolicyRef{ref}) {
		t.Fatal("人工复核篡改了原有政策引用", refs)
	}
	var logs []model.OperationLog
	must(tx.Where("target = ? AND target_id = ? AND action = ?", "pages", page.ID, "confirm_seo").Find(&logs).Error)
	if len(logs) != 1 || logs[0].OperatorID == nil || *logs[0].OperatorID != 19 {
		t.Fatal("人工复核审计异常", logs)
	}
	run.Blocked = true
	must(tx.Save(&run).Error)
	if item := pending(); item == nil || item.SEOReview != nil {
		t.Fatal("人工确认后丢失后续政策变化", item)
	}
	must(tx.Delete(&page).Error)
	var missing *ai.Error
	if err := s.ConfirmPageSEOReview(ctx, 19, page.ID, revision); !errors.As(err, &missing) || missing.Code != 404 {
		t.Fatal("已删除的页面仍可确认", err)
	}
}
