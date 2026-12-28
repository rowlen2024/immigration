//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策草稿、版本发布和撤回事务
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/knowledge"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/workbenchseo"
)

// Service 负责政策授权、来源、知识库及版本的业务入口。
type Service struct {
	// seo 仅缓存可公开的标题、描述及查重结果。复查状态按当前授权和依据实时计算。
	seo workbenchseo.Cache
	// knowledge 仅共享当前数据库的只读列表，不参与核验写入。
	knowledge *knowledge.List
	// maintenance 编排事务内的政策复核以及事务外的模型评估。
	maintenance maintenance.Workflow[policySettings]
	// repo 绑定政策发布与监测数据。
	repo *repository.PolicyRepo
}

// New 绑定政策仓储和本实例的列表索引、维护流程。
func New(repo *repository.PolicyRepo) *Service {
	return &Service{
		knowledge:   knowledge.New(repo, loadKnowledgeAccess),
		maintenance: newMaintenance(repo),
		repo:        repo,
	}
}

func policyError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &ai.Error{
			Code:    404,
			Message: "政策或版本不存在",
		}
	}
	var dbErr *mysql.MySQLError
	if errors.As(err, &dbErr) && dbErr.Number == 1062 {
		return &ai.Error{
			Code:    409,
			Message: "政策编号或版本已存在",
		}
	}
	return err
}

func policyItem(row model.Policy) dto.PolicyItem {
	return dto.PolicyItem{
		ID:             row.ID,
		Key:            row.PolicyKey,
		Title:          row.Title,
		Jurisdiction:   row.Jurisdiction,
		Program:        row.Program,
		Topic:          row.Topic,
		SubjectType:    row.SubjectType,
		State:          row.State,
		CurrentVersion: row.CurrentVersion,
		BaseVersion:    row.BaseVersion,
		DraftRevision:  row.DraftRevision,
		OwnerID:        row.OwnerID,
		ReviewDueAt:    row.ReviewDueAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func policyEvents(rows []model.PolicyEvent) []dto.PolicyEvent {
	out := make([]dto.PolicyEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, dto.PolicyEvent{
			Action:        r.Action,
			ActorID:       r.ActorID,
			Version:       r.Version,
			DraftRevision: r.DraftRevision,
			Reason:        r.Reason,
			EventAt:       r.EventAt,
		})
	}
	return out
}

func policyVersion(v repository.VersionState, today string) dto.PolicyHistory {
	state := "active"
	switch {
	case v.Withdrawn:
		state = "withdrawn"
	case !evidence.Approved(v.PolicyVersion):
		state = "expired"
	case evidence.Archived(v.PolicyVersion, today):
		state = "historical"
	case v.ReviewDueAt <= today:
		state = "expired"
	case v.ValidFrom > today:
		state = "future"
	}
	return dto.PolicyHistory{
		Version:     v.Version,
		Title:       v.Snapshot.Title,
		State:       state,
		EditorID:    v.EditorID,
		ReviewerID:  v.ReviewerID,
		PublishedAt: v.PublishedAt,
		Supersedes:  v.Supersedes,
	}
}

func (s *Service) List(ctx context.Context, q dto.PolicyQuery) (dto.PolicyList[dto.PolicySummary], error) {
	out := dto.PolicyList[dto.PolicySummary]{Items: []dto.PolicySummary{}}
	if !slices.Contains([]string{"", "draft", "review", "published", "withdrawn", "empty"}, q.State) || !evidence.Text(q.Keyword, 120) || !evidence.Text(q.Jurisdiction, 40) || !evidence.Text(q.Program, 80) || !evidence.Text(q.Topic, 80) || q.ReviewBy != "" && !evidence.Date(q.ReviewBy) {
		return out, ai.ErrBadRequest
	}
	rows, total, err := s.repo.ForRequest(ctx).List(q)
	if err != nil {
		return out, err
	}
	out.Total = total
	for _, row := range rows {
		if !row.Blocked {
			row.BlockReason = ""
		}
		out.Items = append(out.Items, dto.PolicySummary{
			PolicyItem:  policyItem(row.Policy),
			Blocked:     row.Blocked,
			BlockReason: row.BlockReason,
			Authority:   row.Authority,
			ValidFrom:   row.ValidFrom,
			ValidUntil:  row.ValidUntil,
			CheckedAt:   row.CheckedAt,
		})
	}
	return out, nil
}

func (s *Service) History(ctx context.Context, id uint64, page, size int) (dto.PolicyList[dto.PolicyHistory], error) {
	out := dto.PolicyList[dto.PolicyHistory]{Items: []dto.PolicyHistory{}}
	r := s.repo.ForRequest(ctx)
	if _, err := r.Get(id, false); err != nil {
		return out, policyError(err)
	}
	rows, total, err := r.History(id, page, size)
	if err != nil {
		return out, err
	}
	out.Total = total
	today := evidence.Day(time.Now())
	for _, v := range rows {
		out.Items = append(out.Items, policyVersion(v, today))
	}
	return out, nil
}

func (s *Service) Version(ctx context.Context, id, version uint64) (dto.PolicyHistory, error) {
	r := s.repo.ForRequest(ctx)
	v, err := r.Version(id, version)
	if err != nil {
		return dto.PolicyHistory{}, policyError(err)
	}
	events, err := r.Events(id, version)
	out := policyVersion(v, evidence.Day(time.Now()))
	out.Snapshot = &v.Snapshot
	out.Events = policyEvents(events)
	return out, err
}

func policyDetail(r *repository.PolicyRepo, row model.Policy) (dto.PolicyDetail, error) {
	out := dto.PolicyDetail{
		PolicyItem: policyItem(row),
		Draft:      row.Draft,
		Conflicts:  []string{},
	}
	if row.CurrentVersion != 0 {
		v, err := r.Version(row.ID, row.CurrentVersion)
		if err != nil {
			return out, err
		}
		summary := policyVersion(v, evidence.Day(time.Now()))
		out.Blocked = !v.Withdrawn && !evidence.Approved(v.PolicyVersion)
		summary.Snapshot = &v.Snapshot
		out.Current = &summary
	}
	if d := row.Draft; d != nil && evidence.ScopeOK(d.Scope, true) && d.ValidFrom != "" {
		indexed := *d
		indexed.Scope = evidence.ScopeIndex(d.Scope)
		keys, err := r.Conflicts(row.ID, indexed)
		if err != nil {
			return out, err
		}
		out.Conflicts = append(out.Conflicts, keys...)
	}
	events, err := r.Events(row.ID, 0)
	out.Events = policyEvents(events)
	return out, err
}

func (s *Service) Detail(ctx context.Context, id uint64) (dto.PolicyDetail, error) {
	var out dto.PolicyDetail
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		row, err := r.Get(id, false)
		if err != nil {
			return err
		}
		out, err = policyDetail(r, row)
		return err
	})
	return out, policyError(err)
}

