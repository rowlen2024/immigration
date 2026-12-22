package repository

import (
	"encoding/json"
	"errors"

	"mygo-immigration/backend/internal/dto"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// policySettingsTable 是政策监测的独立单站点配置表。
const policySettingsTable = "ai_policy_settings"

type PolicySettings struct {
	dto.PolicySettings
	UpdatedBy uint64 `json:"updated_by"`
}

func (r *AIRepo) AutomationPolicies() *PolicyRepo { return &PolicyRepo{db: r.db} }

// PolicySettings 读取监测快照，只有迁移创建的未保存状态才允许使用环境初值。
func (r *PolicyRepo) PolicySettings(lock bool) (PolicySettings, error) {
	var item struct {
		// Revision 是数据库用于并发更新的修订号。
		Revision uint64
		// ConfigValue 保留完整快照，包含操作人和旧程序所需的修订号。
		ConfigValue json.RawMessage
	}
	db := r.db.Table(policySettingsTable).Select("revision", "config_value").Where("id = 1")
	if lock {
		db = db.Clauses(clause.Locking{Strength: "SHARE"})
	}
	err := db.Take(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return PolicySettings{}, errors.New("政策监测配置行缺失")
	}
	if err != nil {
		return PolicySettings{}, err
	}
	if item.Revision == 0 && item.ConfigValue == nil {
		return PolicySettings{}, nil
	}
	// 迁移保留原始数据，读取时区分损坏的缺项、null 与明确关闭、清空。
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(item.ConfigValue, &fields); err != nil {
		return PolicySettings{}, err
	}
	for _, key := range []string{"monitor_enabled", "auto_review", "model_daily_limit", "embed_model"} {
		if value := fields[key]; value == nil || string(value) == "null" {
			return PolicySettings{}, errors.New("政策监测配置数据不完整")
		}
	}
	var row PolicySettings
	if err := json.Unmarshal(item.ConfigValue, &row); err != nil {
		return PolicySettings{}, err
	}
	if row.Revision == 0 || row.Revision != item.Revision || row.SourceURLs == nil || row.SourcePrefixes == nil {
		return PolicySettings{}, errors.New("政策监测配置数据不完整")
	}
	return row, nil
}

// SavePolicySettings 首次和后续保存均按旧修订号原子替换快照，不重建丢失的配置行。
func (r *PolicyRepo) SavePolicySettings(row *PolicySettings) (bool, error) {
	data, err := json.Marshal(row)
	if err != nil {
		return false, err
	}
	result := r.db.Table(policySettingsTable).
		Where("id = 1 AND revision = ?", row.Revision-1).
		Updates(map[string]any{
			"config_value": string(data),
			"revision":     row.Revision,
			// 新写入时间兼容仅执行过旧版建表 SQL 的秒级时间列，同秒保存以修订号区分。
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		})
	return result.RowsAffected == 1, result.Error
}
