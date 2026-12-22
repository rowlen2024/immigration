//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  网站设置的单站点存储快照
//
//  Date: 2026-12-22
//  Author: mixlinker

package model

import (
	"encoding/json"
	"time"
)

// SiteSettings 对应迁移创建的唯一网站设置行，缺行表示存储异常。
type SiteSettings struct {
	// ID 固定为 1。
	ID uint64 `gorm:"primaryKey;autoIncrement:false"`
	// ConfigValue 保留旧版完整 JSON，只有从未设置时为 SQL NULL。
	ConfigValue json.RawMessage `gorm:"type:json"`
	// Revision 是写入时用于并发控制的快照修订号。
	Revision uint64
	// CreatedAt 保留首次创建配置记录的时间。
	CreatedAt time.Time
	// UpdatedAt 与修订号一起标识网站公开版本。
	UpdatedAt time.Time
}

// TableName 指定由 SQL 迁移管理的网站设置表。
func (SiteSettings) TableName() string { return "site_settings" }
