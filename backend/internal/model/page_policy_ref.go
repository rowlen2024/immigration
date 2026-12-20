package model

import "mygo-immigration/backend/internal/policy"

// PolicyID、Version 均为 0 标记已完整审核且无政策断言，不能等同于从未审核。
type PagePolicyRef struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement"`
	PageID      uint64
	PolicyID    uint64
	Version     uint64
	Scope       policy.Scope `gorm:"serializer:json"`
	EventDate   string
	Historical  bool
	Quote       string
	SavedDigest string
	Stale       bool
}

func (PagePolicyRef) TableName() string { return "page_policy_refs" }
