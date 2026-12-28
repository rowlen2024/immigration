package repository

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/model"
)

func (r *PolicyRepo) LockedSource(id uint64) (row model.PolicySource, err error) {
	err = r.db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error
	return
}

// 目录首次检查只登记已有清单，后续新增才进入发现队列。链接从不直接变成可信地址。
func (r *PolicyRepo) RecordLinks(source uint64, initial bool, urls []string, now time.Time) error {
	state := "pending"
	if initial {
		state = "existing"
	}
	var batch []model.PolicySourceLink
	for _, raw := range urls {
		batch = append(batch, model.PolicySourceLink{SourceID: source, URL: raw, FoundAt: now, State: state})
	}
	if len(batch) == 0 {
		return nil
	}
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&batch, 50).Error
}

type LinkResult struct {
	model.PolicySourceLink
	Title                       string
	TargetID                    uint64
	TargetRevision              uint64
	TargetStatus                string
	TargetEnabled, TargetIntake bool
	TargetFailures              int
	TargetNext                  *time.Time
	Run                         model.PolicyRun `gorm:"embedded;embeddedPrefix:run_"`
}

func (r *PolicyRepo) Links(page, size int) (rows []LinkResult, total int64, err error) {
	db := r.db.Table("ai_policy_source_links l").Joins("JOIN ai_policy_sources s ON l.source_id=s.id").Where("l.state='pending'")
	if err = db.Count(&total).Error; err == nil {
		err = db.Joins("LEFT JOIN ai_policy_sources t ON t.url=l.url").Joins("LEFT JOIN ai_policy_intakes i ON i.source_id=t.id").Select(`l.*,s.title,t.id target_id,t.revision target_revision,t.status target_status,
  t.enabled target_enabled,t.intake target_intake,t.failure_count target_failures,t.next_check_at target_next,
  i.status run_status,i.reason run_reason,i.attempts run_attempts,i.next_attempt_at run_next_attempt_at`).Order("l.id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error
	}
	return
}

func (r *PolicyRepo) Link(id uint64) (row model.PolicySourceLink, err error) {
	err = r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("state='pending' AND id=?", id).Take(&row).Error
	return
}
func (r *PolicyRepo) DecideLink(id uint64, state string) error {
	return r.db.Model(&model.PolicySourceLink{}).Where("id=?", id).Update("state", state).Error
}

func (r *PolicyRepo) UnregisteredLinks(id uint64) ([]model.PolicySourceLink, error) {
	var rows []model.PolicySourceLink
	err := r.db.Table("ai_policy_source_links l").Joins("LEFT JOIN ai_policy_sources t ON t.url=l.url").
		Where("l.source_id=? AND l.state='pending' AND t.id IS NULL", id).
		Select("l.*").Order("l.id").Find(&rows).Error
	return rows, err
}

func (r *PolicyRepo) PendingDirectories(lock bool, ids []uint64) (map[uint64]int, error) {
	if lock {
		// 用锁定读看见锁住来源前刚提交的链接，不能沿用早先的版本快照。
		var pending []uint64
		err := r.db.Model(&model.PolicySourceLink{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("source_id IN ? AND state='pending'", ids).Order("source_id,id").Pluck("source_id", &pending).Error
		result := map[uint64]int{}
		for _, id := range pending {
			result[id]++
		}
		return result, err
	}
	var counts []struct {
		SourceID uint64
		Total    int
	}
	q := r.db.Model(&model.PolicySourceLink{}).Where("state='pending'")
	if ids != nil {
		q = q.Where("source_id IN ?", ids)
	}
	err := q.Select("source_id,COUNT(*) AS total").Group("source_id").Scan(&counts).Error
	result := map[uint64]int{}
	for _, v := range counts {
		result[v.SourceID] = v.Total
	}
	return result, err
}

func (r *PolicyRepo) KnowledgeSources(lock bool, urls []string) ([]model.PolicySource, error) {
	var rows []model.PolicySource
	q := r.db.Order("id")
	if len(urls) == 0 {
		q = q.Omit("confirmed_material")
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if urls != nil {
		q = q.Where("url IN ?", urls)
	}
	err := q.Find(&rows).Error
	return rows, err
}

type KnowledgePolicy struct {
	model.PolicyVersion
	DraftRevision  uint64
	State          string
	CurrentVersion uint64
	Paused         bool
	Maintenance    model.PolicyMaintenance `gorm:"embedded;embeddedPrefix:run_"`
}

// knowledgeVersions 统一列表、变更检查和实时核验对撤回版本的排除规则。
func (r *PolicyRepo) knowledgeVersions() *gorm.DB {
	return r.db.Table("ai_policy_versions v").Joins(policyMaintenanceJoin).
		Joins("JOIN ai_policies p ON p.id=v.policy_id").Where("NOT " + withdrawnQuery)
}

// knowledgeQuery 查询含维护日期的完整核验事实。
func (r *PolicyRepo) knowledgeQuery() *gorm.DB {
	return r.knowledgeVersions().Select(effectivePolicyFields + `,p.draft_revision,p.state,p.current_version,p.maintenance_paused paused,
 m.fingerprint run_fingerprint,m.checked_on run_checked_on,m.review_due_at run_review_due_at,
 m.verified_at run_verified_at,m.actor_id run_actor_id,m.last_update_at run_last_update_at,
 m.status run_status,m.reason run_reason,m.attempts run_attempts,m.attempt_digest run_attempt_digest,
 m.next_attempt_at run_next_attempt_at,m.lease_token run_lease_token`)
}

// VersionSourceURLs 只从不可变版本读取需要锁定的来源。维护进度在取得原件锁后再读。
func (r *PolicyRepo) VersionSourceURLs(id, version uint64) ([]string, error) {
	var row struct {
		URLs []string `gorm:"column:urls;serializer:json"`
	}
	err := r.db.Model(&model.PolicyVersion{}).Select("JSON_EXTRACT(snapshot,'$.sources[*].url') AS urls").
		Where("policy_id=? AND version=?", id, version).Take(&row).Error
	return row.URLs, err
}

func (r *PolicyRepo) KnowledgeVersion(id, version uint64) (KnowledgePolicy, error) {
	return r.knowledgeVersion(id, version, false)
}

func (r *PolicyRepo) LockedKnowledgeVersion(id, version uint64) (KnowledgePolicy, error) {
	return r.knowledgeVersion(id, version, true)
}

func (r *PolicyRepo) knowledgeVersion(id, version uint64, lock bool) (KnowledgePolicy, error) {
	var p KnowledgePolicy
	q := r.knowledgeQuery()
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Where("v.policy_id=? AND v.version=?", id, version).Take(&p).Error
	p.Maintenance.PolicyID, p.Maintenance.Version = id, version
	p.Maintenance.SystemVerified, p.Maintenance.Blocked = p.SystemVerified, p.Blocked
	return p, err
}

func (r *PolicyRepo) NoteResearch(item *model.PolicyResearch) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 采集、停用和重建均可能发生在检索后。用当前读锁住同一版来源，
		// 不允许过期的任务把已清理的摘录写入新库。
		if item.SourceID != 0 {
			var row model.PolicySource
			if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id=? AND revision=? AND enabled AND status NOT IN ('failed','unchecked') AND attempted_at<=checked_at", item.SourceID, item.SourceRevision).
				Take(&row).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{
			"source_id": item.SourceID, "source_revision": item.SourceRevision, "excerpt": item.Excerpt,
			"occurrences": gorm.Expr("occurrences + 1"), "resolved": false, "updated_at": item.UpdatedAt,
		})}).Create(item).Error
	})
}

