package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type HomeConfigRepo struct {
	db *gorm.DB
}

// SiteConfigVersion 保留同秒连续保存的区分度，未保存时沿用原空版本。
func (r *PublicVersionRepo) SiteConfigVersion() (PublicVersion, error) {
	return r.VersionFromQuery("SELECT updated_at, 1 + revision AS count FROM site_settings WHERE id = 1 AND config_value IS NOT NULL")
}

// SiteSettings 读取迁移时创建的单例，丢行不能当作从未配置。
func (r *HomeConfigRepo) SiteSettings() (*model.SiteSettings, error) {
	var row model.SiteSettings
	if err := r.db.Select("id", "config_value", "revision", "updated_at").Take(&row, 1).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ReplaceSite 以旧版本和原始 JSON 为条件，确保过期请求或外部变更不会被覆盖。
func (r *HomeConfigRepo) ReplaceSite(previous *model.SiteSettings, value json.RawMessage, audit model.OperationLog) (bool, error) {
	var saved bool
	// JSON 参数按完整字符串绑定，避免 GORM 将 RawMessage 展开为逐字节的占位符。
	snapshot := sql.NullString{
		String: string(previous.ConfigValue),
		Valid:  previous.ConfigValue != nil,
	}
	// SQL 包含邮箱和脚本原文，只允许操作日志记录变更字段名。
	db := r.db.Session(&gorm.Session{Logger: logger.Discard})
	err := db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.SiteSettings{}).
			Where("id = 1 AND revision = ? AND config_value <=> CAST(? AS JSON)", previous.Revision, snapshot).
			Updates(map[string]any{
				"config_value": value,
				"revision":     previous.Revision + 1,
				// 兼容仅执行 SQL 迁移且时间精度为秒的旧表，连续写入由版本区分。
				"updated_at": tx.NowFunc().Truncate(time.Second),
			})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		saved = true
		return tx.Create(&audit).Error
	})
	return saved && err == nil, err
}

func (r *PublicVersionRepo) FeaturedCasesVersion(ids []uint64) (PublicVersion, error) {
	return r.publicAssociationVersion("cases", " AND c.id IN ?", ids)
}

func (r *PublicVersionRepo) FeaturedTestimonialsVersion(ids []uint64) (PublicVersion, error) {
	return r.publicAssociationVersion("testimonials", " AND c.id IN ?", ids)
}

// FindHomeSections 同一条查询读取全部区块，避免跨越一次批量保存拼出新旧混合的表单。
func (r *HomeConfigRepo) FindHomeSections(keys []string) ([]model.HomeConfig, error) {
	var rows []model.HomeConfig
	err := r.db.Select("config_key", "config_value", "updated_at").
		Where("config_key IN ?", keys).Order("config_key").Find(&rows).Error
	return rows, err
}

// FindAll 为图片扫描返回当前配置，排除仅供回退的旧记录。
func (r *HomeConfigRepo) FindAll() ([]model.HomeConfig, error) {
	var configs []model.HomeConfig
	if err := r.db.Select("config_key", "config_value").
		Where("config_key NOT IN ?", []string{"site", "ai_policy_settings"}).Find(&configs).Error; err != nil {
		return nil, err
	}
	site, err := r.SiteSettings()
	if err != nil {
		return nil, err
	}
	if site.ConfigValue != nil {
		configs = append(configs, model.HomeConfig{
			ConfigKey:   "site",
			ConfigValue: site.ConfigValue,
		})
	}
	return configs, nil
}

// 依固定顺序取得行锁，避免交叉保存多个区块时反向加锁。唯一键同时处理首次创建竞争。
func (r *HomeConfigRepo) SaveHomeSections(sections map[string]json.RawMessage) error {
	keys := slices.Sorted(maps.Keys(sections))
	return r.db.Transaction(func(tx *gorm.DB) error {
		for _, key := range keys {
			row := model.HomeConfig{ConfigKey: key, ConfigValue: sections[key]}
			if err := tx.Clauses(clause.OnConflict{
				DoUpdates: clause.AssignmentColumns([]string{"config_value", "updated_at"}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// RepairHomeSections 按原查询的键名顺序更新失效引用。期间有编辑保存新区块时回滚全部修复。
func (r *HomeConfigRepo) RepairHomeSections(previous []model.HomeConfig, updates map[string]json.RawMessage) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		for _, row := range previous {
			value, ok := updates[row.ConfigKey]
			if !ok {
				continue
			}
			result := tx.Model(&model.HomeConfig{}).
				Where("config_key = ? AND config_value = CAST(? AS JSON)", row.ConfigKey, string(row.ConfigValue)).
				Update("config_value", string(value))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return errors.New("精选区块已变化，请重新读取首页配置")
			}
		}
		return nil
	})
}

// FindAllConfigValues 让媒体清理与图片变体生成使用相同的引用集合。
func (r *HomeConfigRepo) FindAllConfigValues() ([]json.RawMessage, error) {
	configs, err := r.FindAll()
	if err != nil {
		return nil, err
	}
	values := make([]json.RawMessage, len(configs))
	for i, cfg := range configs {
		values[i] = cfg.ConfigValue
	}
	return values, nil
}
