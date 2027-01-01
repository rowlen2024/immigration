package correction

import (
	"time"

	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/snapshot"
)

var zone = time.FixedZone("UTC+8", 8*3600)

type Task struct {
	dto.CorrectionDecisions
	HandlingState string `json:"handling,omitempty"`
	// CorrectionSkillVersion 标明入队时绑定的版本，旧任务不返回该字段。
	CorrectionSkillVersion *uint64   `json:"correction_skill_version,omitempty"`
	ID                     uint64    `json:"id"`
	PageID                 uint64    `json:"page_id"`
	Title                  string    `json:"title"`
	BaseRevision           string    `json:"base_revision"`
	Status                 string    `json:"status"`
	Stage                  string    `json:"stage"`
	Error                  string    `json:"error"`
	Attempts               int       `json:"attempts"`
	Calls                  int       `json:"calls"`
	Tokens                 int       `json:"tokens"`
	Count                  int       `json:"count"`
	Stale                  bool      `json:"stale"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

func summary(t model.CorrectionTask, p model.Page) Task {
	return taskSummary(t, p, dto.CorrectionDecisions{})
}

func taskSummary(t model.CorrectionTask, p model.Page, decisions dto.CorrectionDecisions) Task {
	return Task{
		CorrectionDecisions:    decisions,
		HandlingState:          decisions.Handling(t.Status, t.FindingCount),
		CorrectionSkillVersion: t.CorrectionSkillVersion,
		ID:                     t.ID,
		PageID:                 t.PageID,
		Title:                  t.Title,
		BaseRevision:           t.BaseRevision,
		Status:                 t.Status,
		Stage:                  t.Stage,
		Error:                  t.Error,
		Attempts:               t.Attempts,
		Calls:                  t.Calls,
		Tokens:                 t.Tokens,
		Count:                  t.FindingCount,
		Stale:                  t.BaseRevision != snapshot.Page(p),
		CreatedAt:              t.CreatedAt,
		UpdatedAt:              t.UpdatedAt,
	}
}

type Finding struct {
	ID uint64 `json:"id"`
	ce.Finding
	Decision string `json:"decision"`
}
type Body struct {
	Lines  []string `json:"lines"`
	After  []string `json:"after"`
	Limits []string `json:"limits"`
}
type Detail struct {
	Task
	Body
	LatestID   uint64    `json:"latest_id"`
	PageStatus string    `json:"page_status"`
	Findings   []Finding `json:"findings"`
}
type List struct {
	LatestID uint64 `json:"latest_id,omitempty"`
	Items    []Task `json:"items"`
	Total    int64  `json:"total"`
	Today    int64  `json:"today"`
	Active   int64  `json:"active"`
}
type Draft struct {
	PageID       uint64 `json:"page_id"`
	BaseRevision string `json:"base_revision"`
	Title        string `json:"title"`
	Content      string `json:"content"`
}

type SavedArticle struct {
	Draft
	UpdatedAt time.Time `json:"updated_at"`
}
