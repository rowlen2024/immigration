package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
)

// Keep policy drafts and matching text out of interpolated SQL logs.
type PolicyRepo struct{ db *gorm.DB }

func (r *PolicyRepo) ForRequest(ctx context.Context) *PolicyRepo {
	return &PolicyRepo{r.db.Session(&gorm.Session{Context: ctx, Logger: logger.Discard})}
}

func (r *PolicyRepo) Transaction(fn func(*PolicyRepo) error) error {
	return r.db.Transaction(func(db *gorm.DB) error { return fn(&PolicyRepo{db}) })
}

// The first policy row is permanent. Serializing release/withdrawal here
// also covers the first publication of two previously unrelated drafts.
func (r *PolicyRepo) LockRelease() error {
	var head model.Policy
	return r.db.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&head).Error
}

type PolicySummary struct {
	model.Policy
	Blocked                                     bool
	Authority, ValidFrom, ValidUntil, CheckedAt string
}

func (r *PolicyRepo) List(q dto.PolicyQuery) ([]PolicySummary, int64, error) {
	db := r.db.Model(&model.Policy{})
	for _, pair := range [][2]string{{"jurisdiction", q.Jurisdiction}, {"program", q.Program}, {"topic", q.Topic}, {"state", q.State}} {
		if pair[1] != "" {
			db = db.Where("ai_policies."+pair[0]+" = ?", pair[1])
		}
	}
	if q.Keyword != "" {
		db = db.Where("INSTR(title, ?) > 0 OR INSTR(policy_key, ?) > 0", q.Keyword, q.Keyword)
	}
	if q.ReviewBy != "" {
		db = db.Where("ai_policies.review_due_at <> '' AND ai_policies.review_due_at <= ?", q.ReviewBy)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []PolicySummary
	// Never mix a work-in-progress edit with dates on a published version.
	const summary = `ai_policies.id, policy_key, title, ai_policies.jurisdiction, ai_policies.program,
		ai_policies.topic, ai_policies.subject_type, current_version, draft_revision, base_version,
		ai_policies.state, ai_policies.owner_id, ai_policies.review_due_at, ai_policies.updated_at,
		(v.version IS NOT NULL AND (` + unavailablePolicyVersion + `)) AS blocked,
		JSON_UNQUOTE(JSON_EXTRACT(COALESCE(v.snapshot, draft_json), '$.sources[0].authority')) AS authority,
		CASE WHEN ` + maintainedPolicyDates + ` THEN m.checked_on ELSE
			JSON_UNQUOTE(JSON_EXTRACT(COALESCE(v.snapshot, draft_json), '$.checked_at')) END AS checked_at,
		JSON_UNQUOTE(JSON_EXTRACT(COALESCE(v.snapshot, draft_json), '$.valid_from')) AS valid_from,
		JSON_UNQUOTE(JSON_EXTRACT(COALESCE(v.snapshot, draft_json), '$.valid_until')) AS valid_until`
	err := db.Select(summary).Joins("LEFT JOIN ai_policy_versions v ON v.policy_id=ai_policies.id AND v.version=ai_policies.current_version").
		Joins(policyMaintenanceJoin).Order("ai_policies.updated_at DESC, ai_policies.id DESC").Offset((q.Page - 1) * q.PerPage).Limit(q.PerPage).Find(&rows).Error
	return rows, total, err
}

func (r *PolicyRepo) Get(id uint64, lock bool) (model.Policy, error) {
	var row model.Policy
	db := r.db
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.First(&row, id).Error
	return row, err
}

func (r *PolicyRepo) Save(row *model.Policy) error {
	if row.ID == 0 {
		return r.db.Create(row).Error
	}
	return r.db.Model(row).Select("*").Omit("id", "policy_key").Updates(row).Error
}

func (r *PolicyRepo) Publish(v *model.PolicyVersion) error { return r.db.Create(v).Error }
func (r *PolicyRepo) Record(e *model.PolicyEvent) error    { return r.db.Create(e).Error }

func (r *PolicyRepo) Events(id, version uint64) ([]model.PolicyEvent, error) {
	db := r.db.Where("policy_id = ?", id)
	if version > 0 {
		db = db.Where("version = ?", version)
	}
	var rows []model.PolicyEvent
	err := db.Order("id DESC").Limit(30).Find(&rows).Error
	return rows, err
}

type VersionState struct {
	model.PolicyVersion
	Withdrawn bool
}

const withdrawnQuery = "EXISTS (SELECT 1 FROM ai_policy_events e WHERE e.policy_id=v.policy_id AND e.version=v.version AND e.action='withdraw')"
const replacedQuery = "EXISTS (SELECT 1 FROM ai_policy_versions n WHERE n.policy_id=v.policy_id AND n.version>v.version AND n.valid_from<=DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR))"

// 核验只覆盖同一内容版的两项日期。保留被阻断和已撤回的后继版本，
// 先确定事件日适用的版本，再判断能否使用，防止前一版重新生效。
const policyMaintenanceJoin = "LEFT JOIN ai_policy_maintenance m ON m.policy_id=v.policy_id AND m.version=v.version"
const unavailablePolicyVersion = "COALESCE(m.blocked,0) OR (v.reviewer_id=0 AND (v.editor_id<>0 OR NOT COALESCE(m.system_verified,0)))"
const maintainedPolicyDates = "m.checked_on<>'' AND m.review_due_at<>''"
const effectivePolicyDue = "CASE WHEN " + maintainedPolicyDates + " THEN m.review_due_at ELSE v.review_due_at END"
const effectivePolicyFields = `v.policy_id,v.version,v.jurisdiction,v.program,v.topic,v.subject_type,v.event_type,
	v.valid_from,v.valid_until,v.editor_id,v.reviewer_id,v.published_at,v.supersedes,
	COALESCE(m.blocked,0) AS blocked,COALESCE(m.system_verified,0) AS system_verified,
	` + replacedQuery + ` AS replaced, ` + effectivePolicyDue + ` AS review_due_at,
	CASE WHEN ` + maintainedPolicyDates + ` THEN JSON_SET(v.snapshot,
		'$.checked_at',m.checked_on,'$.review_due_at',m.review_due_at) ELSE v.snapshot END AS snapshot`

func (r *PolicyRepo) versions() *gorm.DB {
	return r.db.Table("ai_policy_versions v").Joins(policyMaintenanceJoin).
		Select(effectivePolicyFields + ", " + withdrawnQuery + " AS withdrawn")
}

func (r *PolicyRepo) History(id uint64, page, perPage int) ([]VersionState, int64, error) {
	var total int64
	if err := r.db.Model(&model.PolicyVersion{}).Where("policy_id=?", id).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []VersionState
	err := r.versions().Where("v.policy_id=?", id).Order("v.version DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error
	return rows, total, err
}

func (r *PolicyRepo) Version(id, version uint64) (VersionState, error) {
	var row VersionState
	err := r.versions().Where("v.policy_id=? AND v.version=?", id, version).Take(&row).Error
	return row, err
}

// Earlier publications are superseded from the newer start date, including
// when the replacement is later withdrawn. Never resurrect an old version.
func (r *PolicyRepo) Candidates(date string, scope policy.Scope, text string) ([]model.PolicyVersion, error) {
	db := r.db.Table("ai_policy_versions v").Joins(policyMaintenanceJoin).Select(effectivePolicyFields).
		Where("v.valid_from <= ? AND (v.valid_until='' OR v.valid_until>?)", date, date).
		Where("NOT "+withdrawnQuery).
		Where("NOT EXISTS (SELECT 1 FROM ai_policy_versions n WHERE n.policy_id=v.policy_id AND n.version>v.version AND n.valid_from<=?)", date)
	for _, pair := range [][2]string{{"jurisdiction", scope.Jurisdiction}, {"program", scope.Program}, {"topic", scope.Topic}, {"subject_type", scope.SubjectType}, {"event_type", scope.EventType}} {
		if pair[1] != "" {
			db = db.Where("v."+pair[0]+"=?", pair[1])
		} else if pair[0] != "event_type" {
			db = db.Where("INSTR(?, v."+pair[0]+") > 0", text)
		}
	}
	var versions []model.PolicyVersion
	err := db.Order("v.policy_id ASC").Limit(5).Find(&versions).Error
	return versions, err
}

// Compare the half-open interval against other policy keys, not the prior
// release of this same key. A replaced interval ends at its successor's start.
func (r *PolicyRepo) Conflicts(id uint64, d policy.Rule) ([]string, error) {
	var keys []string
	q := r.db.Table("ai_policy_versions v").Joins("JOIN ai_policies p ON p.id=v.policy_id").
		Where("v.policy_id<>? AND v.jurisdiction=? AND v.program=? AND v.topic=? AND v.subject_type=? AND v.event_type=?", id, d.Jurisdiction, d.Program, d.Topic, d.SubjectType, d.EventType).
		Where("v.valid_until='' OR v.valid_until>?", d.ValidFrom).
		Where("NOT "+withdrawnQuery).
		Where("NOT EXISTS (SELECT 1 FROM ai_policy_versions n WHERE n.policy_id=v.policy_id AND n.version>v.version AND n.valid_from<=GREATEST(v.valid_from,?))", d.ValidFrom)
	if d.ValidUntil != "" {
		q = q.Where("v.valid_from<?", d.ValidUntil)
	}
	err := q.Distinct("p.policy_key").Order("p.policy_key ASC").Limit(5).Pluck("p.policy_key", &keys).Error
	return keys, err
}
