package model

import "time"

// PolicyRun 只保存可展示的处理状态。原始响应、失败正文和模型错误不入队列。
type PolicyRun struct {
	Status, Reason string
	Attempts       int
	AttemptDigest  string
	NextAttemptAt  *time.Time
	LeaseToken     string
}

type PolicyMaintenance struct {
	PolicyID                            uint64 `gorm:"primaryKey;autoIncrement:false"`
	Version                             uint64 `gorm:"primaryKey;autoIncrement:false"`
	Fingerprint, CheckedOn, ReviewDueAt string
	VerifiedAt                          *time.Time
	ActorID                             uint64
	LastUpdateAt                        *time.Time
	Blocked, SystemVerified             bool
	PolicyRun
}

func (PolicyMaintenance) TableName() string { return "ai_policy_maintenance" }

type PolicyIntake struct {
	CandidateID, CandidateVersion, CandidateRevision uint64
	SourceID                                         uint64 `gorm:"primaryKey;autoIncrement:false"`
	QueuedRevision                                   uint64
	DiscoveryQueue                                   *string `gorm:"type:json"`
	PolicyRun
}

func (PolicyIntake) TableName() string { return "ai_policy_intakes" }
