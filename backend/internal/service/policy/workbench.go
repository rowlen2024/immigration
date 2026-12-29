package policy

import (
	"context"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/service/workbenchseo"
)

// Workbench 按全站已发布文章计算搜索文案问题，为返回页附上编辑版本。
func (s *Service) Workbench(ctx context.Context, filter dto.WorkbenchFilter, cfg dto.PublicSiteConfig) (dto.WorkbenchResult, error) {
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
		var err error
		result, err = tx.Workbench(filter, audit)
		return err
	})
	for i := range result.Items {
		src := &result.Items[i].Source
		src.BaseRevision = snapshot.Page(src.Page)
	}
	return result, err
}
