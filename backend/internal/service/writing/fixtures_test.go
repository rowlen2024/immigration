//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作检索单测使用的清单和仓储替身
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"os"
	"path/filepath"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// readPolicySeeds 读取与正式重建相同的清单并校验摘要。
func readPolicySeeds(t testing.TB) []dto.PolicyCreate {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "..", "docs")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("当前检出不含政策清单")
	}
	rows, err := evidence.ReadManifest(filepath.Join(dir, "plans", "policy-seeds", "current.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// unusedVersions 只用于应在读取版本前结束的检索分支。
type unusedVersions struct {
	// t 报告未预期的检索。
	t testing.TB
}

// ImpactVersions 表示未通过候选范围校验就开始读取证据。
func (r unusedVersions) ImpactVersions(ids []uint64) ([]repository.VersionState, error) {
	r.t.Helper()
	r.t.Fatalf("不应查询范围外政策 %v", ids)
	return nil, nil
}
