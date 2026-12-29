//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  自动维护的真实材料回放测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// 同一份文件的所有引文合并进一份合成文本，PDF 按物理页定位。
// 同页优先放较长原句，短引已被包含时复用同一位置。
func syntheticPolicyDocument(t testing.TB, refs []domain.Source) string {
	t.Helper()
	pages := map[int][]string{}
	last := 1
	pdf := strings.HasSuffix(strings.ToLower(policyfetch.ResourceURL(refs[0].URL)), ".pdf")
	for _, ref := range refs {
		page := 1
		if _, fragment, ok := strings.Cut(ref.URL, "#page="); ok {
			var err error
			if page, err = strconv.Atoi(fragment); err != nil || page < 1 || !pdf {
				t.Fatalf("无效的引文页码 %s", ref.URL)
			}
		}
		pages[page] = append(pages[page], evidence.QuoteText(ref.Quote))
		last = max(last, page)
	}
	var text strings.Builder
	for i := 1; i <= last; i++ {
		if pdf {
			fmt.Fprintf(&text, "【第 %d 页】\n", i)
		}
		slices.SortStableFunc(pages[i], func(a, b string) int { return len(b) - len(a) })
		var part strings.Builder
		for _, quote := range pages[i] {
			if !strings.Contains(part.String(), quote) {
				part.WriteString(quote + "\n")
			}
		}
		text.WriteString(part.String())
	}
	body := strings.TrimSpace(text.String())
	for _, ref := range refs {
		if status, _ := evidence.SourceExcerpt(body, ref); status != "ok" {
			t.Fatalf("合成文件引文未唯一定位 %s %s", ref.URL, status)
		}
	}
	return body
}

