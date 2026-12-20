package dto

import (
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
	"time"
)

type WritingBlock struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Text        string `json:"text"`
	ReadOnly    bool   `json:"read_only,omitempty"`
	TableHeader string `json:"table_header,omitempty"`
}
type WritingSEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Excerpt     string `json:"excerpt,omitempty"`
	Partial     bool   `json:"partial,omitempty"`
}
type WritingInput struct {
	ClientRequestID string         `json:"client_request_id"`
	Mode            string         `json:"mode"`
	Scene           string         `json:"scene"`
	Subject         string         `json:"subject"`
	Reader          string         `json:"reader"`
	Brief           string         `json:"brief"`
	References      string         `json:"references"`
	ProjectIDs      []uint64       `json:"project_ids"`
	Budget          int            `json:"budget"`
	PageID          uint64         `json:"page_id"`
	BaseRevision    string         `json:"base_revision"`
	SEO             WritingSEO     `json:"seo"`
	CategoryID      uint64         `json:"category_id"`
	ContextRevision string         `json:"context_revision"`
	Blocks          []WritingBlock `json:"blocks"`
	PartCount       int            `json:"part_count"`
}
type WritingCheck struct {
	Ref         string   `json:"ref"`
	Status      string   `json:"status"`
	Reason      string   `json:"reason"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}
type WritingCoverage struct {
	Status   string `json:"status"`
	Total    int    `json:"total"`
	Assessed int    `json:"assessed"`
}
type WritingTask struct {
	TaskID       string           `json:"task_id"`
	Revision     string           `json:"revision"`
	State        string           `json:"state"`
	Stage        string           `json:"stage"`
	Part         int              `json:"part"`
	Calls        int              `json:"calls"`
	Budget       int              `json:"budget"`
	ExpiresAt    time.Time        `json:"expires_at"`
	ResumeAt     *time.Time       `json:"resume_at,omitempty"`
	Reason       string           `json:"reason,omitempty"`
	ArticleTitle string           `json:"article_title,omitempty"`
	Blocks       []WritingBlock   `json:"blocks,omitempty"`
	Changes      []string         `json:"changes,omitempty"`
	Issues       []string         `json:"issues,omitempty"`
	Checks       []WritingCheck   `json:"checks,omitempty"`
	Evidence     []policy.Check   `json:"evidence,omitempty"`
	Coverage     *WritingCoverage `json:"coverage,omitempty"`
	SEO          *seo.Result      `json:"seo,omitempty"`
	BodyApproved bool             `json:"body_approved"`
}
type WritingAdoption struct {
	TaskID           string   `json:"task_id"`
	AdoptionRevision string   `json:"adoption_revision"`
	BaseRevision     string   `json:"base_revision"`
	Fields           []string `json:"fields"`
}
