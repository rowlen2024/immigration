package repository

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/model"
)

// QueueDiscovery 在来源更新事务内排队。单次分析不改变来源的长期自动入库配置。
func (r *PolicyRepo) QueueDiscovery(sourceID uint64) error {
	row, err := r.LockedSource(sourceID)
	if err != nil {
		return err
	}
	if row.Directory || !row.Enabled || row.Digest == "" || !row.Intake && row.ParentID != 0 {
		return gorm.ErrRecordNotFound
	}
	run, err := r.Intake(sourceID)
	if err != nil {
		return err
	}
	if run.AttemptDigest == row.Digest && run.Status == "waiting" && (row.Intake || run.QueuedRevision == row.Revision) &&
		(run.NextAttemptAt == nil || run.NextAttemptAt.After(time.Now())) {
		return nil
	}
	next := model.PolicyIntake{
		SourceID: sourceID,
		PolicyRun: model.PolicyRun{
			Status:        "waiting",
			Reason:        "已排队，等待分析原文中的新增事项",
			AttemptDigest: row.Digest,
		},
	}
	if !row.Intake {
		next.QueuedRevision = row.Revision
	}
	return r.SaveIntake(&next)
}

// FollowDiscoveryConfirmation 确认比较基线会推进一次原件修订，保留已有单次任务。
func (r *PolicyRepo) FollowDiscoveryConfirmation(id, revision uint64) error {
	if revision < 2 {
		return nil
	}
	return r.db.Model(&model.PolicyIntake{}).Where("source_id=? AND queued_revision=?", id, revision-1).
		UpdateColumn("queued_revision", revision).Error
}

// FollowDiscoveryCheck 同一原件的检查开始与结束各推进一次修订。停用、撤销或配置变更不会继承旧授权。
func (r *PolicyRepo) FollowDiscoveryCheck(id, revision uint64) error {
	if revision < 3 {
		return nil
	}
	return r.db.Model(&model.PolicyIntake{}).Where("source_id=? AND queued_revision=?", id, revision-2).
		UpdateColumn("queued_revision", revision).Error
}

// DiscoveryPolicies 仅向入库流程提供该原件尚有效或未来生效的已发布规则，包含暂停或另有草稿的事项。
func (r *PolicyRepo) DiscoveryPolicies(url, day string) ([]KnowledgePolicy, error) {
	var rows []KnowledgePolicy
	err := r.knowledgeVersions().Scopes(usingPolicySource(url)).Where(liveVersions, day, day).
		Select("v.policy_id,v.version,v.snapshot,p.draft_revision").Order("v.policy_id,v.version").Find(&rows).Error
	return rows, err
}

// DiscoveryDrafts 发布锁内读取草稿当前范围。已发布条目的索引仍是旧范围，必须读取草稿本身。
func (r *PolicyRepo) DiscoveryDrafts() ([]model.Policy, error) {
	var rows []model.Policy
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("state IN ('draft','review') AND draft_json IS NOT NULL").
		Select(`id,JSON_OBJECT(
 'jurisdiction',draft_json->'$.jurisdiction','program',draft_json->'$.program','topic',draft_json->'$.topic',
 'subject_type',draft_json->'$.subject_type','event_type',draft_json->'$.event_type',
 'valid_from',draft_json->'$.valid_from','valid_until',draft_json->'$.valid_until') AS draft_json`).
		Order("id").Find(&rows).Error
	return rows, err
}
