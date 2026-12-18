package service

import "mygo-immigration/backend/internal/dto"

// 三类必需资源共用一个请求。任一查询失败时不返回残缺的数据集。
func (s *Service) SitemapResources() (*dto.SitemapResources, error) {
	projects, err := s.repo.Project.SitemapResources()
	if err != nil {
		return nil, err
	}
	pages, err := s.repo.Page.SitemapResources()
	if err != nil {
		return nil, err
	}
	cases, err := s.repo.Case.SitemapResources()
	if err != nil {
		return nil, err
	}
	return &dto.SitemapResources{Projects: projects, Pages: pages, Cases: cases}, nil
}
