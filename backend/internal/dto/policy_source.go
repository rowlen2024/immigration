package dto

import (
	"time"

	"mygo-immigration/backend/internal/policy"
)

type PolicySourceEdit struct {
	Title         string `json:"title"`
	URL           string `json:"url"`
	IntervalHours int    `json:"interval_hours"`
	Enabled       bool   `json:"enabled"`
	Directory     bool   `json:"directory"`
	Intake        bool   `json:"intake"`
	Revision      uint64 `json:"revision"`
}

type PolicySourceItem struct {
	LinkedCount   int64      `json:"linked_count"`
	CanReanalyze  bool       `json:"can_reanalyze"`
	ReanalyzeHint string     `json:"reanalyze_hint"`
	IntakeState   string     `json:"intake_state,omitempty"`
	IntakeReason  string     `json:"intake_reason,omitempty"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	PolicySourceEdit
	ID           uint64     `json:"id"`
	Status       string     `json:"status"`
	Trusted      bool       `json:"trusted"`
	Monitoring   bool       `json:"monitoring"`
	Confirmed    bool       `json:"confirmed"`
	Pending      bool       `json:"pending"`
	FailureCount int        `json:"failure_count"`
	SuccessCount int        `json:"success_count"`
	LastError    string     `json:"last_error"`
	ConfirmedAt  *time.Time `json:"confirmed_at,omitempty"`
	ParentID     uint64     `json:"parent_id,omitempty"`
	Difference   string     `json:"difference"`
	AttemptedAt  *time.Time `json:"attempted_at,omitempty"`
	CheckedAt    *time.Time `json:"checked_at,omitempty"`
	ChangedAt    *time.Time `json:"changed_at,omitempty"`
	NextCheckAt  time.Time  `json:"next_check_at"`
}

type PolicyExtract struct {
	Scope          policy.Scope `json:"scope"`
	Material       string       `json:"material,omitempty"`
	SourceID       uint64       `json:"source_id,omitempty"`
	SourceRevision uint64       `json:"source_revision,omitempty"`
	Anchor         string       `json:"anchor,omitempty"`
	Budget         int          `json:"budget"`
}

type PolicyProposal struct {
	Draft policy.Rule `json:"draft"`
	Gaps  []string    `json:"gaps"`
	Calls int         `json:"calls"`
}

// PolicyReviewFilter 限定待复查清单，省略所有条件时保留原有查询范围。
type PolicyReviewFilter struct {
	// Status 指定待核、待修订或未建记录中的一种。
	Status string `form:"status"`
	// IDs 用当前检查页的文章编号限定复查范围，批次大小与底稿定位接口一致。
	IDs []uint64 `form:"ids" collection_format:"csv" binding:"omitempty,max=20,dive,gt=0"`
	// Published 仅在站内检查限定已发布文章，原清单仍可查看草稿。
	Published bool `form:"published"`
}

type PolicyPageReview struct {
	PageID     uint64    `json:"page_id"`
	Title      string    `json:"title"`
	PageType   string    `json:"page_type"`
	Status     string    `json:"status"`
	Reason     string    `json:"reason"`
	Suggestion string    `json:"suggestion,omitempty"`
	EventDate  string    `json:"event_date,omitempty"`
	Version    uint64    `json:"version,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
	// SEOReview 仅在整页所有引用均可沿用、唯一待核项为 SEO 时提供。
	SEOReview *PolicySEOReview `json:"seo_review,omitempty"`
}

// PolicySEOReview 记录人工核对时看到的原始 SEO 字段和页面版本。
type PolicySEOReview struct {
	// BaseRevision 绑定整份编辑底稿，确认时拒绝过期版本。
	BaseRevision string `json:"base_revision"`
	// Title 是已保存的 SEO 标题，未填写时为空。
	Title string `json:"title"`
	// Description 是已保存的 SEO 描述，未填写时为空。
	Description string `json:"description"`
}
