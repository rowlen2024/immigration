package policy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/service/workbenchseo"
)

// Workbench 只有整页引用与当前底稿、政策和时点一致，才能显示通过。
func (s *Service) Workbench(ctx context.Context, filter dto.WorkbenchFilter, reviews bool, cfg dto.PublicSiteConfig) (dto.WorkbenchResult, error) {
	site := workbenchseo.Site{SiteName: cfg.SiteName, OrganizationName: cfg.OrganizationName, SEODescription: cfg.SeoDescription}
	audit := func(pages []model.Page) map[uint64]repository.WorkbenchSEO {
		results := s.seo.Analyze(site, pages, filter.Refresh)
		rows := make(map[uint64]repository.WorkbenchSEO, len(pages))
		for id, r := range results {
			rows[id] = repository.WorkbenchSEO{Title: r.Title, Description: r.Description, Issues: r.Issues, Related: r.Related}
		}
		return rows
	}
	var result dto.WorkbenchResult
	err := s.repo.ForRequest(ctx).Transaction(func(tx *repository.PolicyRepo) error {
		classify, err := workbenchClassifier(tx, reviews, nil)
		if err != nil {
			return err
		}
		result, err = tx.Workbench(filter, audit, classify)
		return err
	})
	for i := range result.Items {
		src := &result.Items[i].Source
		src.BaseRevision = snapshot.Page(src.Page)
	}
	return result, err
}

func workbenchClassifier(tx *repository.PolicyRepo, enabled bool, ids []uint64) (repository.ClassifyWorkbench, error) {
	if !enabled {
		return nil, nil
	}
	latest, approved, err := tx.LatestReviewEvents(ids)
	if err != nil {
		return nil, err
	}
	q := repository.PolicyReviewsQuery{Today: evidence.Day(time.Now()), Published: true}
	return func(pages []model.Page, links []model.PagePolicyRef, versions []repository.VersionState) []dto.WorkbenchReview {
		items := evidence.ClassifyPages(q, pages, links, versions)
		views := make([]dto.WorkbenchReview, len(items))
		for i, item := range items {
			views[i] = currentReview(pages[i], item, latest[item.PageID], approved[item.PageID])
		}
		return views
	}, nil
}

// WorkbenchReviews 为全站模式的文章行提供同一套复查状态，不向浏览器重复传送正文。
func (s *Service) WorkbenchReviews(ctx context.Context, ids []uint64) (dto.PolicyList[dto.WorkbenchReview], error) {
	out := dto.PolicyList[dto.WorkbenchReview]{Items: []dto.WorkbenchReview{}}
	err := s.repo.ForRequest(ctx).Transaction(func(tx *repository.PolicyRepo) error {
		pages, err := tx.PublishedReviewPages(ids)
		if err != nil || len(pages) == 0 {
			return err
		}
		visible := make([]uint64, len(pages))
		for i, p := range pages {
			visible[i] = p.ID
		}
		classify, err := workbenchClassifier(tx, true, visible)
		if err != nil {
			return err
		}
		links, versions, err := tx.ReviewData(visible, 0, 0)
		if err != nil {
			return err
		}
		out.Items = classify(pages, links, versions)
		out.Total = int64(len(out.Items))
		return nil
	})
	return out, err
}

// ReviewHistory 的 current 仅表示底稿一致，政策有效性仍以工作台当前结论为准。
func (s *Service) ReviewHistory(ctx context.Context, id uint64, page, size int) (dto.PolicyList[dto.ReviewHistoryItem], error) {
	out := dto.PolicyList[dto.ReviewHistoryItem]{Items: []dto.ReviewHistoryItem{}}
	err := s.repo.ForRequest(ctx).Transaction(func(tx *repository.PolicyRepo) error {
		p, events, total, err := tx.ArticleHistory(id, page, size)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &ai.Error{Code: 404, Message: "未找到已发布的文章"}
		}
		if err != nil {
			return err
		}
		digest := fmt.Sprintf("%x", p.ReviewDigest())
		out.Total = total
		for _, e := range events {
			out.Items = append(out.Items, dto.ReviewHistoryItem{
				ID: e.ID, CreatedAt: time.UnixMilli(e.CreatedAt), Action: e.Action, Result: e.Result,
				Total: e.Total, Assessed: e.Assessed, Missing: e.Missing, Current: digest == e.Digest, HasDetail: e.HasDetail,
			})
		}
		return nil
	})
	return out, err
}

// ReviewDetail 不重跑模型或查询当前政策。项目材料相关的历史与原任务保持相同读权限。
func (s *Service) ReviewDetail(ctx context.Context, pageID, eventID uint64, canReadProjects bool) (dto.ReviewHistoryDetail, error) {
	raw, err := s.repo.ForRequest(ctx).ArticleReviewDetail(pageID, eventID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.ReviewHistoryDetail{}, &ai.Error{Code: 404, Message: "未找到可查看的审查明细"}
	}
	if err != nil {
		return dto.ReviewHistoryDetail{}, err
	}
	var detail dto.ReviewHistoryDetail
	if err := json.Unmarshal([]byte(raw), &detail); err != nil {
		return dto.ReviewHistoryDetail{}, err
	}
	if detail.RequiresProjects && !canReadProjects {
		return dto.ReviewHistoryDetail{}, &ai.Error{Code: 403, Message: "查看此记录还需要项目读取权限"}
	}
	return detail, nil
}

// currentReview 依据优先于过程记录。候选稿的待办只细分尚无审核依据的文章。
func currentReview(p model.Page, item dto.PolicyPageReview, last, passed model.ArticleReviewEvent) dto.WorkbenchReview {
	view := dto.WorkbenchReview{PolicyPageReview: item}
	switch item.Status {
	case evidence.Unchanged, evidence.Historical:
		view.Status = "approved"
		if passed.ID != 0 && passed.Digest == fmt.Sprintf("%x", p.ReviewDigest()) {
			at := time.UnixMilli(passed.CreatedAt)
			view.ApprovedAt = &at
		}
	case "untracked":
		if last.ID == 0 {
			break
		}
		if last.Digest != fmt.Sprintf("%x", p.ReviewDigest()) || last.Result == "approved" {
			view.Status = "review"
			view.Reason = "保存稿或审核依据已变化，需重新核对当前版本。"
			break
		}
		subject := "上次原文审查"
		if last.Action == "candidate" {
			subject = "上次候选稿审查"
		}
		switch last.Result {
		case "evidence":
			view.Status = "evidence"
			view.Reason = subject + "仍缺少依据，请补证后重新审查。"
		case "revise":
			view.Status = "revise"
			view.Reason = subject + "发现需要修订的内容。"
		}
	}
	return view
}
