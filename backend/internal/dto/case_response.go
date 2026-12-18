package dto

import (
	"time"

	"mygo-immigration/backend/internal/model"
)

// CasePreview is shared by case links, homepage highlights and project details.
type CasePreview struct {
	ID            uint64                            `json:"id"`
	Slug          string                            `json:"slug"`
	Name          string                            `json:"name"`
	CountryFrom   string                            `json:"country_from"`
	PhotoURL      string                            `json:"photo_url"`
	PhotoVariants map[string]model.ImageVariantInfo `json:"photo_variants,omitempty"`
}

type PublicCase struct {
	CasePreview
	Project   *ProjectOption `json:"project,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type CaseListItem struct {
	PublicCase
	Summary string `json:"summary"`
}

type CaseDetail struct {
	PublicCase
	InvestmentAmount string `json:"investment_amount"`
	ProcessingPeriod string `json:"processing_period"`
	Content          string `json:"content"`
}

type ProjectCaseCard struct {
	CasePreview
	InvestmentAmount string `json:"investment_amount"`
	ProcessingPeriod string `json:"processing_period"`
	Summary          string `json:"summary"`
}
