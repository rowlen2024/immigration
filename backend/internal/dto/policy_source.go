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
}
