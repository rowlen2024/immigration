package dto

import (
	"time"

	"mygo-immigration/backend/internal/model"
)

// ProjectPublicDetail keeps the existing public project fields while limiting
// linked pages to the cards shown on the project detail page.
type ProjectPublicDetail struct {
	ID                 uint64                            `json:"id"`
	Slug               string                            `json:"slug"`
	Name               string                            `json:"name"`
	Country            string                            `json:"country"`
	FlagEmoji          string                            `json:"flag_emoji"`
	Tagline            string                            `json:"tagline"`
	InvestmentAmount   string                            `json:"investment_amount"`
	InvestmentValue    *float64                          `json:"investment_value"`
	InvestmentCurrency string                            `json:"investment_currency"`
	ProcessingPeriod   string                            `json:"processing_period"`
	TargetCrowd        string                            `json:"target_crowd"`
	OverviewTitle      string                            `json:"overview_title"`
	OverviewText       string                            `json:"overview_text"`
	PolicyTitle        string                            `json:"policy_title"`
	PolicyText         string                            `json:"policy_text"`
	CostsTotal         string                            `json:"costs_total"`
	CostsNote          string                            `json:"costs_note"`
	CtaText            string                            `json:"cta_text"`
	HeroTitle          string                            `json:"hero_title"`
	HeroDesc           string                            `json:"hero_desc"`
	HeroGradient       string                            `json:"hero_gradient"`
	CoverImage         string                            `json:"cover_image"`
	SortOrder          int                               `json:"sort_order"`
	IsPinned           bool                              `json:"is_pinned"`
	CoverImageVariants map[string]model.ImageVariantInfo `json:"cover_image_variants,omitempty"`
	Status             int8                              `json:"status"`
	CreatedAt          time.Time                         `json:"created_at"`
	UpdatedAt          time.Time                         `json:"updated_at"`

	Requirements   []model.Requirement      `json:"requirements,omitempty"`
	CostItems      []model.CostItem         `json:"cost_items,omitempty"`
	TimelinePhases []model.TimelinePhase    `json:"timeline_phases,omitempty"`
	Milestones     []model.Milestone        `json:"milestones,omitempty"`
	Advantages     []model.ProjectAdvantage `json:"advantages,omitempty"`
	FAQs           []model.FAQ              `json:"faqs,omitempty"`
	Cases          []model.Case             `json:"cases,omitempty"`
	Testimonials   []model.Testimonial      `json:"testimonials,omitempty"`
	News           []RelatedPage            `json:"news,omitempty"`
	CompareConfig  *model.CompareConfig     `json:"compare_config,omitempty"`
}
