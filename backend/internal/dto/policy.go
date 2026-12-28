package dto

import (
	"time"

	"mygo-immigration/backend/internal/policy"
)

type PolicyCreate struct {
	Key   string       `json:"policy_key"`
	Draft *policy.Rule `json:"draft"`
}

type PolicyEdit struct {
	BaseVersion   uint64       `json:"base_version"`
	DraftRevision uint64       `json:"draft_revision"`
	Action        string       `json:"action,omitempty"`
	Draft         *policy.Rule `json:"draft,omitempty"`
	TargetVersion uint64       `json:"target_version,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Reviewed      bool         `json:"reviewed,omitempty"`
}

type PolicyItem struct {
	ID             uint64    `json:"id"`
	Key            string    `json:"policy_key"`
	Title          string    `json:"title"`
	Jurisdiction   string    `json:"jurisdiction"`
	Program        string    `json:"program"`
	Topic          string    `json:"topic"`
	SubjectType    string    `json:"subject_type"`
	State          string    `json:"state"`
	CurrentVersion uint64    `json:"current_version"`
	BaseVersion    uint64    `json:"base_version"`
	DraftRevision  uint64    `json:"draft_revision"`
	OwnerID        uint64    `json:"owner_id"`
	ReviewDueAt    string    `json:"review_due_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type PolicyDetail struct {
	PolicyItem
	Blocked   bool           `json:"blocked"`
	Draft     *policy.Rule   `json:"draft,omitempty"`
	Current   *PolicyHistory `json:"current,omitempty"`
	Conflicts []string       `json:"conflicts"`
	Events    []PolicyEvent  `json:"events"`
}
type PolicySummary struct {
	PolicyItem
	Blocked     bool   `json:"blocked,omitempty"`
	BlockReason string `json:"block_reason,omitempty"`
	Authority   string `json:"authority"`
	ValidFrom   string `json:"valid_from"`
	ValidUntil  string `json:"valid_until"`
	CheckedAt   string `json:"checked_at"`
}
type PolicyHistory struct {
	Version     uint64        `json:"version"`
	Title       string        `json:"title"`
	State       string        `json:"state"`
	Snapshot    *policy.Rule  `json:"snapshot,omitempty"`
	EditorID    uint64        `json:"editor_id"`
	ReviewerID  uint64        `json:"reviewer_id"`
	PublishedAt time.Time     `json:"published_at"`
	Supersedes  uint64        `json:"supersedes"`
	Events      []PolicyEvent `json:"events,omitempty"`
}
type PolicyEvent struct {
	Action        string    `json:"action"`
	ActorID       uint64    `json:"actor_id"`
	Version       uint64    `json:"version"`
	DraftRevision uint64    `json:"draft_revision"`
	Reason        string    `json:"reason"`
	EventAt       time.Time `json:"event_at"`
}
type PolicyQuery struct {
	SourceID                                               uint64
	Page, PerPage                                          int
	Jurisdiction, Program, Topic, State, Keyword, ReviewBy string
}
type PolicyList[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}
