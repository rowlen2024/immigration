//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策知识库列表、核验与维护入口
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"slices"
	"sort"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/knowledge"
)

// knowledgeAccess 复用政策配置的来源授权，不向列表暴露整个政策服务。
func (cfg policySettings) knowledgeAccess() knowledge.Access {
	return knowledge.Access{
		PolicySettings: cfg.PolicySettings,
		TrustedURL:     cfg.trustedURL,
	}
}

// loadKnowledgeAccess 在当前一致性读或锁定读中加载授权。
func loadKnowledgeAccess(r *repository.PolicyRepo, lock bool) (knowledge.Access, error) {
	cfg, err := loadPolicySettings(r, lock)
	return cfg.knowledgeAccess(), err
}

// Knowledge 校验后台状态筛选并返回实时索引对应的当页结果。
func (s *Service) Knowledge(ctx context.Context, status string, page, size int) (dto.PolicyKnowledge, error) {
	if !slices.Contains([]string{"", "ready", "attention", "due", "normal", "waiting", "future", "historical", "retrying", "paused", "updated"}, status) {
		var out dto.PolicyKnowledge
		out.Items = []dto.PolicyKnowledgeItem{}
		return out, ai.ErrBadRequest
	}
	return s.knowledge.Page(ctx, status, page, size, time.Now())
}

// 批量事务重新锁定发布头与来源，过期勾选、变化和编辑竞争导致整批回滚。
func (s *Service) VerifyKnowledge(ctx context.Context, uid uint64, in dto.PolicyVerifyInput) error {
	if uid == 0 || !in.Reviewed || len(in.Items) < 1 || len(in.Items) > 20 {
		return ai.ErrBadRequest
	}
	sort.Slice(in.Items, func(i, j int) bool { return in.Items[i].PolicyID < in.Items[j].PolicyID })
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if err := r.LockRelease(); err != nil {
			return err
		}
		for i, key := range in.Items {
			if key.PolicyID == 0 || key.Token == "" || i > 0 && key.PolicyID == in.Items[i-1].PolicyID {
				return ai.ErrBadRequest
			}
			if err := s.maintenance.Verify(r, uid, key, time.Now()); err != nil {
				return err
			}
		}
		return nil
	}))
}

func (s *Service) Maintenance(ctx context.Context, uid, id uint64, in dto.PolicyMaintenanceInput) error {
	if uid == 0 || id == 0 || in.Version == 0 || in.Revision == 0 {
		return ai.ErrBadRequest
	}
	return policyError(s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		row, err := r.Get(id, true)
		if err != nil {
			return err
		}
		if row.CurrentVersion != in.Version || row.DraftRevision != in.Revision {
			return ai.ErrConflict
		}
		p, err := r.KnowledgeVersion(id, in.Version)
		if err != nil {
			return err
		}
		if p.Paused == in.Paused {
			return ai.ErrConflict
		}
		if err = r.PauseMaintenance(id, in.Paused); err != nil {
			return err
		}
		action, reason := "auto_resume", "管理员恢复官方来源自动维护"
		if in.Paused {
			action, reason = "auto_pause", "管理员暂停自动维护，已有核验时限保持不变"
		}
		return r.Record(&model.PolicyEvent{
			PolicyID:      id,
			Version:       in.Version,
			DraftRevision: in.Revision + 1,
			ActorID:       uid,
			Action:        action,
			Reason:        reason,
			EventAt:       time.Now(),
		})
	}))
}
