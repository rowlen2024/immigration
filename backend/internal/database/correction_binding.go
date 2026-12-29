package database

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mygo-immigration/backend/internal/aigateway"
)

// rebindCorrections 只在 000061 删除旧列前执行。每次只读取一个任务的密文，
// 原密钥缺失或认证失败时回滚，绝不生成新密钥、跳过损坏数据或记录正文。
func rebindCorrections(tx *gorm.DB) error {
	tx = tx.Session(&gorm.Session{Logger: logger.Discard})
	var present int
	if err := tx.Raw(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
		AND TABLE_NAME='ai_correction_tasks' AND COLUMN_NAME='settings_version'`).Scan(&present).Error; err != nil || present == 0 {
		return err
	}
	vault := aigateway.Vault{Directory: "ai-secrets"}
	var last uint64
	for {
		var row struct {
			ID, UserID, PageID, SettingsVersion uint64
			BaseRevision                        string
			Checkpoint, Body                    []byte
		}
		q := tx.Raw(`SELECT t.id,t.user_id,t.page_id,t.base_revision,t.settings_version,t.checkpoint,r.body
			FROM ai_correction_tasks t LEFT JOIN ai_correction_reports r ON r.task_id=t.id
			WHERE t.id>? AND (r.task_id IS NOT NULL OR t.checkpoint IS NOT NULL)
			ORDER BY t.id LIMIT 1 FOR UPDATE`, last).Scan(&row)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 {
			break
		}
		last = row.ID
		for _, item := range []struct {
			kind, update string
			data         []byte
		}{
			{"report", "UPDATE ai_correction_reports SET body=? WHERE task_id=?", row.Body},
			{"checkpoint", "UPDATE ai_correction_tasks SET checkpoint=? WHERE id=?", row.Checkpoint},
		} {
			if item.data == nil {
				continue
			}
			target := fmt.Sprintf("correction/%s/%d/%d/%d/%s", item.kind, row.UserID, row.PageID, row.ID, row.BaseRevision)
			plain, err := vault.Open(item.data, fmt.Sprintf("%s/%d", target, row.SettingsVersion))
			if err != nil {
				// MySQL 在 ALTER 前隐式提交。中断重试时已按新绑定加密的密文保持原样。
				if _, retry := vault.Open(item.data, target); retry == nil {
					continue
				}
				return fmt.Errorf("无法迁移纠错任务 %d 的 %s，请核对密钥卷及密文: %w", row.ID, item.kind, err)
			}
			sealed, err := vault.Seal(plain, target, false)
			if err != nil {
				return err
			}
			if err := tx.Exec(item.update, sealed, row.ID).Error; err != nil {
				return err
			}
		}
	}
	return tx.Exec("SET @correction_rebound_61 = DATABASE()").Error
}
