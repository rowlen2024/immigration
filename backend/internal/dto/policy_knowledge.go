package dto

import (
	"time"

	"mygo-immigration/backend/internal/policy"
)

// PolicyDiagnosis 将本次暂停引用的起点和最新维护进度分开。凭证仅用于单条人工核对。
type PolicyDiagnosis struct {
	PolicyKnowledgeItem
	Snapshot    policy.Rule `json:"snapshot"`
	Blocked     bool        `json:"blocked"`
	BlockReason string      `json:"block_reason"`
	BlockedAt   *time.Time  `json:"blocked_at,omitempty"`
	CanRetry    bool        `json:"can_retry"`
	RetryHint   string      `json:"retry_hint"`
	CanConfirm  bool        `json:"can_confirm"`
	ConfirmHint string      `json:"confirm_hint"`
}

type PolicyRetry struct {
	Version  uint64 `json:"version"`
	Revision uint64 `json:"revision"`
}

type PolicyConfirmation struct {
	PolicyRetry
	Token    string `json:"token"`
	Reviewed bool   `json:"reviewed"`
	Reason   string `json:"reason"`
}

type PolicyLink struct {
	State          string     `json:"state"`
	Reason         string     `json:"reason"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  *time.Time `json:"next_attempt_at"`
	TargetID       uint64     `json:"target_id,omitempty"`
	TargetRevision uint64     `json:"target_revision,omitempty"`
	TargetStatus   string     `json:"target_status,omitempty"`
	ID             uint64     `json:"id"`
	SourceID       uint64     `json:"source_id"`
	Title          string     `json:"title"`
	URL            string     `json:"url"`
	Trusted        bool       `json:"trusted"`
	FoundAt        time.Time  `json:"found_at"`
}

type PolicyResearchItem struct {
	ID             uint64    `json:"id"`
	Question       string    `json:"question"`
	SourceID       uint64    `json:"source_id"`
	SourceRevision uint64    `json:"source_revision"`
	SourceTitle    string    `json:"source_title"`
	URL            string    `json:"url"`
	Excerpt        string    `json:"excerpt"`
	Occurrences    int       `json:"occurrences"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type PolicyVerifyKey struct {
	PolicyID uint64 `json:"policy_id"`
	Version  uint64 `json:"version"`
	Revision uint64 `json:"revision"`
	Token    string `json:"token"`
}

type PolicyVerifyInput struct {
	Items    []PolicyVerifyKey `json:"items"`
	Reviewed bool              `json:"reviewed"`
}

type PolicyEvidenceStatus struct {
	SourceRevision uint64 `json:"source_revision,omitempty"`
	SourceTitle    string `json:"source_title,omitempty"`
	Difference     string `json:"difference,omitempty"`
	SourceID       uint64 `json:"source_id"`
	URL            string `json:"url"`
	Section        string `json:"section"`
	Status         string `json:"status"`
	Detail         string `json:"detail"`
	Excerpt        string `json:"excerpt"`
}
type PolicyMaintenanceInput struct {
	Version  uint64 `json:"version"`
	Revision uint64 `json:"revision"`
	Paused   bool   `json:"paused"`
}

type PolicyKnowledgeItem struct {
	Paused        bool       `json:"paused"`
	CheckedOn     string     `json:"checked_on"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	LastUpdateAt  *time.Time `json:"last_update_at"`
	PolicyVerifyKey
	Title       string                 `json:"title"`
	Conclusion  string                 `json:"conclusion"`
	ReviewDueAt string                 `json:"review_due_at"`
	Automatic   bool                   `json:"automatic"`
	Eligible    bool                   `json:"eligible"`
	CanAutomate bool                   `json:"can_automate"`
	Status      string                 `json:"status"`
	Reason      string                 `json:"reason"`
	Evidence    []PolicyEvidenceStatus `json:"evidence"`
}
type PolicyKnowledge struct {
	Normal          int `json:"normal"`
	Updated         int `json:"updated"`
	Attention       int `json:"attention"`
	Retrying        int `json:"retrying"`
	Future          int `json:"future"`
	Historical      int `json:"historical"`
	Paused          int `json:"paused"`
	ModelDailyLimit int `json:"model_daily_limit"`

	PolicyList[PolicyKnowledgeItem]
	Published   int  `json:"published"`
	Covered     int  `json:"covered"`
	Ready       int  `json:"ready"`
	Due         int  `json:"due"`
	Sources     int  `json:"sources"`
	Healthy     int  `json:"healthy"`
	Failed      int  `json:"failed"`
	Changed     int  `json:"changed"`
	Discovered  int  `json:"discovered"`
	Missing     int  `json:"missing"`
	AutoEnabled bool `json:"auto_enabled"`
}
