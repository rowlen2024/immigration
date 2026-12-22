package service

import (
	"strings"

	"mygo-immigration/backend/internal/repository"
)

// versionQuery 仅负责执行公开版本的聚合查询。
type versionQuery interface {
	// VersionFromQuery 根据查询和条件参数返回数据版本。
	VersionFromQuery(query string, args ...any) (repository.PublicVersion, error)
}

// tableVersion 使用指定范围内记录的最新更新时间与数量构建版本。
func tableVersion(repo versionQuery, table, where string, args ...interface{}) (repository.PublicVersion, error) {
	query := "SELECT MAX(updated_at) AS updated_at, COUNT(*) AS count FROM " + table
	if strings.TrimSpace(where) != "" {
		query += " WHERE " + where
	}
	return repo.VersionFromQuery(query, args...)
}

func publicSlug(key, prefix string) string {
	return strings.TrimPrefix(key, prefix)
}
