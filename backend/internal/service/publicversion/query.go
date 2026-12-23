//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  公开资源版本查询和键解析
//
//  Date: 2026-12-23
//  Author: mixlinker

package publicversion

import (
	"strings"

	"mygo-immigration/backend/internal/repository"
)

// versionQuery 仅负责执行公开版本的聚合查询。
type versionQuery interface {
	// VersionFromQuery 根据查询和条件参数返回数据版本。
	VersionFromQuery(query string, args ...any) (repository.PublicVersion, error)
}

// TableVersion 使用指定范围内记录的最新更新时间与数量构建版本。
func TableVersion(repo versionQuery, table, where string, args ...interface{}) (repository.PublicVersion, error) {
	query := "SELECT MAX(updated_at) AS updated_at, COUNT(*) AS count FROM " + table
	if strings.TrimSpace(where) != "" {
		query += " WHERE " + where
	}
	return repo.VersionFromQuery(query, args...)
}

// Slug 从版本键中取出约定前缀后的资源标识。
func Slug(key, prefix string) string {
	return strings.TrimPrefix(key, prefix)
}
