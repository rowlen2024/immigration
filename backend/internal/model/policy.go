package model

import (
	"time"

	"mygo-immigration/backend/internal/policy"
)

type Policy struct {
	ID             uint64
	PolicyKey      string
	Title          string
	Jurisdiction   string
	Program        string
	Topic          string
	SubjectType    string
	CurrentVersion uint64
	DraftRevision  uint64
	BaseVersion    uint64
	Draft          *policy.Rule `gorm:"column:draft_json;serializer:json"`
	State          string
	OwnerID        uint64
	ReviewDueAt    string
	UpdatedAt      time.Time
}

func (Policy) TableName() string { return "ai_policies" }

type PolicyVersion struct {
	PolicyID     uint64 `gorm:"primaryKey;autoIncrement:false"`
	Version      uint64 `gorm:"primaryKey;autoIncrement:false"`
	Jurisdiction string
	Program      string
	Topic        string
	SubjectType  string
	EventType    string
	ValidFrom    string
	ValidUntil   string
	ReviewDueAt  string
	Snapshot     policy.Rule `gorm:"serializer:json"`
	EditorID     uint64
	ReviewerID   uint64
	PublishedAt  time.Time
	Supersedes   uint64

	// 只在读取时计算，不写回发布快照。
	Blocked        bool `gorm:"->"`
	SystemVerified bool `gorm:"->"`
	Replaced       bool `gorm:"->"`
}

func (PolicyVersion) TableName() string { return "ai_policy_versions" }

type PolicyEvent struct {
	ID            uint64
	PolicyID      uint64
	Version       uint64
	DraftRevision uint64
	Action        string
	ActorID       uint64
	Reason        string
	EventAt       time.Time
}

func (PolicyEvent) TableName() string { return "ai_policy_events" }
