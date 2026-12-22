package service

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
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func TestPolicyEffectiveEventWindow(t *testing.T) {
	const today = "2026-06-01"
	rule := examplePolicy()
	rule.Program, rule.Title = "春山计划", "春山计划的申请要求"
	rule.ValidUntil, rule.ReviewDueAt = "2025-04-01", "2025-04-01"
	old := writingVersion(1, rule)
	rule.ValidFrom, rule.ValidUntil, rule.ReviewDueAt = "2026-07-01", "", "2027-01-01"
	next := writingVersion(2, rule)
	next.ReviewerID, next.EditorID, next.SystemVerified = 0, 0, true
	other := next
	other.PolicyID, other.Blocked, other.Snapshot.Topic, other.Topic = 9, true, "其他事项", "其他事项"
	match := func(day, when string, want uint64) {
		t.Helper()
		in := policy.MatchRequest{Scope: rule.Scope, Text: rule.Title, EventDate: day, Historical: day != "" && day < when}
		set := writingPolicySet{[]repository.VersionState{old, next, other}, true}
		v, out := writingPolicyMatch(set, in, when)
		if want == 0 && (v != nil || len(out.Checks) != 0) || want != 0 && (v == nil || v.Version != want) {
			t.Fatalf("事件 %q，核对日 %s，期望版本 %d，得到 %+v", day, when, want, out)
		}
	}
	match("2025-03-31", today, 1)
	match("2025-04-01", today, 0)
	match("", today, 0)
	match("2026-07-01", today, 2)
	match("", "2026-07-01", 2)
	next.SystemVerified = false
	match("", "2026-07-01", 0)
	next.SystemVerified, next.Blocked = true, true
	old.ValidUntil, old.Snapshot.ValidUntil, old.Replaced = "", "", true
	old.ReviewDueAt, old.Snapshot.ReviewDueAt = "2026-07-01", "2026-07-01"
	match("", "2026-07-01", 0)
	match(today, "2026-07-01", 1)
	old.Blocked = true
	match(today, "2026-07-01", 0)
}

func TestPolicyEffectiveProofDigest(t *testing.T) {
	out := policy.FactMatch{Facts: []policy.Fact{{Checks: []policy.Check{{
		ID:         "K3V2",
		CheckedAt:  "2026-03-01",
		Conclusion: "合成结论",
	}}}}}
	before := factProofDigest(out)
	check := &out.Facts[0].Checks[0]
	if check.CheckedAt != "2026-03-01" {
		t.Fatal("签发凭证时改动了预览结果")
	}
	check.CheckedAt = "2026-04-01"
	if before != factProofDigest(out) {
		t.Fatal("同一版本的核验日变化导致凭证失效")
	}
	check.Conclusion = "不同结论"
	if before == factProofDigest(out) {
		t.Fatal("结论变化未影响凭证")
	}
}

func TestPolicyEffectiveSuggestion(t *testing.T) {
	prev := examplePolicy()
	updated := prev
	updated.Conditions = "办理时须提供材料。"
	updated.EffectiveOn = "2026-07-01"
	reason, advice := policyRevisionSuggestion("文章标题\n表头\n"+prev.Conclusion, prev, updated, 3)
	if !strings.Contains(reason, "条件、生效日") || !strings.Contains(advice, prev.Conclusion) ||
		!strings.Contains(advice, updated.Conditions) || !strings.Contains(advice, updated.EffectiveOn) ||
		strings.Contains(advice, "表头") || strings.Contains(advice, "建议改为") {
		t.Fatal(reason, advice)
	}
}

func TestPolicyEffectiveConsumersMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repo := repository.New(tx).Policies
	s := NewPolicyService(repo)
	now := time.Now()
	today, due := policyDay(now), policyDay(now.AddDate(0, 2, 0))
	rule := examplePolicy()
	head := model.Policy{PolicyKey: "test-effective-consumers", CurrentVersion: 1, State: "published", UpdatedAt: now}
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
	in := factSample("香港进修", "受养人可在港受雇。")
	out, err := s.MatchFacts(ctx, 12, in)
	must(err)
	if len(out.Facts) != 1 || len(out.Facts[0].Checks) != 1 {
		t.Fatal(out)
	}
	in.FactRevision = out.FactRevision
	work := exampleReviewWork()
	work.in.Subject = "香港进修受养人就业条件"
	work.proofs = []writingProof{{writingReference{Key: head.ID}, rule.Scope, out.Facts[0].Checks[0]}}
	must(work.revalidate(repo))
	page := model.Page{Title: work.in.Subject, PageType: "news", Slug: uuid.NewString(), Tags: []string{}, Content: rule.Conclusion}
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
	run := model.PolicyMaintenance{PolicyID: head.ID, Version: 1, CheckedOn: today, ReviewDueAt: due}
	must(tx.Create(&run).Error)
	head.ReviewDueAt = due
	must(repo.Save(&head))
	// 联表刷新时效，不修改已发布快照，已有凭证及文章继续可用。
	var raw model.PolicyVersion
	must(tx.Where("policy_id=? AND version=1", head.ID).Take(&raw).Error)
	if raw.Snapshot.CheckedAt != rule.CheckedAt || raw.ReviewDueAt != rule.ReviewDueAt {
		t.Fatal("续核改写了内容版本")
	}
	list, err := s.List(ctx, dto.PolicyQuery{Page: 1, PerPage: 5, Keyword: head.PolicyKey, ReviewBy: due})
	must(err)
	if len(list.Items) != 1 || list.Items[0].CheckedAt != today || list.Items[0].ReviewDueAt != due {
		t.Fatal(list)
	}
	detail, err := s.Detail(ctx, head.ID)
	must(err)
	if detail.Current == nil || detail.Current.Snapshot.CheckedAt != today || detail.Current.Snapshot.ReviewDueAt != due {
		t.Fatal(detail)
	}
	refreshed, err := s.MatchFacts(ctx, 12, in)
	must(err)
	if refreshed.Facts[0].Checks[0].CheckedAt != today {
		t.Fatal("复验未使用有效核验日")
	}
	must(work.revalidate(repo))
	pages, err := s.ReviewPages(ctx, head.ID, 1, "", 1, 10)
	must(err)
	if len(pages.Items) != 1 || pages.Items[0].Status != writingUnchanged || pages.Items[0].Suggestion != "" {
		t.Fatal(pages)
	}
	run.Blocked = true
	must(tx.Save(&run).Error)
	list, err = s.List(ctx, dto.PolicyQuery{Page: 1, PerPage: 5, Keyword: head.PolicyKey})
	must(err)
	if len(list.Items) != 1 || !list.Items[0].Blocked || list.Items[0].State != "published" {
		t.Fatal("阻断状态与发布工作流应分别展示", list)
	}
	if !errors.Is(work.revalidate(repo), aiConflict) {
		t.Fatal("已暂停的版本仍能采用")
	}
	if _, err = s.MatchFacts(ctx, 12, in); !errors.Is(err, policyChanged) {
		t.Fatal("已暂停的版本仍能通过凭证复验", err)
	}
	pages, err = s.ReviewPages(ctx, 0, 0, writingReview, 1, 100)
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
	if !errors.Is(work.revalidate(repo), aiConflict) {
		t.Fatal("未核验的自动版本导致旧版重新生效")
	}
	run.Version, run.SystemVerified = 2, true
	must(tx.Create(&run).Error)
	must(work.loadWritingHints(repo))
	if !slices.ContainsFunc(work.scopes, func(x repository.WritingScope) bool { return x.PolicyID == head.ID && x.Version == 2 }) {
		t.Fatal("写作目录未载入新核验的自动版本", work.scopes)
	}
	if !errors.Is(work.revalidate(repo), aiConflict) {
		t.Fatal("内容版本变化后旧依据仍可采用")
	}
	pages, err = s.ReviewPages(ctx, 0, 0, writingRevise, 1, 100)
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
