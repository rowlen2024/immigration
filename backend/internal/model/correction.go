package model

import "time"

// CorrectionTask 绑定发起人和文章底稿。Checkpoint 只在运行中保存加密的响应。
type CorrectionTask struct {
	// CorrectionSkillVersion 为空表示接入技能前产生的历史任务。
	CorrectionSkillVersion                *uint64
	ID, UserID, PageID                    uint64
	RequiresProjects                      bool
	RequestID, RequestHash, BaseRevision  string
	Title, Status, Stage, Error           string
	Attempts, Calls, Tokens, FindingCount int
	Owner                                 string
	LeaseUntil                            int64
	Checkpoint                            []byte
	CreatedAt, UpdatedAt                  time.Time
}

func (CorrectionTask) TableName() string { return "ai_correction_tasks" }

type CorrectionReport struct {
	TaskID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Body   []byte
}

func (CorrectionReport) TableName() string { return "ai_correction_reports" }

type CorrectionFinding struct {
	ID, TaskID                                     uint64
	Line                                           int
	Quote, Fix, Problem, Basis, Priority, Decision string
	DecidedAt                                      *time.Time
	Evidence                                       []CorrectionEvidence `gorm:"foreignKey:FindingID"`
}

func (CorrectionFinding) TableName() string { return "ai_correction_findings" }

type CorrectionEvidence struct {
	ID, FindingID       uint64
	Title, URL, Excerpt string
	Page                int
	RetrievedAt         time.Time
}

func (CorrectionEvidence) TableName() string { return "ai_correction_evidence" }
