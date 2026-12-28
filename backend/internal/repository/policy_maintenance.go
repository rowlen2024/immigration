package repository

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
)

func (r *PolicyRepo) AutomationAI() *AIRepo { return &AIRepo{db: r.db} }

func (r *PolicyRepo) SaveMaintenance(v *model.PolicyMaintenance) error {
	return r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(v).Error
}

func (r *PolicyRepo) RefreshDue(id, version uint64, due string) error {
	return r.db.Model(&model.Policy{}).Where("id=? AND current_version=?", id, version).UpdateColumn("review_due_at", due).Error
}

func (r *PolicyRepo) PauseMaintenance(id uint64, paused bool) error {
	if err := r.db.Model(&model.Policy{}).Where("id=?", id).UpdateColumns(map[string]any{"maintenance_paused": paused, "draft_revision": gorm.Expr("draft_revision+1")}).Error; err != nil {
		return err
	}
	return r.db.Model(&model.PolicyMaintenance{}).Where("policy_id=?", id).Updates(map[string]any{
		"next_attempt_at": nil, "lease_token": "", "attempts": 0, "status": gorm.Expr("IF(status='transition',status,'')"), "reason": "",
	}).Error
}

// 包括未来版本生效前仍然有效的前一版，已被取代的历史版本不再续期。
const liveVersions = `(v.valid_until='' OR v.valid_until>?) AND NOT EXISTS
 (SELECT 1 FROM ai_policy_versions n WHERE n.policy_id=v.policy_id AND n.version>v.version AND n.valid_from<=GREATEST(v.valid_from,?))`

type MaintenanceKey struct{ PolicyID, Version uint64 }

func (r *PolicyRepo) NextMaintenance(now time.Time, day string) (key MaintenanceKey, err error) {
	err = r.db.Table("ai_policy_versions v").Joins(policyMaintenanceJoin).Joins("JOIN ai_policies p ON p.id=v.policy_id").
		Where("NOT p.maintenance_paused AND p.state='published' AND p.draft_json IS NULL").
		Where("NOT "+withdrawnQuery).Where(liveVersions, day, day).
		Where("m.next_attempt_at IS NULL OR m.next_attempt_at<=?", now).
		Order("m.next_attempt_at,v.policy_id,v.version DESC").Select("v.policy_id,v.version").Limit(1).Scan(&key).Error
	return
}

// 发布契约最多三处来源。精确、区分大小写地比较 URL，PDF 页码不参与资源匹配。
func usingPolicySource(url string) func(*gorm.DB) *gorm.DB {
	return func(q *gorm.DB) *gorm.DB {
		return q.Where(`(CAST(SUBSTRING_INDEX(JSON_UNQUOTE(JSON_EXTRACT(v.snapshot,'$.sources[0].url')),'#',1) AS BINARY)=?
 OR CAST(SUBSTRING_INDEX(JSON_UNQUOTE(JSON_EXTRACT(v.snapshot,'$.sources[1].url')),'#',1) AS BINARY)=?
 OR CAST(SUBSTRING_INDEX(JSON_UNQUOTE(JSON_EXTRACT(v.snapshot,'$.sources[2].url')),'#',1) AS BINARY)=?)`, url, url, url)
	}
}

func (r *PolicyRepo) SourceInUse(url string, day string) (bool, error) {
	var count int64
	err := r.db.Table("ai_policy_versions v").Scopes(usingPolicySource(url)).Where("NOT "+withdrawnQuery).Where(liveVersions, day, day).Count(&count).Error
	return count > 0, err
}

