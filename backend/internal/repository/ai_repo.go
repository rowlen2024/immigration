package repository

import (
	"context"

	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type AIRepo struct{ db *gorm.DB }

// The application's default SQL logger interpolates parameters. Keep AI data
// (including drafts and encrypted credentials) out of SQL logs, even on errors.
func (r *AIRepo) ForRequest(ctx context.Context) *AIRepo {
	return &AIRepo{db: r.db.Session(&gorm.Session{Context: ctx, Logger: logger.Discard})}
}

func (r *AIRepo) Tx(fn func(*AIRepo) error) error {
	return r.db.Transaction(func(db *gorm.DB) error { return fn(&AIRepo{db: db}) })
}

func (r *AIRepo) ActiveUser(id uint64) (bool, error) {
	var n int64
	err := r.db.Table("users u").Joins("JOIN roles r ON u.role = r.code").
		Where("u.id = ? AND u.status = 1 AND r.status = 1", id).Count(&n).Error
	return n == 1, err
}

func (r *AIRepo) query(lock bool) *gorm.DB {
	if lock {
		return r.db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return r.db
}

func (r *AIRepo) Settings(lock bool) (model.AISettings, error) {
	var m model.AISettings
	err := r.query(lock).First(&m, 1).Error
	return m, err
}

func (r *AIRepo) UpdateSettings(m *model.AISettings) error {
	return r.db.Model(m).Select("*").Updates(m).Error
}

// InvalidateModelWork 与连接变更在同一事务内执行。旧连接的 SEO 测试凭证失效，
// 已领取的纠错任务失去租约，避免把同一篇文章继续发往新渠道。
func (r *AIRepo) InvalidateModelWork() error {
	if err := r.db.Model(&model.AISkill{}).Where("tests IS NOT NULL").UpdateColumn("tests", nil).Error; err != nil {
		return err
	}
	return r.db.Model(&model.CorrectionTask{}).Where("status IN ('queued','running')").Updates(map[string]any{
		"status": "expired", "stage": "模型设置已更新", "error": "请重新发起纠错。",
		"checkpoint": nil, "owner": "", "lease_until": 0,
	}).Error
}

// Insert the counter lazily. The conditional increment cannot cross the daily cap
// even if several requests arrive for the same account at midnight.
func (r *AIRepo) Reserve(user uint64, day string, limit int) (bool, error) {
	if err := r.db.Exec("INSERT INTO ai_daily_usage (user_id, usage_date) VALUES (?, ?) ON DUPLICATE KEY UPDATE calls = calls", user, day).Error; err != nil {
		return false, err
	}
	result := r.db.Exec("UPDATE ai_daily_usage SET calls = calls + 1 WHERE user_id = ? AND usage_date = ? AND calls < ?", user, day, limit)
	return result.RowsAffected == 1, result.Error
}

// SkillSummary 仅投影技能列表需要的版本和编辑信息。
type SkillSummary struct {
	// AISkill 只填充摘要列，不读取规则和测试凭证。
	model.AISkill
	// HasDraft 由数据库判断是否存在团队草稿。
	HasDraft bool
}

// SkillSummaries 不加载草稿正文，避免某一项损坏导致整张列表无法打开。
func (r *AIRepo) SkillSummaries(keys []string) ([]SkillSummary, error) {
	var rows []SkillSummary
	err := r.db.Model(&model.AISkill{}).
		Select("skill_key,active_version,draft_revision,draft IS NOT NULL AS has_draft,updated_by,updated_at").
		Where("skill_key IN ?", keys).Scan(&rows).Error
	return rows, err
}

func (r *AIRepo) Skills(lock bool, keys []string) ([]model.AISkill, error) {
	var rows []model.AISkill
	err := r.query(lock).Where("skill_key IN ?", keys).Order("skill_key").Find(&rows).Error
	return rows, err
}

func (r *AIRepo) UpdateSkill(m *model.AISkill) error {
	return r.db.Model(m).Select("*").Updates(m).Error
}

func (r *AIRepo) CreateVersion(m *model.AISkillVersion) error {
	return r.db.Create(m).Error
}

func (r *AIRepo) Version(key string, version uint64) (model.AISkillVersion, error) {
	var row model.AISkillVersion
	err := r.db.Where("skill_key = ? AND version = ?", key, version).Take(&row).Error
	return row, err
}

// Read a consistent snapshot in one statement, without drafts or test receipts.
func (r *AIRepo) ActiveSkillRules(keys []string) ([]model.AISkillVersion, error) {
	var rows []model.AISkillVersion
	err := r.db.Table("ai_skill_versions v").Select("v.skill_key, v.version, v.rules, v.legacy_instructions").
		Joins("JOIN ai_skills s ON s.skill_key = v.skill_key AND s.active_version = v.version").
		Where("v.skill_key IN ?", keys).Find(&rows).Error
	return rows, err
}

func (r *AIRepo) Versions(key string, page, perPage int) ([]model.AISkillVersion, int64, error) {
	rows := []model.AISkillVersion{}
	var count int64
	q := r.db.Model(&model.AISkillVersion{}).Where("skill_key = ?", key)
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	err := q.Omit("rules", "legacy_instructions").Order("version DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error
	return rows, count, err
}
