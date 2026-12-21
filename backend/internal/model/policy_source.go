package model

import "time"

type PolicySource struct {
	ID                                   uint64
	Title, URL                           string
	IntervalHours                        int
	Enabled                              bool
	Revision, OwnerID                    uint64
	Status, Digest, Material, Difference string
	AttemptedAt, CheckedAt, ChangedAt    *time.Time
	NextCheckAt                          time.Time
	ConfirmedDigest, ConfirmedMaterial   string
	ConfirmedAt                          *time.Time
	SuccessCount, FailureCount           int
	LastError                            string
	Directory, Intake                    bool
	DirectoryChecked                     bool
	ParentID                             uint64
}

func (PolicySource) TableName() string { return "ai_policy_sources" }

type PolicySourceCheck struct {
	ID, SourceID, ActorID                      uint64
	CheckedAt                                  time.Time
	Status, PreviousDigest, Digest, Difference string
}

func (PolicySourceCheck) TableName() string { return "ai_policy_source_checks" }
