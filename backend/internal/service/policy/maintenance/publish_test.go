//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策自动续核的时限、编号和实质变更判定测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// TestPolicyMaintenanceDatesAndIdentity 覆盖月检窗口、有效期、自动编号及示例变更。
func TestPolicyMaintenanceDatesAndIdentity(t *testing.T) {
	now := time.Now()
	d := policytest.Example()
	url := d.Sources[0].URL
	r := &model.PolicySource{
		CheckedAt:     &now,
		IntervalHours: 720,
	}
	lib := Library{ByURL: map[string]*model.PolicySource{url: r}}
	evidenceDates(&d, now, lib)
	if d.ReviewDueAt <= evidence.Day(now.Add(720*time.Hour)) {
		t.Fatal("月检日期出现空窗")
	}
	d.ValidUntil = evidence.Day(now.AddDate(0, 0, 6))
	evidenceDates(&d, now, lib)
	if d.ReviewDueAt != d.ValidUntil {
		t.Fatal("核验越过法定时限")
	}
	b := d
	b.CheckedAt, b.ReviewDueAt, b.Example = "", "", "换一种写法"
	if !sameOfficialFacts(d, b) || !evidence.ValidKey(officialPolicyKey(d)) || !evidence.Text(officialPolicyKey(d), 64) {
		t.Fatal("编号或事实判定错误")
	}
	b.Exceptions = "只适用于获批申请人"
	if sameOfficialFacts(d, b) {
		t.Fatal("例外发生变化")
	}
}
