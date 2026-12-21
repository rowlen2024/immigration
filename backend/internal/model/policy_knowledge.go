package model

import "time"

type PolicySourceLink struct {
	ID, SourceID uint64
	URL, State   string
	FoundAt      time.Time
}

func (PolicySourceLink) TableName() string { return "ai_policy_source_links" }

type PolicyVerification struct {
	PolicyID    uint64 `gorm:"primaryKey;autoIncrement:false"`
	Version     uint64 `gorm:"primaryKey;autoIncrement:false"`
	Fingerprint string
	VerifiedAt  time.Time
	ActorID     uint64
	AutoUntil   string
}

func (PolicyVerification) TableName() string { return "ai_policy_verifications" }

type PolicyResearch struct {
	ID                       uint64
	Fingerprint, Question    string
	SourceID, SourceRevision uint64
	Excerpt                  string
	Occurrences              int
	Resolved                 bool
	UpdatedAt                time.Time
}

func (PolicyResearch) TableName() string { return "ai_policy_research" }