// 用清单最后核验日固定时间，只验证已确认且未变化的材料如何自动维护。
// 合成文本不代表真实网页可达、引文仍然成立或线上自动监测覆盖率。
func TestPolicySyntheticMaintenanceMySQL(t *testing.T) {
	rows := readPolicySeeds(t)
	refs := map[string][]domain.Source{}
	var urls []string
	var today string
	var citations int
	for _, row := range rows {
		today = max(today, row.Draft.CheckedAt)
		for _, ref := range row.Draft.Sources {
			url := policyfetch.ResourceURL(ref.URL)
			if len(refs[url]) == 0 {
				urls = append(urls, url)
			}
			refs[url] = append(refs[url], ref)
			citations++
		}
	}
	t.Setenv("AI_POLICY_SOURCE_URLS", strings.Join(urls, " "))
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "0")
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		t.Fatal(err)
	}
	now := day.Add(4 * time.Hour) // 北京时间正午
	baseline, published := now.Add(-2*time.Hour), now.Add(-time.Hour)
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx).Policies
	user := model.User{
		Username:     "replay-" + uuid.NewString(),
		PasswordHash: "unused",
		Role:         "admin",
		Status:       1,
	}
	if err := tx.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	original := make(map[uint64]domain.Rule)
	err = repo.ReplacePolicies(user.ID, func(r *repository.PolicyRepo) error {
		for _, url := range urls {
			body := syntheticPolicyDocument(t, refs[url])
			src := model.PolicySource{
				Title:         refs[url][0].Title,
				URL:           url,
				Enabled:       true,
				Revision:      1,
				OwnerID:       user.ID,
				IntervalHours: source.DefaultHours,
				AttemptedAt:   &now,
				NextCheckAt:   now.Add(source.Interval(source.DefaultHours)),
			}
			source.RecordCheck(&src, user.ID, baseline, body, nil)
			src.ConfirmedAt, src.ConfirmedDigest, src.ConfirmedMaterial = &baseline, src.Digest, body
			if check := source.RecordCheck(&src, 0, now, body, nil); check.Status != "unchanged" || !source.Confirmed(src) {
				t.Fatalf("未建立未变基线 %s", url)
			}
			if err := r.AddSource(&src); err != nil {
				return err
			}
		}
		for _, row := range rows {
			head := model.Policy{
				PolicyKey:      row.Key,
				State:          "published",
				OwnerID:        user.ID,
				CurrentVersion: 1,
				BaseVersion:    1,
				DraftRevision:  1,
				UpdatedAt:      published,
			}
			indexPolicy(&head, row.Draft)
			if err := r.Save(&head); err != nil {
				return err
			}
			v := indexedPolicyVersion(1, *row.Draft).PolicyVersion
			v.PolicyID, v.EditorID, v.ReviewerID, v.PublishedAt = head.ID, user.ID, user.ID, published
			if err := r.Publish(&v); err != nil {
				return err
			}
			original[head.ID] = v.Snapshot
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := New(repo)
	calls := 0
	noModel := func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		calls++
		return maintenance.Decision{}, ai.ErrDisabled
	}
	// 逐个领取，最多处理清单条数。无待办时再执行一轮验证幂等性。
	for i := 0; i <= len(rows); i++ {
		if err := svc.maintenance.MaintainOne(t.Context(), now, noModel); err != nil {
			t.Fatal(err)
		}
	}
	if key, err := repo.NextMaintenance(now, today); err != nil || key.PolicyID != 0 || calls != 0 {
		t.Fatalf("领取未完成或调用了模型，待办 %+v，调用 %d，错误 %v", key, calls, err)
	}
	lib, err := readPolicyLibrary(repo, now)
	if err != nil || len(lib.ByID) != len(urls) {
		t.Fatalf("来源 %d/%d，错误 %v", len(lib.ByID), len(urls), err)
	}
	results, err := replayKnowledge(repo)
	if err != nil || len(results) != len(rows) {
		t.Fatalf("政策 %d/%d，错误 %v", len(results), len(rows), err)
	}
	var current, future, historical int
	for _, p := range results {
		rule := original[p.PolicyID]
		it := lib.Check(p).Item
		if p.Version != 1 || p.CurrentVersion != 1 || p.DraftRevision != 1 || p.Blocked {
			t.Fatalf("意外改版或阻断 %d", p.PolicyID)
		}
		for _, e := range it.Evidence {
			if e.Status != "ok" || e.Excerpt == "" {
				t.Fatalf("未定位引文 %d %s", p.PolicyID, e.Status)
			}
		}
		if rule.ValidUntil != "" && rule.ValidUntil <= today {
			historical++
			if it.Status != "historical" || it.Automatic || it.CanAutomate || p.Maintenance.VerifiedAt != nil {
				t.Fatalf("历史规则被自动续核 %d", p.PolicyID)
			}
			continue
		}
		want := "normal"
		if rule.ValidFrom > today {
			future++
			want = "future"
		} else {
			current++
		}
		due := policyWindow(now, 30)
		if rule.ValidUntil != "" {
			due = min(due, rule.ValidUntil)
		}
		if it.Status != want || !it.Automatic || !it.Eligible || !it.CanAutomate || it.ReviewDueAt != due ||
			p.Maintenance.CheckedOn != today || p.Maintenance.Fingerprint == "" || p.Maintenance.Attempts != 0 {
			t.Fatalf("自动核验状态不符 %d，预期 %s，实际 %s，原因 %s", p.PolicyID, want, it.Status, it.Reason)
		}
	}
	var versions []model.PolicyVersion
	if err := tx.Find(&versions).Error; err != nil || len(versions) != len(rows) {
		t.Fatalf("版本数 %d/%d，错误 %v", len(versions), len(rows), err)
	}
	for _, v := range versions {
		if v.Version != 1 || !v.PublishedAt.Equal(published) || !reflect.DeepEqual(v.Snapshot, original[v.PolicyID]) {
			t.Fatalf("发布快照或时间被改写 %d", v.PolicyID)
		}
	}
	var verified int64
	if err := tx.Model(&model.PolicyEvent{}).Where("action = ? AND actor_id = 0", "auto_verify").Count(&verified).Error; err != nil || int(verified) != current+future {
		t.Fatalf("自动核验事件 %d/%d，错误 %v", verified, current+future, err)
	}
	t.Logf("合成未变原文回放（非官网实测）%s，政策 %d，资源 %d，引用 %d，正常 %d，待生效 %d，历史排除 %d，自动核验 %d，模型调用 %d，新增版本 %d",
		today, len(rows), len(urls), citations, current, future, historical, verified, calls, len(versions)-len(rows))
}
