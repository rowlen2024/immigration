package dto

import (
	"time"

	"mygo-immigration/backend/internal/model"
)

type ProjectCategoryListRequest struct {
	PaginationRequest
	Name   string `form:"name"`
	Status string `form:"status" binding:"omitempty,oneof=draft published"`
}

type SaveProjectCategoryRequest struct {
	Name           string `json:"name" binding:"required,max=128"`
	Slug           string `json:"slug" binding:"required,max=128"`
	Intro          string `json:"intro"`
	SEOTitle       string `json:"seo_title" binding:"max=128"`
	SEODescription string `json:"seo_description" binding:"max=512"`
	// GuideQuestions 是类目页的 FAQ 问答，由运营在后台维护。
	// ⚠️ 必须带 dive：gin 的 binding 校验默认只对切片本身生效，
	//    不会逐项校验元素。缺 dive 时下面 max=200 / max=2000 形同虚设，
	//    超长内容会一路入库。
	GuideQuestions []CategoryGuideQuestion `json:"guide_questions" binding:"omitempty,dive"`
	Status         string                  `json:"status" binding:"omitempty,oneof=draft published"`
}

// CategoryGuideQuestion 是类目页 FAQ 问答的一条。
type CategoryGuideQuestion struct {
	Title  string `json:"title" binding:"required,max=200"`
	Answer string `json:"answer" binding:"required,max=2000"`
}

type ProjectCategoryOption struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status string `json:"status"`
}

type ProjectCategoryPublicSummary struct {
	ID           uint64    `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	ProjectCount int64     `json:"project_count"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ProjectCategoryPublicDetail struct {
	ProjectCategoryPublicSummary
	Intro          string                  `json:"intro"`
	SEOTitle       string                  `json:"seo_title"`
	SEODescription string                  `json:"seo_description"`
	GuideQuestions []CategoryGuideQuestion `json:"guide_questions"`
	Projects       []ProjectCategoryCard   `json:"projects"`
}

type ProjectCategoryCard struct {
	ID                 uint64                            `json:"id"`
	Name               string                            `json:"name"`
	Slug               string                            `json:"slug"`
	Country            string                            `json:"country"`
	FlagEmoji          string                            `json:"flag_emoji"`
	Tagline            string                            `json:"tagline"`
	OverviewText       string                            `json:"overview_text"`
	InvestmentAmount   string                            `json:"investment_amount"`
	ProcessingPeriod   string                            `json:"processing_period"`
	TargetCrowd        string                            `json:"target_crowd"`
	CoverImage         string                            `json:"cover_image"`
	CoverImageVariants map[string]model.ImageVariantInfo `json:"cover_image_variants,omitempty"`
}

type UpdateProjectCategoryProjectRequest struct {
	SortOrder *int32 `json:"sort_order" binding:"required"`
}
