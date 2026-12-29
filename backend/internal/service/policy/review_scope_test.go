//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证正文依据、SEO 复核范围与旧审核记录的兼容
//
//  Date: 2026-12-22
//  Author: mixlinker

package policy

import (
	"fmt"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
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
	if got := classify(old); got.Status != evidence.Unchanged {
		t.Fatal("已恢复原稿仍被误判为待核", got)
	}
	for _, text := range []string{"品牌", "就业条件！", "费用 100 元", "截至 2030 年", "每月改为每年", "不能就业"} {
		page.MetaTitle = text
		if got := classify(old); got.Status != evidence.Review || !strings.Contains(got.Reason, "仅 SEO 待核") {
			t.Fatal(text, got)
		}
	}
	savedBody := ref.BodyDigest
	ref.BodyDigest = "损坏"
	if got := classify(old); got.Status != evidence.Review || strings.Contains(got.Reason, "仅 SEO") {
		t.Fatal("正文摘要损坏后仍复用旧审核", got)
	}
	ref.BodyDigest = savedBody
	r.ValidFrom = "2026-01-01"
	r.Conclusion = "适用条件发生变化。"
	next := writingVersion(2, r)
	if got := classify(old, next); got.Status != evidence.Revise || got.Suggestion == "" || !strings.Contains(got.Reason, "搜索标题") {
		t.Fatal(got)
	}
	old.Withdrawn = true
	if got := classify(old, next); got.Status != evidence.Review || strings.Contains(got.Reason, "仅 SEO") || !strings.Contains(got.Reason, "撤回") {
		t.Fatal(got)
	}
	old.Withdrawn = false
	page.Content = "<p>实质修改</p>"
	if got := classify(old); got.Status != evidence.Review || strings.Contains(got.Reason, "仅 SEO") {
		t.Fatal(got)
	}
}
