package model

import "time"

type PolicySourceLink struct {
	ID, SourceID uint64
	URL, State   string
	FoundAt      time.Time
}

func (PolicySourceLink) TableName() string { return "ai_policy_source_links" }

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
