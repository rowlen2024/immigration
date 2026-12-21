package repository

import (
	"database/sql"
	"errors"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/model"
)

// ReplacePolicies 仅供一次性命令使用。串行化事务还会锁定审核人的有效权限，
// 避免清库与撤权、发布、来源复核、文章采用交叉执行。
func (r *PolicyRepo) ReplacePolicies(reviewer uint64, install func(*PolicyRepo) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var ids []uint64
		if err := tx.Model(&model.Policy{}).Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"}).
			Order("id").Pluck("id", &ids).Error; err != nil {
			return err
		}
		var prior int64
		if err := tx.Model(&model.PolicyEvent{}).Where("action = ?", "rebuild").Count(&prior).Error; err != nil {
			return err
		}
		if prior != 0 {
			return errors.New("已重建过政策知识库，禁止覆盖重建后的记录")
		}
		repos := newRepository(tx)
		active, err := repos.AI.ActiveUser(reviewer)
		if err != nil {
			return err
		}
		permissions, err := repos.RBAC.FindEffectivePermissionCodes(reviewer)
		if err != nil {
			return err
		}
		if !active || !slices.Contains(permissions, "ai:policy") || !slices.Contains(permissions, "ai:policy-publish") || !slices.Contains(permissions, "ai:manage") {
			return errors.New("审核人及其角色须有效并具有政策维护、发布和 AI 管理权限")
		}

		tables := []string{"ai_policy_maintenance", "ai_policy_intakes", "ai_policy_research", "ai_policy_source_links", "ai_policy_verifications",
			"ai_policy_source_checks", "ai_policy_sources", "ai_policy_events", "ai_policy_versions", "ai_policies"}
		var count int64
		if err := tx.Table("information_schema.tables").
			Where("table_schema = DATABASE() AND table_name IN ? AND engine='InnoDB'", append(tables, "page_policy_refs")).
			Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(tables)+1) {
			return errors.New("政策表缺失或不支持事务，请先核对数据库迁移")
		}

		// 每个曾使用政策的页面只保留一个待核标记。不更改文章、未跟踪文章
		// 或已完整审核且无政策断言的标记。旧引用里的正文、范围、摘要一并清除。
		if err := tx.Exec(`INSERT INTO page_policy_refs
            (page_id,policy_id,version,scope,quote,saved_digest,stale)
            SELECT DISTINCT page_id,0,0,JSON_OBJECT(),'','',TRUE
            FROM page_policy_refs WHERE policy_id<>0 OR version<>0`).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM page_policy_refs WHERE policy_id<>0 OR version<>0").Error; err != nil {
			return err
		}
		// 禁用 TRUNCATE 和重置自增值的 DDL，以免隐式提交、旧凭证命中新 ID。
		for _, table := range tables {
			if err := tx.Exec("DELETE FROM " + table).Error; err != nil {
				return err
			}
		}
		return install(repos.Policies)
	}, &sql.TxOptions{Isolation: sql.LevelSerializable})
}
