package model

import (
	"time"

	"mygo-immigration/backend/internal/seo"
)

// AISettings and the skill rows are migration-owned. Never use them as HTTP responses.
type AISettings struct {
	ID             uint8 `gorm:"primaryKey;autoIncrement:false"`
	Version        uint64
	Enabled        bool
	Provider       string
	Protocol       string
	BaseURL        string
	UseProxy       bool
	Model          string
	TokenCipher    []byte `json:"-"`
	TimeoutSeconds int
	MaxConcurrent  int
	PerMinute      int
	PerDay         int
	UpdatedBy      uint64
	UpdatedAt      *time.Time `gorm:"autoUpdateTime:false"`
}

func (AISettings) TableName() string { return "ai_model_settings" }

type AISkill struct {
	SkillKey      string `gorm:"primaryKey"`
	ActiveVersion uint64
	DraftRevision uint64
	BaseVersion   uint64
	Draft         *seo.Rules `gorm:"serializer:json"`
	DraftBy       uint64
	Tests         map[string]AITest `gorm:"serializer:json"`
	UpdatedBy     uint64
	UpdatedAt     time.Time `gorm:"autoUpdateTime:false"`
}

func (AISkill) TableName() string { return "ai_skills" }

// AITest stores a receipt, never model output or submitted material.
type AITest struct {
	TestID               string            `json:"test_id"`
	Passed               bool              `json:"passed"`
	Message              string            `json:"message"`
	UpdatedAt            time.Time         `json:"updated_at"`
	UpdatedBy            uint64            `json:"updated_by"`
	ActiveVersion        uint64            `json:"active_version"`
	DraftRevision        uint64            `json:"draft_revision"`
	Dependencies         map[string]uint64 `json:"dependencies"`
	ModelSettingsVersion uint64            `json:"model_settings_version"`
	SuiteVersion         int               `json:"suite_version"`
}

type AISkillVersion struct {
	SkillKey             string    `gorm:"primaryKey"`
	Version              uint64    `gorm:"primaryKey;autoIncrement:false"`
	Rules                seo.Rules `gorm:"serializer:json"`
	Note                 string
	EditedBy             uint64
	PublishedBy          uint64
	PublishedAt          time.Time
	RollbackFrom         uint64
	Dependencies         map[string]uint64 `gorm:"serializer:json"`
	ModelSettingsVersion uint64
	SuiteVersion         int
	Tests                map[string]AITest `gorm:"serializer:json"`
}

func (AISkillVersion) TableName() string { return "ai_skill_versions" }
