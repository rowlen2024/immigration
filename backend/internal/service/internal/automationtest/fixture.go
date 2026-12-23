//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策监测与模型计量集成测试共用的事务和来源数据
//
//  Date: 2026-12-23
//  Author: mixlinker

package automationtest

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// URL 为官方来源授权测试使用的合成目录地址。
const URL = "https://www.immd.gov.hk/hks/"

// Repo 使用独立事务和当前用例的环境配置初始化自动维护仓储。
func Repo(t *testing.T) (*repository.PolicyRepo, time.Time) {
	t.Helper()
	tx := servicetest.Open(t).Begin()
	t.Cleanup(func() { tx.Rollback(); repository.SetDefaultDB(nil) })
	t.Setenv("AI_POLICY_SOURCE_URLS", URL)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", URL+"news/")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	return repository.New(tx).Policies, time.Now().Truncate(time.Second)
}

// AddSource 写入已完成首次采集的测试来源。
func AddSource(t *testing.T, r *repository.PolicyRepo, now time.Time, path, body string, directory bool) model.PolicySource {
	t.Helper()
	checked := now.Add(-time.Hour)
	src := model.PolicySource{
		Title:            "独立试验公告",
		URL:              URL + path,
		Enabled:          true,
		Directory:        directory,
		DirectoryChecked: directory,
		Intake:           !directory,
		Revision:         1,
		IntervalHours:    168,
		AttemptedAt:      &checked,
		NextCheckAt:      now.AddDate(0, 0, 6),
	}
	source.RecordCheck(&src, 0, checked, body, nil)
	if err := r.AddSource(&src); err != nil {
		t.Fatal(err)
	}
	return src
}
