package model

import (
	"crypto/sha256"
	"encoding/json"

	"mygo-immigration/backend/internal/policy"
)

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
	// BodyDigest 单独绑定已审的页面类型、文章标题和正文，旧版未能确认时为空。
	BodyDigest string
	Stale      bool
}

func (PagePolicyRef) TableName() string { return "page_policy_refs" }

// ReviewDigest 沿用已保存的整稿摘要格式，必须与升级前的五个字段及顺序一致。
func (p *Page) ReviewDigest() [32]byte {
	data, _ := json.Marshal([]string{p.PageType, p.Title, p.Content, p.MetaTitle, p.MetaDescription})
	return sha256.Sum256(data)
}

// BodyDigest 排除 SEO，避免搜索标题改动遮蔽正文引用的政策变化。
func (p *Page) BodyDigest() [32]byte {
	data, _ := json.Marshal([]string{p.PageType, p.Title, p.Content})
	return sha256.Sum256(data)
}
