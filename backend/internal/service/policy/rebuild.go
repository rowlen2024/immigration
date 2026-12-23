//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  根据审核清单和官方原件快照重建政策版本
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	policysource "mygo-immigration/backend/internal/service/policy/source"
)

// 只从通过完整性校验的本地清单构造。确认摘要还绑定可接纳的快照，
// 预览与执行期间文件改变、证据过期均须重新确认。
type PolicyRebuild struct {
	rows         []dto.PolicyCreate
	resources    []string
	preview      policySettings
	citations    map[string][]domain.Source
	baselines    map[string]policySeedSnapshot
	confirmation string
}

func PreparePolicyRebuild(manifest, snapshots string) (*PolicyRebuild, error) {
	now := time.Now()
	rows, err := evidence.ReadManifest(manifest, evidence.Day(now))
	if err != nil {
		return nil, err
	}
	plan := &PolicyRebuild{
		rows:      rows,
		citations: map[string][]domain.Source{},
	}
	for _, item := range rows {
		for _, s := range item.Draft.Sources {
			raw := policyfetch.ResourceURL(s.URL)
			if raw == "" || !evidence.OfficialSource(raw) {
				return nil, fmt.Errorf("%s 来源地址无效", item.Key)
			}
			if len(plan.citations[raw]) == 0 {
				plan.resources = append(plan.resources, raw)
			}
			plan.citations[raw] = append(plan.citations[raw], s)
		}
	}
	slices.Sort(plan.resources)
	h := sha256.New()
	fmt.Fprintln(h, evidence.ManifestSHA256)
	if snapshots != "" {
		plan.baselines, err = readPolicySnapshots(snapshots, plan.citations, now, h)
		if err != nil {
			return nil, err
		}
	}
	plan.preview = envPolicySettings()
	for _, raw := range plan.resources {
		fmt.Fprintf(h, "\n%s %t %s", raw, plan.preview.trustedURL(raw), plan.baselines[raw].Digest)
	}
	plan.confirmation = fmt.Sprintf("%x", h.Sum(nil))
	return plan, nil
}

func (p *PolicyRebuild) Confirmation() string { return p.confirmation }

func (p *PolicyRebuild) Summary() string {
	enabled := 0
	for _, raw := range p.resources {
		if p.preview.trustedURL(raw) {
			enabled++
		}
	}
	complete := 0
	for _, row := range p.rows {
		if !slices.ContainsFunc(row.Draft.Sources, func(s domain.Source) bool {
			return p.baselines[policyfetch.ResourceURL(s.URL)].Digest == ""
		}) {
			complete++
		}
	}
	return fmt.Sprintf("政策 %d 条，来源资源 %d 个，已核准监测地址 %d 个，可建立基线 %d 个，全部来源均有基线的政策 %d 条", len(p.rows), len(p.resources), enabled, len(p.baselines), complete)
}

// Apply 是显式管理命令的唯一写入点。工作台从不可变政策版本内的 URL
// 关联去掉页码后的来源，同一份 PDF 只登记一个监测资源。
func (p *PolicyRebuild) Apply(ctx context.Context, repo *repository.PolicyRepo, reviewer uint64, confirmation string) error {
	if reviewer == 0 || confirmation == "" || confirmation != p.confirmation {
		return errors.New("请核对审核人以及清单和采集快照的确认摘要")
	}
	return repo.ForRequest(ctx).ReplacePolicies(reviewer, func(r *repository.PolicyRepo) error {
		now := time.Now()
		if err := evidence.ValidateManifest(p.rows, evidence.Day(now)); err != nil {
			return err
		}
		cfg, err := loadPolicySettings(r, true)
		if err != nil {
			return err
		}
		for _, raw := range p.resources {
			enabled := cfg.trustedURL(raw)
			if enabled != p.preview.trustedURL(raw) {
				return errors.New("清单授权范围与后台监测配置不一致，请同步命令环境后重新预览")
			}
			source := model.PolicySource{
				Title:         p.citations[raw][0].Title,
				URL:           raw,
				IntervalHours: policysource.DefaultHours,
				Enabled:       enabled,
				OwnerID:       reviewer,
				Revision:      1,
				Status:        "unchecked",
			}
			var check model.PolicySourceCheck
			if snap, ok := p.baselines[raw]; ok {
				if snap.FetchedAt.After(now) || now.Sub(snap.FetchedAt) > 24*time.Hour {
					return errors.New("来源快照已过期，请重新预览")
				}
				check = policysource.RecordCheck(&source, reviewer, snap.FetchedAt, snap.Text, nil)
				source.AttemptedAt = &snap.FetchedAt
				if snap.confirmed {
					source.ConfirmedAt, source.ConfirmedDigest, source.ConfirmedMaterial = &now, source.Digest, source.Material
				}
			}
			source.NextCheckAt = policysource.FirstCheck(source, now)
			if err := r.AddSource(&source); err != nil {
				return err
			}
			if source.CheckedAt != nil {
				check.SourceID = source.ID
				if err := r.RecordSourceCheck(&check); err != nil {
					return err
				}
			}
		}
		for _, item := range p.rows {
			d := item.Draft
			row := model.Policy{
				PolicyKey:      item.Key,
				State:          "published",
				OwnerID:        reviewer,
				CurrentVersion: 1,
				BaseVersion:    1,
				DraftRevision:  1,
				UpdatedAt:      now,
			}
			indexPolicy(&row, d)
			if err := r.Save(&row); err != nil {
				return err
			}
			indexed := *d
			indexed.Scope = evidence.ScopeIndex(d.Scope)
			conflicts, err := r.Conflicts(row.ID, indexed)
			if err != nil {
				return err
			}
			if len(conflicts) > 0 {
				return fmt.Errorf("%s 的适用范围与 %s 冲突", item.Key, conflicts[0])
			}
			version := model.PolicyVersion{
				PolicyID:     row.ID,
				Version:      1,
				Jurisdiction: indexed.Jurisdiction,
				Program:      indexed.Program,
				Topic:        indexed.Topic,
				SubjectType:  indexed.SubjectType,
				EventType:    indexed.EventType,
				ValidFrom:    d.ValidFrom,
				ValidUntil:   d.ValidUntil,
				ReviewDueAt:  d.ReviewDueAt,
				Snapshot:     *d,
				EditorID:     reviewer,
				ReviewerID:   reviewer,
				PublishedAt:  now,
			}
			if err := r.Publish(&version); err != nil {
				return err
			}
			event := model.PolicyEvent{
				PolicyID:      row.ID,
				Version:       1,
				DraftRevision: 1,
				ActorID:       reviewer,
				EventAt:       now,
				Action:        "rebuild",
				Reason:        "已审核政策清单及所附来源快照，重建摘要 " + p.confirmation,
			}
			if err := r.Record(&event); err != nil {
				return err
			}
		}
		return nil
	})
}