type ResearchResult struct {
	model.PolicyResearch
	Source model.PolicySource `gorm:"embedded;embeddedPrefix:ref_"`
}

// unresolvedResearch 让知识库汇总与缺证列表共用筛选条件，读取明细时才关联来源。
func (r *PolicyRepo) unresolvedResearch() *gorm.DB {
	return r.db.Table("ai_policy_research r").Where("r.resolved=0")
}

func (r *PolicyRepo) ResearchResults(page, size int) (rows []ResearchResult, total int64, err error) {
	db := r.unresolvedResearch()
	if err = db.Count(&total).Error; err == nil {
		err = db.Joins("LEFT JOIN ai_policy_sources s ON s.id=r.source_id").
			Select(`r.*,s.title ref_title,s.url ref_url,s.revision ref_revision,s.status ref_status,
			s.enabled ref_enabled,s.checked_at ref_checked_at,s.attempted_at ref_attempted_at,s.interval_hours ref_interval_hours`).
			Order("r.updated_at DESC,r.id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error
	}
	return
}

func (r *PolicyRepo) ResolveResearch(id uint64, occurrences int) (bool, error) {
	db := r.db.Model(&model.PolicyResearch{}).Where("id=? AND occurrences=? AND resolved=0", id, occurrences).Update("resolved", true)
	return db.RowsAffected == 1, db.Error
}
