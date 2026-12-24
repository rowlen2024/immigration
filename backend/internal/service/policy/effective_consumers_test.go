//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策有效期在目录、检索及写作中的一致性测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPolicyEffectiveConsumersMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repos := repository.New(tx)
	repo := repos.Policies
	s := New(repo)
	now := time.Now()
	today, due := evidence.Day(now), evidence.Day(now.AddDate(0, 2, 0))
	rule := examplePolicy()
	head := model.Policy{
		PolicyKey:      "test-effective-consumers",
		CurrentVersion: 1,
		State:          "published",
		UpdatedAt:      now,
	}
	indexPolicy(&head, &rule)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(repo.Save(&head))
	v1 := writingVersion(1, rule).PolicyVersion
	v1.PolicyID = head.ID
	must(repo.Publish(&v1))
	const subject = "香港进修受养人就业条件"
	work := probeWritingPolicy(t, repos, subject, head.ID)
	if len(work.task.Evidence) != 1 {
		t.Fatal(work.task)
	}
	must(work.revalidate(t))
	page := model.Page{
		Title:    subject,
		PageType: "news",
		Slug:     uuid.NewString(),
		Tags:     []string{},
		Content:  rule.Conclusion,
	}
	must(tx.Create(&page).Error)
	ref := model.PagePolicyRef{
		PageID:      page.ID,
		PolicyID:    head.ID,
		Scope:       rule.Scope,
		Version:     1,
		Quote:       page.Title + "\n" + page.Content,
		SavedDigest: fmt.Sprintf("%x", page.ReviewDigest()),
	}
	must(tx.Create(&ref).Error)
	run := model.PolicyMaintenance{
		PolicyID:    head.ID,
		Version:     1,
		CheckedOn:   today,
		ReviewDueAt: due,
	}
	must(tx.Create(&run).Error)
	head.ReviewDueAt = due
	must(repo.Save(&head))
	// 联表刷新时效，不修改已发布快照，已有写作依据及文章继续可用。
	var raw model.PolicyVersion
	must(tx.Where("policy_id=? AND version=1", head.ID).Take(&raw).Error)
	if raw.Snapshot.CheckedAt != rule.CheckedAt || raw.ReviewDueAt != rule.ReviewDueAt {
		t.Fatal("续核改写了内容版本")
	}
	list, err := s.List(ctx, dto.PolicyQuery{
		Page:     1,
		PerPage:  5,
		Keyword:  head.PolicyKey,
		ReviewBy: due,
	})
	must(err)
	if len(list.Items) != 1 || list.Items[0].CheckedAt != today || list.Items[0].ReviewDueAt != due {
		t.Fatal(list)
	}
	detail, err := s.Detail(ctx, head.ID)
	must(err)
	if detail.Current == nil || detail.Current.Snapshot.CheckedAt != today || detail.Current.Snapshot.ReviewDueAt != due {
		t.Fatal(detail)
	}
	refreshed := probeWritingPolicy(t, repos, subject, head.ID).task.Evidence
	if len(refreshed) != 1 || refreshed[0].CheckedAt != today {
		t.Fatal("复验未使用有效核验日")
	}
	must(work.revalidate(t))
	pages, err := s.ReviewPages(ctx, head.ID, 1, dto.PolicyReviewFilter{}, 1, 10)
	must(err)
	if len(pages.Items) != 1 || pages.Items[0].Status != evidence.Unchanged || pages.Items[0].Suggestion != "" {
		t.Fatal(pages)
	}
	run.Blocked = true
	must(tx.Save(&run).Error)
	list, err = s.List(ctx, dto.PolicyQuery{
		Page:    1,
		PerPage: 5,
		Keyword: head.PolicyKey,
	})
	must(err)
	if len(list.Items) != 1 || !list.Items[0].Blocked || list.Items[0].State != "published" {
		t.Fatal("阻断状态与发布工作流应分别展示", list)
	}
	if !errors.Is(work.revalidate(t), ai.ErrConflict) {
		t.Fatal("已暂停的版本仍能采用")
	}
	refreshed = probeWritingPolicy(t, repos, subject, head.ID).task.Evidence
	if len(refreshed) != 0 {
		t.Fatal("已暂停的版本仍能作为新写作依据", refreshed)
	}
	pages, err = s.ReviewPages(ctx, 0, 0, dto.PolicyReviewFilter{Status: evidence.Review}, 1, 100)
	must(err)
	if !slices.ContainsFunc(pages.Items, func(i dto.PolicyPageReview) bool { return i.PageID == page.ID && i.Suggestion == "" }) {
		t.Fatal("工作台未列出被暂停的引用", pages)
	}
	// 新的系统版本必须独立核验。旧版即使解除暂停，也不能恢复为当前依据。
	run.Blocked = false
	must(tx.Save(&run).Error)
	rule.ValidFrom, rule.Conclusion = today, "合成的新就业限制。"
	v2 := writingVersion(2, rule).PolicyVersion
	v2.PolicyID, v2.EditorID, v2.ReviewerID = head.ID, 0, 0
	must(repo.Publish(&v2))
	head.CurrentVersion = 2
	must(repo.Save(&head))
	if !errors.Is(work.revalidate(t), ai.ErrConflict) {
		t.Fatal("未核验的自动版本导致旧版重新生效")
	}
	run.Version, run.SystemVerified = 2, true
	must(tx.Create(&run).Error)
	catalogue := probeWritingPolicy(t, repos, subject, head.ID).catalogue
	if !slices.ContainsFunc(catalogue, func(x repository.WritingScope) bool { return x.PolicyID == head.ID && x.Version == 2 }) {
		t.Fatal("写作目录未载入新核验的自动版本", catalogue)
	}
	if !errors.Is(work.revalidate(t), ai.ErrConflict) {
		t.Fatal("内容版本变化后旧依据仍可采用")
	}
	pages, err = s.ReviewPages(ctx, 0, 0, dto.PolicyReviewFilter{Status: evidence.Revise}, 1, 100)
	must(err)
	if !slices.ContainsFunc(pages.Items, func(i dto.PolicyPageReview) bool {
		return i.PageID == page.ID && strings.Contains(i.Suggestion, page.Content) && strings.Contains(i.Suggestion, rule.Conclusion) && strings.Contains(i.Reason, "结论")
	}) {
		t.Fatal("工作台缺少原句及新规建议", pages)
	}
	var saved model.Page
	must(tx.First(&saved, page.ID).Error)
	if saved.Content != page.Content {
		t.Fatal("生成建议时改动了文章")
	}
}
