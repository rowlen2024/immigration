package dto

import (
	"time"

	"mygo-immigration/backend/internal/seo"
)

type AIConnection struct {
	Version        *uint64 `json:"version"`
	Provider       string  `json:"provider"`
	Protocol       string  `json:"protocol"`
	BaseURL        string  `json:"base_url"`
	UseProxy       *bool   `json:"use_proxy,omitempty"`
	Model          string  `json:"model"`
	TimeoutSeconds int     `json:"timeout_seconds"`
	TokenAction    string  `json:"token_action"`
	Token          string  `json:"token,omitempty"`
}

type AISettingsChange struct {
	AIConnection
	Action        string `json:"action"`
	Enabled       *bool  `json:"enabled"`
	MaxConcurrent int    `json:"max_concurrent"`
	PerMinute     int    `json:"per_minute"`
	PerDay        int    `json:"per_day"`
	TestTicket    string `json:"test_ticket,omitempty"`
}

type AISettings struct {
	Version        uint64     `json:"version"`
	Enabled        bool       `json:"enabled"`
	Provider       string     `json:"provider"`
	Protocol       string     `json:"protocol"`
	BaseURL        string     `json:"base_url"`
	UseProxy       bool       `json:"use_proxy"`
	Model          string     `json:"model"`
	HasToken       bool       `json:"has_token"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	MaxConcurrent  int        `json:"max_concurrent"`
	PerMinute      int        `json:"per_minute"`
	PerDay         int        `json:"per_day"`
	UpdatedBy      uint64     `json:"updated_by"`
	UpdatedAt      *time.Time `json:"updated_at"`

	ProxyAvailable         bool   `json:"proxy_available"`
	Sub2APIInternalBaseURL string `json:"sub2api_internal_base_url"`
}

type AIConnectionTest struct {
	TestTicket string    `json:"test_ticket"`
	ExpiresAt  time.Time `json:"expires_at"`
	LatencyMS  int64     `json:"latency_ms"`
	Message    string    `json:"message"`
}

type AIDraftRequest struct {
	ActiveVersion uint64     `json:"active_version"`
	DraftRevision *uint64    `json:"draft_revision"`
	Action        string     `json:"action"`
	Rules         *seo.Rules `json:"rules"`
}
type AIVersions struct {
	ActiveVersion        uint64            `json:"active_version"`
	DraftRevision        uint64            `json:"draft_revision"`
	Dependencies         map[string]uint64 `json:"dependencies"`
	ModelSettingsVersion uint64            `json:"model_settings_version"`
	SuiteVersion         int               `json:"suite_version"`
}
type AIWritingTrial struct {
	AIVersions
	// Stage 固定为 seo，须与所选样例一致。
	Stage    string     `json:"stage"`
	Target   string     `json:"target"`
	Scene    string     `json:"scene"`
	SampleID string     `json:"sample_id"`
	Sample   *seo.Input `json:"sample"`
}
type AISkillPublish struct {
	AIVersions
	Note     string   `json:"note"`
	Reviewed bool     `json:"reviewed"`
	TestIDs  []string `json:"test_ids"`
}
type AISkillRollback struct {
	AIVersions
	Note          string `json:"note"`
	Reviewed      bool   `json:"reviewed"`
	TargetVersion uint64 `json:"target_version"`
}
type AISkillInfo struct {
	Key           string    `json:"key"`
	Name          string    `json:"name"`
	Scope         string    `json:"scope"`
	ActiveVersion uint64    `json:"active_version"`
	DraftRevision uint64    `json:"draft_revision"`
	HasDraft      bool      `json:"has_draft"`
	UpdatedBy     uint64    `json:"updated_by"`
	UpdatedAt     time.Time `json:"updated_at"`
}
type AISample struct {
	// Stage 是样例对应的试跑阶段，固定为 seo。
	Stage string    `json:"stage"`
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Scene string    `json:"scene"`
	Input seo.Input `json:"input"`
}
type AITestSummary struct {
	TestID    string    `json:"test_id"`
	Passed    bool      `json:"passed"`
	Message   string    `json:"message"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy uint64    `json:"updated_by"`
}
type AISkillDetail struct {
	AISkillInfo
	// Initial 提供当前技能的内置规则副本，供恢复初始设置使用。
	Initial              seo.Rules                `json:"initial"`
	BaseVersion          uint64                   `json:"base_version"`
	Dependencies         map[string]uint64        `json:"dependencies"`
	ModelSettingsVersion uint64                   `json:"model_settings_version"`
	SuiteVersion         int                      `json:"suite_version"`
	CanTest              bool                     `json:"can_test"`
	Active               seo.Rules                `json:"active"`
	Draft                *seo.Rules               `json:"draft"`
	Samples              []AISample               `json:"samples"`
	Tests                map[string]AITestSummary `json:"tests"`
}
type AITrialResult struct {
	AIVersions
	// Stage 回传本次试跑的 SEO 阶段。
	Stage      string                   `json:"stage"`
	SampleKind string                   `json:"sample_kind"`
	Target     string                   `json:"target"`
	Scene      string                   `json:"scene"`
	TestID     string                   `json:"test_id"`
	Passed     bool                     `json:"passed"`
	Message    string                   `json:"message"`
	Result     seo.Result               `json:"result"`
	LatencyMS  int64                    `json:"latency_ms"`
	Tests      map[string]AITestSummary `json:"tests"`
}
type AIHistory struct {
	Key                  string                   `json:"key"`
	Version              uint64                   `json:"version"`
	Rules                *seo.Rules               `json:"rules,omitempty"`
	Note                 string                   `json:"note"`
	EditedBy             uint64                   `json:"edited_by"`
	PublishedBy          uint64                   `json:"published_by"`
	PublishedAt          time.Time                `json:"published_at"`
	RollbackFrom         uint64                   `json:"rollback_from"`
	Dependencies         map[string]uint64        `json:"dependencies"`
	ModelSettingsVersion uint64                   `json:"model_settings_version"`
	SuiteVersion         int                      `json:"suite_version"`
	Tests                map[string]AITestSummary `json:"tests"`
}
