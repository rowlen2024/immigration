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
	Revision      uint64 `json:"revision"`
}

type PolicySourceItem struct {
	PolicySourceEdit
	ID          uint64     `json:"id"`
	Status      string     `json:"status"`
	Trusted     bool       `json:"trusted"`
	Monitoring  bool       `json:"monitoring"`
	Difference  string     `json:"difference"`
	AttemptedAt *time.Time `json:"attempted_at,omitempty"`
	CheckedAt   *time.Time `json:"checked_at,omitempty"`
	ChangedAt   *time.Time `json:"changed_at,omitempty"`
	NextCheckAt time.Time  `json:"next_check_at"`
}

type PolicyExtract struct {
	Scope          policy.Scope `json:"scope"`
	Material       string       `json:"material,omitempty"`
	SourceID       uint64       `json:"source_id,omitempty"`
	SourceRevision uint64       `json:"source_revision,omitempty"`
	Budget         int          `json:"budget"`
}

type PolicyProposal struct {
	Draft policy.Rule `json:"draft"`
	Gaps  []string    `json:"gaps"`
	Calls int         `json:"calls"`
}

type PolicyPageReview struct {
	PageID    uint64    `json:"page_id"`
	Title     string    `json:"title"`
	PageType  string    `json:"page_type"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason"`
	EventDate string    `json:"event_date,omitempty"`
	Version   uint64    `json:"version,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}
