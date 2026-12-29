package dto

import (
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
	"time"
)

// WritingBlock 是空白页创作生成的单个正文块。
type WritingBlock struct {
	// ID 按 B1 起连续编号。
	ID string `json:"id"`
	// Kind 为段落、小标题或列表项。
	Kind string `json:"kind"`
	// Text 是该块的完整纯文本。
	Text string `json:"text"`
}

// WritingSEO 描述当前搜索文案及单独优化 SEO 时使用的正文。
type WritingSEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	// Body 只在单独优化 SEO 时传入完整的可见正文或类目简介。
	Body string `json:"body,omitempty"`
}

type WritingInput struct {
	ClientRequestID string     `json:"client_request_id"`
	Mode            string     `json:"mode"`
	Scene           string     `json:"scene"`
	Subject         string     `json:"subject"`
	Reader          string     `json:"reader"`
	Brief           string     `json:"brief"`
	References      string     `json:"references"`
	ProjectIDs      []uint64   `json:"project_ids"`
	Budget          int        `json:"budget"`
	PageID          uint64     `json:"page_id"`
	BaseRevision    string     `json:"base_revision"`
	SEO             WritingSEO `json:"seo"`
	CategoryID      uint64     `json:"category_id"`
	ContextRevision string     `json:"context_revision"`
}
type WritingCheck struct {
	Ref         string   `json:"ref"`
	Quote       string   `json:"quote,omitempty"`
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
	Calls        int              `json:"calls"`
	Budget       int              `json:"budget"`
	ExpiresAt    time.Time        `json:"expires_at"`
	ResumeAt     *time.Time       `json:"resume_at,omitempty"`
	Reason       string           `json:"reason,omitempty"`
	ArticleTitle string           `json:"article_title,omitempty"`
	Blocks       []WritingBlock   `json:"blocks,omitempty"`
	Changes      []string         `json:"changes,omitempty"`
	Issues       []string         `json:"issues,omitempty"`
	Suggestions  []string         `json:"suggestions,omitempty"`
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
