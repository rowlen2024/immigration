package service

import (
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
)

// SearchService performs full-text search across content types.
type SearchService struct {
	faqRepo  repository.FAQRepository
	pageRepo repository.PageRepository
}

// Search searches FAQs and Pages for the given keyword.
func (s *SearchService) Search(keyword string) (*dto.SearchResults, error) {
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
		items[i] = faqItem(&faqs[i])
	}
	return &dto.SearchResults{FAQs: items, Pages: relatedPageCards(pages)}, nil
}
