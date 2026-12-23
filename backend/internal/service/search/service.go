//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  站内常见问题与页面搜索
//
//  Date: 2026-12-23
//  Author: mixlinker

package search

import (
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/card"
)

// Service 在文章和常见问题中进行全文检索。
type Service struct {
	// faqRepo 检索常见问题。
	faqRepo repository.FAQRepository
	// pageRepo 读取关联页面。
	pageRepo repository.PageRepository
}

// New 组装站内检索的常见问题与文章来源。
func New(faqs repository.FAQRepository, pages repository.PageRepository) *Service {
	return &Service{
		faqRepo:  faqs,
		pageRepo: pages,
	}
}

// Search 在常见问题及文章中查找关键词。
func (s *Service) Search(keyword string) (*dto.SearchResults, error) {
	faqs, err := s.faqRepo.Search(keyword)
	if err != nil {
		return nil, fmt.Errorf("failed to search faqs: %w", err)
	}

	pages, err := s.pageRepo.Search(keyword)
	if err != nil {
		return nil, fmt.Errorf("failed to search pages: %w", err)
	}

	items := make([]dto.FAQItem, len(faqs))
	for i := range faqs {
		items[i] = card.FAQ(&faqs[i])
	}
	return &dto.SearchResults{
		FAQs:  items,
		Pages: card.RelatedPages(pages),
	}, nil
}
