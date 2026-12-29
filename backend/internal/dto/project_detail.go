package dto

import (
	"encoding/json"
	"time"

	"mygo-immigration/backend/internal/model"
)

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

	// Requirements 为公开申请条件。
	Requirements []PublicRequirement `json:"requirements,omitempty"`
	// CostItems 为公开费用明细。
	CostItems []PublicCostItem `json:"cost_items,omitempty"`
	// TimelinePhases 为公开办理流程。
	TimelinePhases []PublicTimelinePhase `json:"timeline_phases,omitempty"`
	// Milestones 为公开历史里程碑。
	Milestones []PublicMilestone `json:"milestones,omitempty"`
	// Advantages 为公开项目优势。
	Advantages []PublicProjectAdvantage `json:"advantages,omitempty"`
	// FAQs 为公开关联问答。
	FAQs  []PublicFAQ       `json:"faqs,omitempty"`
	Cases []ProjectCaseCard `json:"cases,omitempty"`
	// Testimonials 为公开客户评价。
	Testimonials []PublicTestimonial `json:"testimonials,omitempty"`
	News         []RelatedPage       `json:"news,omitempty"`
	// CompareConfig 为公开对比配置。
	CompareConfig *PublicCompareConfig `json:"compare_config,omitempty"`
}

// PublicRequirement 保留申请条件的公开响应字段。
type PublicRequirement struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示所属项目编号。
	ProjectID uint64 `json:"project_id"`
	// Label 表示条件说明。
	Label string `json:"label"`
	// IsRequired 表示是否必需。
	IsRequired bool `json:"is_required"`
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicCostItem 保留费用明细的公开响应字段。
type PublicCostItem struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示所属项目编号。
	ProjectID uint64 `json:"project_id"`
	// Name 表示费用名称。
	Name string `json:"name"`
	// Amount 表示金额展示文本。
	Amount string `json:"amount"`
	// AmountValue 表示可选金额数值。
	AmountValue *float64 `json:"amount_value"`
	// AmountCurrency 表示计价币种。
	AmountCurrency string `json:"amount_currency"`
	// Note 表示费用备注。
	Note string `json:"note"`
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicTimelinePhase 保留办理流程的公开响应字段。
type PublicTimelinePhase struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示所属项目编号。
	ProjectID uint64 `json:"project_id"`
	// PhaseNumber 表示步骤序号。
	PhaseNumber int `json:"phase_number"`
	// PhaseName 表示阶段名称。
	PhaseName string `json:"phase_name"`
	// Duration 表示办理时长。
	Duration string `json:"duration"`
	// Title 表示步骤标题。
	Title string `json:"title"`
	// Description 表示步骤说明。
	Description string `json:"description"`
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicMilestone 保留历史里程碑的公开响应字段。
type PublicMilestone struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示所属项目编号。
	ProjectID uint64 `json:"project_id"`
	// Title 表示里程碑标题。
	Title string `json:"title"`
	// Description 表示里程碑说明。
	Description string `json:"description"`
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicProjectAdvantage 保留项目优势的公开响应字段。
type PublicProjectAdvantage struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示所属项目编号。
	ProjectID uint64 `json:"project_id"`
	// Icon 表示图标标识。
	Icon string `json:"icon"`
	// IconType 表示图标类型。
	IconType string `json:"icon_type"`
	// Title 表示优势标题。
	Title string `json:"title"`
	// Description 表示优势说明。
	Description string `json:"description"`
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicFAQ 保留关联问答的公开响应字段。
type PublicFAQ struct {
	// FAQItem 表示问答内容和所属项目。
	FAQItem
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicTestimonial 保留客户评价的公开响应字段。
type PublicTestimonial struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示可选的关联项目编号。
	ProjectID *uint64 `json:"project_id"`
	// AvatarURL 表示头像地址。
	AvatarURL string `json:"avatar_url"`
	// Nickname 表示客户昵称。
	Nickname string `json:"nickname"`
	// Rating 表示客户评分。
	Rating uint8 `json:"rating"`
	// Content 表示评价正文。
	Content string `json:"content"`
	// SortOrder 表示展示顺序。
	SortOrder int `json:"sort_order"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
	// AvatarVariants 表示可用的头像尺寸和地址。
	AvatarVariants map[string]model.ImageVariantInfo `json:"avatar_variants,omitempty"`
}

// PublicCompareConfig 保留对比配置的公开响应字段。
type PublicCompareConfig struct {
	// ID 表示记录编号。
	ID uint64 `json:"id"`
	// ProjectID 表示所属项目编号。
	ProjectID uint64 `json:"project_id"`
	// CompareWith 表示按配置顺序保留的可见项目路径。
	CompareWith []string `json:"compare_with"`
	// CompareFields 表示配置的对比维度。
	CompareFields json.RawMessage `json:"compare_fields"`
	// CreatedAt 表示创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 表示更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}