func indexPolicy(row *model.Policy, d *domain.Rule) {
	row.Title = d.Title
	row.Jurisdiction = d.Jurisdiction
	row.Program = d.Program
	row.Topic = d.Topic
	row.SubjectType = d.SubjectType
	row.ReviewDueAt = d.ReviewDueAt
}

func (s *Service) Create(ctx context.Context, uid uint64, in dto.PolicyCreate) (dto.PolicyDetail, error) {
	var out dto.PolicyDetail
	if !evidence.ValidKey(in.Key) {
		return out, evidence.Invalid("编号须以英文小写字母开头，共 2–64 位，可用数字、短横线或下划线")
	}
	if err := evidence.Validate(in.Draft, false, evidence.Day(time.Now())); err != nil {
		return out, err
	}
	row := model.Policy{
		PolicyKey:     in.Key,
		Draft:         in.Draft,
		DraftRevision: 1,
		State:         "draft",
		OwnerID:       uid,
	}
	indexPolicy(&row, in.Draft)
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if err := r.Save(&row); err != nil {
			return err
		}
		if err := r.Record(&model.PolicyEvent{
			PolicyID:      row.ID,
			Action:        "create",
			ActorID:       uid,
			DraftRevision: 1,
			EventAt:       time.Now(),
		}); err != nil {
			return err
		}
		var err error
		out, err = policyDetail(r, row)
		return err
	})
	return out, policyError(err)
}

