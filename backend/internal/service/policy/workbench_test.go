package policy

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

func TestWorkbenchGlobalMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	policies := New(repo.Policies)
	prefix := fmt.Sprintf("wb%d", time.Now().UnixNano())
	var rows []model.Page
	for i := range 25 {
		name := fmt.Sprintf("%s-%d", prefix, i)
		// 短 SEO 标题隔离精确重复和相似判定。
		p := model.Page{PageType: "news", Title: name, Slug: name, Content: "<p>底稿</p>", MetaTitle: fmt.Sprintf("标题%d", i), MetaDescription: name, Status: "published"}
		if i == 22 {
			p.PageType = "default"
			p.MetaTitle = rows[0].MetaTitle
		}
		if i == 23 {
			p.Status = "draft"
		}
		if err := tx.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if i == 24 {
			if err := tx.Delete(&p).Error; err != nil {
				t.Fatal(err)
			}
		}
		rows = append(rows, p)
	}
	page := rows[0]
	extra := model.Page{PageType: "other", Status: "published", Title: fmt.Sprintf("%s #%d", prefix, page.ID), Slug: prefix + "-other"}
	if err := tx.Create(&extra).Error; err != nil {
		t.Fatal(err)
	}
	positions, err := repo.Page.FindAuditSources([]uint64{page.ID})
	if err != nil || len(positions) != 1 {
		t.Fatal(err)
	}
	// 编辑器使用数据库读回的时区、毫秒精度和标签，不能直接使用 Create 的内存副本。
	if err := tx.First(&page, page.ID).Error; err != nil {
		t.Fatal(err)
	}
	ref := model.PagePolicyRef{PageID: page.ID, SavedDigest: fmt.Sprintf("%x", page.ReviewDigest()), BodyDigest: fmt.Sprintf("%x", page.BodyDigest())}
	if err := tx.Create(&ref).Error; err != nil {
		t.Fatal(err)
	}
	load := func(f dto.WorkbenchFilter, reviews bool) dto.WorkbenchResult {
		t.Helper()
		f.PerPage = 20
		if f.Query == "" {
			f.Query = prefix
		}
		r, err := policies.Workbench(t.Context(), f, reviews, dto.PublicSiteConfig{SiteName: "官网示例"})
		if err != nil {
			t.Fatal(err)
		}
		if reviews && (*r.Summary.Approved+*r.Summary.Pending != r.Summary.All || *r.Summary.Approved < 1 && f.State == "approved" && r.Total > 0) {
			t.Fatal(r.Summary)
		}
		return r
	}
	first := load(dto.WorkbenchFilter{Page: 1}, true)
	last := load(dto.WorkbenchFilter{Page: 43}, true)
	if first.Total != 23 || len(first.Items) != 20 || last.Page != 2 || len(last.Items) != 3 || *first.Summary.Pending != *last.Summary.Pending {
		t.Fatal(first.Total, last.Total, last.Page, last.Summary)
	}
	result := load(dto.WorkbenchFilter{Page: 45, State: "approved", Kind: "news", Issues: []string{"标题重复", "标题缺失"}}, true)
	if result.Total != 1 || result.Page != 1 || result.Summary.Issues["标题重复"] < 2 {
		t.Fatal(result.Total, result.Summary)
	}
	item := result.Items[0]
	if item.Source.ID != page.ID || item.Source.Position != positions[0].Position || item.Source.BaseRevision != snapshot.Page(page) || item.Review.Status != "approved" || len(item.Related) != 1 || item.Related[0].Path != "/pages/"+rows[22].Slug {
		t.Fatal(item)
	}
	byID := load(dto.WorkbenchFilter{Query: fmt.Sprintf("#%d", page.ID)}, false)
	if byID.Total != 1 || byID.Items[0].Review != nil || byID.Summary.Pending != nil || byID.Summary.Reasons != nil {
		t.Fatal(byID.Summary)
	}
	if got := load(dto.WorkbenchFilter{State: "pending", Reasons: []string{"review", "untracked"}, Kind: "page"}, true); got.Total != 1 || got.Items[0].Source.ID != rows[22].ID {
		t.Fatal(got.Total)
	}
	if got := load(dto.WorkbenchFilter{Page: 2, FocusID: rows[23].ID}, true); got.Page != 1 || got.Total != 0 || len(got.Items) != 0 {
		t.Fatal(got.Total)
	}
	// 未通过的候选稿不能覆盖已有凭据。无凭据时应可按待补证筛选。
	for i, result := range []string{"approved", "evidence", "evidence"} {
		p := rows[i/2]
		action := "candidate"
		if i == 0 {
			action = "original"
		}
		event := model.ArticleReviewEvent{PageID: p.ID, ActorID: 1, Digest: fmt.Sprintf("%x", p.ReviewDigest()), Action: action, Result: result, Total: 5, Assessed: 5}
		if i == 1 {
			raw := `{"requires_projects":true,"checks":[{"ref":"B1.S1","status":"unverified","reason":"核对时点"}]}`
			event.Detail, event.Missing = &raw, 1
		}
		err := repo.Policies.AddReviewEvent(event)
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := load(dto.WorkbenchFilter{State: "approved"}, true); got.Total != 1 || got.Items[0].Review.ApprovedAt == nil {
		t.Fatal(got.Total)
	}
	if got := load(dto.WorkbenchFilter{Reasons: []string{"evidence"}}, true); got.Total != 1 || got.Items[0].Source.ID != rows[1].ID {
		t.Fatal(got.Total)
	}
	statuses, err := policies.WorkbenchReviews(t.Context(), []uint64{rows[1].ID, rows[23].ID, rows[1].ID, page.ID})
	if err != nil || statuses.Total != 2 || statuses.Items[0].Status != "evidence" || statuses.Items[1].Status != "approved" {
		t.Fatal(statuses, err)
	}
	history, err := policies.ReviewHistory(t.Context(), page.ID, 1, 1)
	if err != nil || history.Total != 2 || len(history.Items) != 1 || !history.Items[0].Current || history.Items[0].Action != "candidate" || !history.Items[0].HasDetail {
		t.Fatal(history, err)
	}
	candidateID := history.Items[0].ID
	denied := func(pageID, eventID uint64, projects bool, code int) {
		t.Helper()
		detail, err := policies.ReviewDetail(t.Context(), pageID, eventID, projects)
		var failure *ai.Error
		if !errors.As(err, &failure) || failure.Code != code || len(detail.Checks)+len(detail.Evidence)+len(detail.Issues) != 0 {
			t.Fatal("越权或不存在的记录不得返回明细", detail, err)
		}
	}
	denied(rows[1].ID, candidateID, true, 404)
	denied(page.ID, candidateID, false, 403)
	if _, err = policies.ReviewHistory(t.Context(), rows[23].ID, 1, 20); err == nil {
		t.Fatal("草稿不可查询历史")
	}
	if err := tx.Model(&page).Update("meta_title", "修改后标题").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&ref).Update("stale", true).Error; err != nil {
		t.Fatal(err)
	}
	changed := load(dto.WorkbenchFilter{Reasons: []string{"seo"}}, true)
	if changed.Total != 1 || changed.Items[0].Review.SEOReview == nil || len(changed.Items[0].Related) > 0 {
		t.Fatal(changed.Total, changed.Summary)
	}
	if got := load(dto.WorkbenchFilter{State: "approved"}, true); got.Total != 0 {
		t.Fatal(got.Total)
	}
	history, err = policies.ReviewHistory(t.Context(), page.ID, 2, 1)
	if err != nil || len(history.Items) != 1 || history.Items[0].Current || history.Items[0].Action != "original" || history.Items[0].HasDetail {
		t.Fatal(history, err)
	}
	denied(page.ID, history.Items[0].ID, true, 404)
	detail, err := policies.ReviewDetail(t.Context(), page.ID, candidateID, true)
	if err != nil || len(detail.Checks) != 1 || detail.Checks[0].Reason != "核对时点" {
		t.Fatal("底稿变化后仍应能读取当时的工作稿记录", detail, err)
	}
	if err = policies.ConfirmPageSEOReview(t.Context(), 1, page.ID, changed.Items[0].Review.SEOReview.BaseRevision); err != nil {
		t.Fatal(err)
	}
	history, err = policies.ReviewHistory(t.Context(), page.ID, 1, 10)
	if err != nil || history.Total != 3 || !history.Items[0].Current || history.Items[0].Action != "seo" {
		t.Fatal(history, err)
	}
	if err := tx.Model(&page).Update("status", "draft").Error; err != nil {
		t.Fatal(err)
	}
	denied(page.ID, candidateID, true, 404)
	if err := tx.Model(&page).Update("status", "published").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&page).Error; err != nil {
		t.Fatal(err)
	}
	denied(page.ID, candidateID, true, 404)
}
