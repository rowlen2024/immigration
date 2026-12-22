package repository

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"mygo-immigration/backend/internal/model"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type HomeConfigRepo struct {
	db *gorm.DB
}

// 同秒保存也必须使官网重新取数。旧站点记录没有 revision，仍以 0 计算。
func (r *PublicVersionRepo) SiteConfigVersion() (PublicVersion, error) {
	return r.VersionFromQuery(`SELECT updated_at,
		1 + COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(config_value, '$.revision')) AS UNSIGNED), 0) AS count
		FROM home_configs WHERE config_key = 'site'`)
}

// 只有读取时不存在的记录才允许插入。并发首写由唯一索引裁决。
func (r *HomeConfigRepo) ReplaceSite(previous *model.HomeConfig, value json.RawMessage) (bool, error) {
	if previous == nil {
		err := r.db.Create(&model.HomeConfig{ConfigKey: "site", ConfigValue: value}).Error
		var dbErr *mysql.MySQLError
		if errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &dbErr) && dbErr.Number == 1062) {
			return false, nil
		}
		return err == nil, err
	}
	res := r.db.Model(&model.HomeConfig{}).
		Where("id = ? AND config_key = 'site' AND config_value = CAST(? AS JSON)", previous.ID, string(previous.ConfigValue)).
		Update("config_value", value)
	return res.RowsAffected == 1, res.Error
}

func (r *PublicVersionRepo) FeaturedCasesVersion(ids []uint64) (PublicVersion, error) {
	return r.publicAssociationVersion("cases", " AND c.id IN ?", ids)
}

func (r *PublicVersionRepo) FeaturedTestimonialsVersion(ids []uint64) (PublicVersion, error) {
	return r.publicAssociationVersion("testimonials", " AND c.id IN ?", ids)
}

func (r *HomeConfigRepo) FindByKey(key string) (*model.HomeConfig, error) {
	var cfg model.HomeConfig
	err := r.db.Select("id", "config_key", "config_value").Where("config_key = ?", key).First(&cfg).Error
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (r *HomeConfigRepo) FindAll() ([]model.HomeConfig, error) {
	var configs []model.HomeConfig
	err := r.db.Find(&configs).Error
	if err != nil {
		return nil, err
	}
	return configs, nil
}

func (r *HomeConfigRepo) Create(cfg *model.HomeConfig) error {
	return r.db.Create(cfg).Error
}

func (r *HomeConfigRepo) Update(cfg *model.HomeConfig) error {
	return r.db.Omit("created_at").Save(cfg).Error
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

// FindAllConfigValues returns all config_value JSON from home_configs table.
func (r *HomeConfigRepo) FindAllConfigValues() ([]json.RawMessage, error) {
	var values []json.RawMessage
	err := r.db.Model(&model.HomeConfig{}).Pluck("config_value", &values).Error
	return values, err
}
