//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  官方材料快照和知识库的联动验收
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// 自选验收只消费本机最新采集文件。无网络请求，不以补造第二次检查通过连续核验。
func TestPolicyLibraryAcceptanceMySQL(t *testing.T) {
	path := os.Getenv("POLICY_TEST_SNAPSHOTS")
	if path == "" {
		t.Skip("未指定 POLICY_TEST_SNAPSHOTS")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("POLICY_TEST_SNAPSHOTS 须为绝对路径")
	}
	manifest := filepath.Join("..", "..", "..", "..", "docs", "plans", "policy-seeds", "current.json")
	rows, err := evidence.ReadManifest(manifest, evidence.Day(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	var resources []string
	refs := 0
	for _, item := range rows {
		for _, src := range item.Draft.Sources {
			refs++
			raw := policyfetch.ResourceURL(src.URL)
			if !slices.Contains(resources, raw) {
				resources = append(resources, raw)
			}
		}
	}
	t.Setenv("AI_POLICY_SOURCE_URLS", strings.Join(resources, " "))
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "false")
	plan, err := PreparePolicyRebuild(manifest, path)
	if err != nil {
		t.Fatal(err)
	}
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	repo := repos.Policies
	svc := New(repo)
	ctx := t.Context()
	user := model.User{
		Username:     "library-" + uuid.NewString(),
		PasswordHash: "unused",
		Role:         "admin",
		Status:       1,
	}
	if err := tx.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(ctx, repo, user.ID, plan.Confirmation()); err != nil {
		t.Fatal(err)
	}

	var sources []model.PolicySource
	if err := tx.Find(&sources).Error; err != nil {
		t.Fatal(err)
	}
	if len(sources) != len(resources) {
		t.Fatalf("来源资源 %d/%d", len(sources), len(resources))
	}
	byURL := map[string]uint64{}
	var schedule []time.Time
	confirmed, checked := 0, 0
	for _, s := range sources {
		if !s.Enabled || s.OwnerID != user.ID || s.Revision != 1 || byURL[s.URL] != 0 || !slices.Contains(resources, s.URL) {
			t.Fatalf("来源 %d 未正确登记", s.ID)
		}
		byURL[s.URL] = s.ID
		if s.IntervalHours != source.DefaultHours || !s.NextCheckAt.After(time.Now()) || s.AttemptedAt != nil && s.NextCheckAt.Before(s.AttemptedAt.Add(24*time.Hour)) {
			t.Fatalf("来源 %d 的首次自动检查时间无效", s.ID)
		}
		schedule = append(schedule, s.NextCheckAt)
		snap, ok := plan.baselines[s.URL]
		if !ok {
			if s.Status != "unchecked" || s.CheckedAt != nil || s.Material != "" || source.Confirmed(s) {
				t.Fatalf("无快照来源 %d 被计为已检查", s.ID)
			}
			continue
		}
		checked++
		if s.Digest != snap.Digest || s.Material != snap.Text || s.Status != "baseline" || s.SuccessCount != 1 || source.Confirmed(s) != snap.confirmed {
			t.Fatalf("来源 %d 采集状态或原文与审核版本不一致", s.ID)
		}
		if snap.confirmed {
			if s.ConfirmedMaterial != s.Material {
				t.Fatalf("来源 %d 基线不一致", s.ID)
			}
			confirmed++
		}
	}
	slices.SortFunc(schedule, time.Time.Compare)
	left, peak := 0, 0
	for i, at := range schedule {
		for at.Sub(schedule[left]) >= time.Hour {
			left++
		}
		peak = max(peak, i-left+1)
	}
	if peak == len(schedule) && len(schedule) > 1 {
		t.Fatal("全部来源挤在同一小时检查")
	}
	t.Logf("首次自动检查时间从 %s 至 %s，滑动一小时峰值 %d", schedule[0].Format(time.RFC3339), schedule[len(schedule)-1].Format(time.RFC3339), peak)
	var checks int64
	if err := tx.Model(&model.PolicySourceCheck{}).Where("actor_id=? AND status='baseline'", user.ID).Count(&checks).Error; err != nil {
		t.Fatal(err)
	}
	if checked != len(plan.baselines) || checks != int64(checked) || confirmed == 0 {
		t.Fatalf("检查记录 %d，快照 %d，已确认 %d", checks, len(plan.baselines), confirmed)
	}

	catalogue, err := repo.WritingCatalogue()
	if err != nil || len(catalogue) != len(rows) {
		t.Fatalf("写作目录 %d/%d %v", len(catalogue), len(rows), err)
	}
	for _, v := range catalogue {
		if v.Version != 1 || v.EditorID != user.ID || v.ReviewerID != user.ID || v.Withdrawn {
			t.Fatalf("版本 %d 归属或状态不符", v.PolicyID)
		}
		selected := probeWritingPolicy(t, repos, v.Snapshot.Title, v.PolicyID).catalogue
		if !slices.ContainsFunc(selected, func(it repository.WritingScope) bool { return it.PolicyID == v.PolicyID && it.Version == v.Version }) {
			t.Errorf("正式库标题检索未命中政策 %d", v.PolicyID)
		}
	}
	for _, item := range rows {
		list, err := svc.List(ctx, dto.PolicyQuery{
			Keyword: item.Draft.Title,
			State:   "published",
			Page:    1,
			PerPage: 20,
		})
		if err != nil || !slices.ContainsFunc(list.Items, func(i dto.PolicySummary) bool { return i.Key == item.Key && i.Title == item.Draft.Title }) {
			t.Fatalf("后台标题检索 %s %v", item.Key, err)
		}
	}

	// 已审核基线可直接进入核验，无须二次抓取或逐条授权。
	seen := map[uint64]bool{}
	observed, linked := 0, 0
	for page := 1; len(seen) < len(rows); page++ {
		board, err := svc.Knowledge(ctx, "", page, 20)
		if err != nil {
			t.Fatal(err)
		}
		if board.Total != int64(len(rows)) || board.Published != len(rows) || board.Sources != len(resources) || len(board.Items) == 0 || board.Healthy != confirmed || board.AutoEnabled {
			t.Fatalf("首次采集工作台汇总异常，已发布 %d，来源 %d，连续健康 %d，可复核 %d", board.Published, board.Sources, board.Healthy, board.Ready)
		}
		for _, item := range board.Items {
			if seen[item.PolicyID] || len(item.Evidence) == 0 {
				t.Fatalf("工作台政策 %d 重复或错误续期", item.PolicyID)
			}
			seen[item.PolicyID] = true
			complete := true
			for _, e := range item.Evidence {
				linked++
				raw := policyfetch.ResourceURL(e.URL)
				if e.SourceID == 0 || e.SourceID != byURL[raw] {
					t.Fatalf("政策 %d 缺失来源关联", item.PolicyID)
				}
				if plan.baselines[raw].confirmed {
					if e.Status != "ok" || e.Excerpt == "" {
						t.Fatalf("政策 %d 来源 %d 未通过证据定位，状态 %s", item.PolicyID, e.SourceID, e.Status)
					}
				} else {
					complete = false
				}
			}
			if complete {
				observed++
			}
		}
	}
	if linked != refs {
		t.Fatalf("关联引文 %d/%d", linked, refs)
	}
	t.Logf("写作与后台标题 %d 条，来源 %d 个，检查 %d 个，确认 %d 个，原文完整定位 %d 条，关联引文 %d 处", len(rows), len(resources), checked, confirmed, observed, linked)
}
