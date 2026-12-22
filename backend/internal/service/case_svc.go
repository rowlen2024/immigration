package service

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"github.com/google/uuid"
	"golang.org/x/net/html"
)

type CaseService struct {
	repo          repository.CaseRepository
	homeConfigSvc *HomeConfigService
	versionRepo   *repository.PublicVersionRepo
}

func NewCaseService(repo repository.CaseRepository, homeConfigSvc *HomeConfigService) *CaseService {
	return &CaseService{repo: repo, homeConfigSvc: homeConfigSvc}
}

func (s *CaseService) RegisterPublicVersions(reg *PublicVersionRegistry) {
	reg.Register("public:cases:list", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.CasesVersion()
	})
	reg.Register("public:case:", func(key string) (repository.PublicVersion, error) {
		return s.versionRepo.CaseVersion(publicSlug(key, "public:case:"))
	})
}

func (s *CaseService) GetBySlug(slug string) (*dto.CaseDetail, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	c, err := s.repo.FindBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get case by slug: %w", err)
	}
	return &dto.CaseDetail{
		PublicCase: publicCase(c), Content: displayRichText(c.Content),
		InvestmentAmount: c.InvestmentAmount, ProcessingPeriod: c.ProcessingPeriod,
	}, nil
}

func (s *CaseService) List(req dto.CaseListRequest) ([]model.Case, int64, error) {
	cases, total, err := s.list(req, false)
	for i := range cases {
		cases[i].PhotoVariants = ResolveImageVariants(cases[i].PhotoURL, UploadContextCase)
	}
	return cases, total, err
}

func (s *CaseService) ListPublic(req dto.CaseListRequest) ([]dto.CaseListItem, int64, error) {
	cases, total, err := s.list(req, true)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.CaseListItem, len(cases))
	for i := range cases {
		c := &cases[i]
		items[i] = dto.CaseListItem{PublicCase: publicCase(c), Summary: caseSummary(c.Content)}
	}
	return items, total, nil
}

func (s *CaseService) list(req dto.CaseListRequest, public bool) ([]model.Case, int64, error) {
	cases, total, err := s.repo.FindAll(repository.CaseFilter{
		Public:      public,
		ProjectID:   req.ProjectID,
		CountryFrom: req.CountryFrom,
		Name:        req.Name,
		Page:        req.Page,
		PerPage:     req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list cases: %w", err)
	}
	return cases, total, nil
}

func casePreview(c *model.Case) dto.CasePreview {
	return dto.CasePreview{
		ID: c.ID, Slug: c.Slug, Name: c.Name, CountryFrom: c.CountryFrom,
		PhotoURL: c.PhotoURL, PhotoVariants: ResolveImageVariants(c.PhotoURL, UploadContextCase),
	}
}

func publicCase(c *model.Case) dto.PublicCase {
	item := dto.PublicCase{CasePreview: casePreview(c), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
	if c.Project != nil {
		option := projectOption(c.Project)
		item.Project = &option
	}
	return item
}

func projectCaseCards(cases []model.Case) []dto.ProjectCaseCard {
	cards := make([]dto.ProjectCaseCard, len(cases))
	for i := range cases {
		c := &cases[i]
		cards[i] = dto.ProjectCaseCard{
			CasePreview: casePreview(c), Summary: caseSummary(c.Content),
			InvestmentAmount: c.InvestmentAmount, ProcessingPeriod: c.ProcessingPeriod,
		}
	}
	return cards
}

// Extract visible text once for all case cards. The tokenizer decodes entities
// and lets us stop as soon as the preview is full, without building a DOM.
func caseSummary(content string) string {
	z := html.NewTokenizer(strings.NewReader(content))
	const limit = repository.CaseSummaryLength
	text := make([]rune, 0, limit+1)
	space, hidden := false, false
	for {
		switch token := z.Next(); token {
		case html.ErrorToken:
			return string(text)
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "style", "script", "iframe":
				hidden = token == html.StartTagToken
			case "p", "br", "div", "li", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
				space = true
			}
		case html.TextToken:
			if hidden {
				continue
			}
			for _, r := range string(z.Text()) {
				if unicode.IsSpace(r) {
					space = true
					continue
				}
				if space && len(text) > 0 {
					text = append(text, ' ')
				}
				space = false
				text = append(text, r)
				if len(text) >= limit {
					return strings.TrimSpace(string(text[:limit]))
				}
			}
		}
	}
}

func (s *CaseService) Create(c *model.Case) (*model.Case, error) {
	if c == nil {
		return nil, errors.New("case is nil")
	}
	if c.Name == "" {
		return nil, errors.New("case name is required")
	}
	if c.Slug == "" {
		c.Slug = uuid.New().String()
	}
	c.Content = SanitizeRichText(c.Content)
	if err := s.repo.Create(c); err != nil {
		return nil, fmt.Errorf("failed to create case: %w", err)
	}
	return c, nil
}

func (s *CaseService) Update(id uint64, req dto.UpdateCaseRequest) (*model.Case, error) {
	if id == 0 {
		return nil, errors.New("case id is required")
	}
	existing, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("case not found: %w", err)
	}
	existing.Name = req.Name
	existing.CountryFrom = req.CountryFrom
	existing.ProjectID = req.ProjectID
	existing.InvestmentAmount = req.InvestmentAmount
	existing.InvestmentValue = req.InvestmentValue
	existing.ProcessingPeriod = req.ProcessingPeriod
	existing.Content = SanitizeRichText(req.Content)
	existing.PhotoURL = req.PhotoURL
	existing.SortOrder = req.SortOrder
	existing.IsPinned = req.IsPinned
	if err := s.repo.Update(existing); err != nil {
		return nil, fmt.Errorf("failed to update case: %w", err)
	}
	return existing, nil
}

func (s *CaseService) Delete(id uint64) error {
	if id == 0 {
		return errors.New("case id is required")
	}
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete case: %w", err)
	}
	if s.homeConfigSvc != nil {
		if err := s.homeConfigSvc.cleanupFeaturedRefs(deletedFeaturedRefs{
			caseIDs: []uint64{id},
		}); err != nil {
			logging.Logger.Warn("home_config: failed to clean up featured case ref after delete",
				"case_id", id, "error", err)
		}
	}
	return nil
}