// 与原文写入同一事务。已变化的当前依据须立即停用，不能等到异步任务完成。
// 失败只唤醒重试，不删除最后一次有效核验。目录发现另行处理。
func (r *PolicyRepo) WakeSource(url, day string, now time.Time, reason string) error {
	changed := reason != ""
	var keys []struct{ PolicyID, Version, DraftRevision uint64 }
	if err := r.db.Table("ai_policy_versions v").Joins("JOIN ai_policies p ON p.id=v.policy_id").Select("v.policy_id,v.version,p.draft_revision").
		Scopes(usingPolicySource(url)).Where("NOT "+withdrawnQuery).Where(liveVersions, day, day).
		Order("v.policy_id,v.version").Scan(&keys).Error; err != nil {
		return err
	}
	for _, k := range keys {
		m := model.PolicyMaintenance{PolicyID: k.PolicyID, Version: k.Version, Blocked: changed}
		changes := map[string]any{"next_attempt_at": nil, "lease_token": ""}
		if changed {
			m.Status, m.Reason = "waiting", reason
			changes["blocked"], changes["status"], changes["reason"] = true, m.Status, m.Reason
		}
		if err := r.db.Clauses(clause.OnConflict{DoUpdates: clause.Assignments(changes)}).Create(&m).Error; err != nil {
			return err
		}
		if changed {
			if err := r.Record(&model.PolicyEvent{PolicyID: k.PolicyID, Version: k.Version, DraftRevision: k.DraftRevision, Action: "auto_block", Reason: m.Reason, EventAt: now}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *PolicyRepo) NextIntake(now time.Time) (id uint64, err error) {
	err = r.db.Table("ai_policy_sources s").Joins("LEFT JOIN ai_policy_intakes i ON i.source_id=s.id").
		Where("s.enabled AND NOT s.directory AND s.checked_at IS NOT NULL AND s.status NOT IN ('unchecked','failed') AND s.attempted_at<=s.checked_at").
		Where("s.intake OR (s.parent_id=0 AND i.queued_revision>0 AND i.queued_revision=s.revision AND i.attempt_digest=s.digest)").
		Where("i.source_id IS NULL OR i.attempt_digest<>s.digest OR i.next_attempt_at<=? OR (i.status='waiting' AND i.next_attempt_at IS NULL AND i.lease_token='')", now).
		Order("i.next_attempt_at,s.id").Select("s.id").Limit(1).Scan(&id).Error
	return
}

func (r *PolicyRepo) Intake(id uint64) (v model.PolicyIntake, err error) {
	err = r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("source_id=?", id).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.PolicyIntake{SourceID: id}, nil
	}
	return
}

func (r *PolicyRepo) SaveIntake(v *model.PolicyIntake) error {
	return r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(v).Error
}

func (r *PolicyRepo) CloseLinks(url, state string) error {
	return r.db.Model(&model.PolicySourceLink{}).Where("state='pending' AND url=?", url).Update("state", state).Error
}

func (r *PolicyRepo) ReplacementHead(key string) (p model.Policy, err error) {
	err = r.db.Where("policy_key=?", key).Take(&p).Error
	return
}

func (r *PolicyRepo) IgnoreDiscovery(id uint64, url string) error {
	// 管理员忽略公告时撤销由该栏目自动分配的入库任务，避免迟到的响应再次发布。
	if err := r.db.Model(&model.PolicySource{}).Where("parent_id=? AND url=? AND intake", id, url).
		UpdateColumns(map[string]any{"intake": false, "revision": gorm.Expr("revision+1")}).Error; err != nil {
		return err
	}
	return nil
}

func (r *PolicyRepo) IntakeRuns(sources []model.PolicySource) (map[uint64]model.PolicyRun, error) {
	out := map[uint64]model.PolicyRun{}
	temporary := make(map[uint64]*model.PolicySource, len(sources))
	var ids []uint64
	for i := range sources {
		v := &sources[i]
		ids = append(ids, v.ID)
		if !v.Intake {
			temporary[v.ID] = v
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.PolicyIntake
	err := r.db.Omit("discovery_queue").Where("source_id IN ?", ids).Find(&rows).Error
	for _, row := range rows {
		if src := temporary[row.SourceID]; src != nil {
			finished := row.Status == "published" || row.Status == "linked" || row.Status == "irrelevant"
			if src.Digest != row.AttemptDigest || !finished && (src.Revision != row.QueuedRevision || src.ParentID != 0 || src.Directory) {
				continue
			}
		}
		out[row.SourceID] = row.PolicyRun
	}
	return out, err
}

// 人工撤回的最新版本仍是同范围自动入库的边界。普通冲突查询为允许人工纠错会排除
// 撤回版本，此处单独检查，避免换一个来源地址就将撤回的结论重新发布。
func (r *PolicyRepo) WithdrawnScope(d policy.Rule) (bool, error) {
	var count int64
	q := r.db.Table("ai_policy_versions v").Joins("JOIN ai_policies p ON p.id=v.policy_id AND p.current_version=v.version").
		Where(withdrawnQuery).Where("v.jurisdiction=? AND v.program=? AND v.topic=? AND v.subject_type=? AND v.event_type=?", d.Jurisdiction, d.Program, d.Topic, d.SubjectType, d.EventType).
		Where("v.valid_until='' OR v.valid_until>?", d.ValidFrom)
	if d.ValidUntil != "" {
		q = q.Where("v.valid_from<?", d.ValidUntil)
	}
	err := q.Count(&count).Error
	return count != 0, err
}
