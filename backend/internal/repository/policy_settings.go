package repository

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

const PolicySettingsKey = "ai_policy_settings"

type PolicySettings struct {
	dto.PolicySettings
	UpdatedBy uint64 `json:"updated_by"`
}

func (r *AIRepo) AutomationPolicies() *PolicyRepo { return &PolicyRepo{db: r.db} }

// 仅未保存过的配置回退到环境变量。读取失败或损坏的配置不能重新启用旧授权。
func (r *PolicyRepo) PolicySettings(lock bool) (PolicySettings, error) {
	var item model.HomeConfig
	db := r.db
	if lock {
		db = db.Clauses(clause.Locking{Strength: "SHARE"})
	}
	err := db.Select("config_value").Where("config_key = ?", PolicySettingsKey).Take(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return PolicySettings{}, nil
	}
	if err != nil {
		return PolicySettings{}, err
	}
	// 通用首页配置也能写入此键，读取时区分缺项、null 与明确关闭、清空。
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
	if row.Revision == 0 || row.SourceURLs == nil || row.SourcePrefixes == nil {
		return PolicySettings{}, errors.New("政策监测配置数据不完整")
	}
	return row, nil
}

// 首次保存由 config_key 唯一索引裁决。之后按旧修订号原子替换整个 JSON。
func (r *PolicyRepo) SavePolicySettings(row *PolicySettings) (bool, error) {
	if row.Revision == 0 {
		return false, nil
	}
	if row.SourceURLs == nil {
		row.SourceURLs = []string{}
	}
	if row.SourcePrefixes == nil {
		row.SourcePrefixes = []string{}
	}
	data, err := json.Marshal(row)
	if err != nil {
		return false, err
	}
	if row.Revision == 1 {
		err := r.db.Create(&model.HomeConfig{ConfigKey: PolicySettingsKey, ConfigValue: data}).Error
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			return false, nil
		}
		return err == nil, err
	}
	result := r.db.Model(&model.HomeConfig{}).
		Where("config_key = ? AND config_value->>'$.revision' = ?", PolicySettingsKey, strconv.FormatUint(row.Revision-1, 10)).
		Update("config_value", string(data))
	return result.RowsAffected == 1, result.Error
}