// 每次操作同时核对当前发布版本和共享草稿修订号，撤回后也不回退最新版本编号。
func (s *Service) Edit(ctx context.Context, uid, id uint64, operation string, in dto.PolicyEdit) (dto.PolicyDetail, error) {
	var out dto.PolicyDetail
	in.Reason = strings.TrimSpace(in.Reason)
	if !evidence.Text(in.Reason, 400) {
		return out, evidence.Invalid("操作说明包含敏感信息或超过 400 字")
	}
	if operation != "save" && operation != "discard" && operation != "submit" && in.Reason == "" {
		return out, evidence.Invalid("请填写操作说明")
	}
	if (operation == "save") != (in.Draft != nil) || (operation == "withdraw" || operation == "rollback") != (in.TargetVersion > 0) {
		return out, ai.ErrBadRequest
	}
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if operation == "publish" || operation == "withdraw" {
			if err := r.LockRelease(); err != nil {
				return err
			}
		}
		row, err := r.Get(id, true)
		if err != nil {
			return err
		}
		if row.BaseVersion != in.BaseVersion || row.DraftRevision != in.DraftRevision {
			return ai.ErrConflict
		}
		now := time.Now()
		today := evidence.Day(now)
		target := row.CurrentVersion
		switch operation {
		case "save":
			// 草稿中的发布日期可能已被主动清空，仅在没有草稿时读取当前版本。
			if in.Draft.InheritsEffectiveOn() {
				if row.Draft != nil {
					in.Draft.EffectiveOn = row.Draft.EffectiveOn
				} else if row.CurrentVersion != 0 {
					v, err := r.Version(id, row.CurrentVersion)
					if err != nil {
						return err
					}
					in.Draft.EffectiveOn = v.Snapshot.EffectiveOn
				}
			}
			if err := evidence.Validate(in.Draft, false, today); err != nil {
				return err
			}
			row.Draft, row.State, row.OwnerID = in.Draft, "draft", uid
			if row.CurrentVersion == 0 {
				indexPolicy(&row, in.Draft)
			}
		case "discard":
			if row.Draft == nil {
				return ai.ErrConflict
			}
			row.Draft = nil
			row.State = "empty"
			if row.CurrentVersion != 0 {
				v, err := r.Version(id, row.CurrentVersion)
				if err != nil {
					return err
				}
				row.State = "published"
				if v.Withdrawn {
					row.State = "withdrawn"
				}
				row.OwnerID = v.EditorID
			}
		case "submit":
			if row.State != "draft" {
				return ai.ErrConflict
			}
			if err := evidence.Validate(row.Draft, true, today); err != nil {
				return err
			}
			row.State = "review"
		case "return":
			if row.State != "review" {
				return ai.ErrConflict
			}
			row.State = "draft"
		case "publish":
			if row.State != "review" || !in.Reviewed {
				return evidence.Invalid("请提交审核并确认已核实来源与适用条件")
			}
			if err := evidence.Validate(row.Draft, true, today); err != nil {
				return err
			}
			d := *row.Draft
			indexed := d
			indexed.Scope = evidence.ScopeIndex(d.Scope)
			conflicts, err := r.Conflicts(id, indexed)
			if err != nil {
				return err
			}
			if len(conflicts) > 0 {
				return evidence.Invalid("存在相同适用范围与区间的有效政策，请先核对冲突")
			}
			target++
			v := model.PolicyVersion{
				PolicyID:     id,
				Version:      target,
				Jurisdiction: indexed.Jurisdiction,
				Program:      indexed.Program,
				Topic:        indexed.Topic,
				SubjectType:  indexed.SubjectType,
				EventType:    d.EventType,
				ValidFrom:    d.ValidFrom,
				ValidUntil:   d.ValidUntil,
				ReviewDueAt:  d.ReviewDueAt,
				Snapshot:     d,
				EditorID:     row.OwnerID,
				ReviewerID:   uid,
				PublishedAt:  now,
				Supersedes:   row.CurrentVersion,
			}
			if err := r.Publish(&v); err != nil {
				return err
			}
			indexPolicy(&row, &d)
			row.CurrentVersion, row.BaseVersion, row.Draft, row.State = target, target, nil, "published"
		case "withdraw", "rollback":
			target = in.TargetVersion
			v, err := r.Version(id, target)
			if err != nil {
				return err
			}
			if operation == "withdraw" {
				if v.Withdrawn {
					return ai.ErrConflict
				}
				if target == row.CurrentVersion && row.Draft == nil {
					row.State = "withdrawn"
				}
				if row.State == "review" {
					row.State = "draft"
				}
			} else {
				if row.Draft != nil {
					return evidence.Invalid("已有团队草稿，请先处理后再恢复")
				}
				d := v.Snapshot
				d.CheckedAt, d.ReviewDueAt = "", ""
				row.Draft, row.OwnerID, row.State = &d, uid, "draft"
			}
		default:
			return ai.ErrBadRequest
		}
		row.DraftRevision++
		if err := r.Save(&row); err != nil {
			return err
		}
		e := model.PolicyEvent{
			PolicyID:      id,
			Version:       target,
			DraftRevision: row.DraftRevision,
			Action:        operation,
			Reason:        in.Reason,
			ActorID:       uid,
			EventAt:       now,
		}
		if err := r.Record(&e); err != nil {
			return err
		}
		out, err = policyDetail(r, row)
		return err
	})
	return out, policyError(err)
}
