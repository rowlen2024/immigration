package dto

import "mygo-immigration/backend/internal/model"

// 详情复用列表的展示字段，正文和关联数据仅在详情返回。
type ProjectPublicDetail struct {
	ProjectListItem
	InvestmentValue    *float64 `json:"investment_value"`
	InvestmentCurrency string   `json:"investment_currency"`
	OverviewTitle      string   `json:"overview_title"`
	PolicyTitle        string   `json:"policy_title"`
	PolicyText         string   `json:"policy_text"`
	CostsTotal         string   `json:"costs_total"`
	CostsNote          string   `json:"costs_note"`
	CtaText            string   `json:"cta_text"`
	HeroTitle          string   `json:"hero_title"`
	HeroDesc           string   `json:"hero_desc"`
	HeroGradient       string   `json:"hero_gradient"`
	SortOrder          int      `json:"sort_order"`
	IsPinned           bool     `json:"is_pinned"`
	Status             int8     `json:"status"`

	Requirements   []model.Requirement      `json:"requirements,omitempty"`
	CostItems      []model.CostItem         `json:"cost_items,omitempty"`
	TimelinePhases []model.TimelinePhase    `json:"timeline_phases,omitempty"`
	Milestones     []model.Milestone        `json:"milestones,omitempty"`
	Advantages     []model.ProjectAdvantage `json:"advantages,omitempty"`
	FAQs           []model.FAQ              `json:"faqs,omitempty"`
	Cases          []ProjectCaseCard        `json:"cases,omitempty"`
	Testimonials   []model.Testimonial      `json:"testimonials,omitempty"`
	News           []RelatedPage            `json:"news,omitempty"`
	CompareConfig  *model.CompareConfig     `json:"compare_config,omitempty"`
}
