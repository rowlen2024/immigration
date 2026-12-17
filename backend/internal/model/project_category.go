package model

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

const (
	ProjectCategoryDraft     = "draft"
	ProjectCategoryPublished = "published"
)

// CategoryGuideQuestion 是类目页的 FAQ 问答一条。
type CategoryGuideQuestion struct {
	Title  string `json:"title"`
	Answer string `json:"answer"`
}

// CategoryGuideQuestions 是存储在 project_categories.guide_questions 里的 JSON 数组。
type CategoryGuideQuestions []CategoryGuideQuestion

// Scan 实现 sql.Scanner，把 JSON 列读成结构化数据。
func (q *CategoryGuideQuestions) Scan(value any) error {
	if value == nil {
		*q = nil
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return nil
	}
	if len(raw) == 0 {
		*q = nil
		return nil
	}
	return json.Unmarshal(raw, q)
}

// Value 实现 driver.Valuer，把结构化数据写回 JSON 列。
func (q CategoryGuideQuestions) Value() (driver.Value, error) {
	if len(q) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	return string(raw), nil
}

// GormDataType 告诉 GORM 该字段存的是 json 列。
// 不实现这个方法时，GORM 会把 []CategoryGuideQuestion 当成「一对多关联」去猜关系，
// 从而在解析模型时报 "invalid field found for struct ... GuideQuestions"。
func (CategoryGuideQuestions) GormDataType() string {
	return "json"
}

type ProjectCategory struct {
	ID             uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Intro          string `json:"intro"`
	SEOTitle       string `gorm:"column:seo_title" json:"seo_title"`
	SEODescription string `gorm:"column:seo_description" json:"seo_description"`
	// GuideQuestions 是类目页的 FAQ 问答，由运营在后台维护。
	GuideQuestions CategoryGuideQuestions `gorm:"column:guide_questions;type:json" json:"guide_questions"`
	Status         string                 `json:"status"`
	PublishedAt    *time.Time             `json:"published_at"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

type ProjectCategoryMembership struct {
	ProjectID  uint64 `gorm:"primaryKey;autoIncrement:false"`
	CategoryID uint64 `gorm:"primaryKey;autoIncrement:false"`
	SortOrder  int32
}
