//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  首页配置仓储测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"encoding/json"
	"errors"
	"slices"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/site"
)

// HomeVersions 提供与空关联数据对应的稳定版本，不访问包级事务连接。
type HomeVersions struct{}

// SiteConfigVersion 禁止额外读取网站版本。
func (HomeVersions) SiteConfigVersion() (repository.PublicVersion, error) {
	panic("配置读写不应查询网站版本")
}

// PublishedProjectsVersion 返回模拟的项目版本。
func (HomeVersions) PublishedProjectsVersion() (repository.PublicVersion, error) {
	return repository.PublicVersion{}, nil
}

// FeaturedCasesVersion 返回模拟的案例版本。
func (HomeVersions) FeaturedCasesVersion([]uint64) (repository.PublicVersion, error) {
	return repository.PublicVersion{}, nil
}

// FeaturedTestimonialsVersion 返回模拟的评价版本。
func (HomeVersions) FeaturedTestimonialsVersion([]uint64) (repository.PublicVersion, error) {
	return repository.PublicVersion{}, nil
}

// HomeConfigRepo 模拟首页配置仓储，供多个模块的关联行为测试使用。
type HomeConfigRepo struct {
	// Configs 保存配置的原始内容。
	Configs map[string]json.RawMessage
	// UpdateCalls 记录每个区块的写入次数。
	UpdateCalls int
	// ReadErr 模拟读取整批首页配置失败。
	ReadErr error
}

// FindHomeSections 只返回已保存的指定区块，按键名排序。
func (m *HomeConfigRepo) FindHomeSections(keys []string) ([]model.HomeConfig, error) {
	if m.ReadErr != nil {
		return nil, m.ReadErr
	}
	var rows []model.HomeConfig
	slices.Sort(keys)
	for _, key := range keys {
		if value, ok := m.Configs[key]; ok {
			rows = append(rows, model.HomeConfig{
				ConfigKey:   key,
				ConfigValue: value,
			})
		}
	}
	return rows, nil
}

// FindAll 模拟按筛选项读取列表。
func (m *HomeConfigRepo) FindAll() ([]model.HomeConfig, error) {
	return nil, nil
}

// FindAllConfigValues 模拟读取全部配置值。
func (m *HomeConfigRepo) FindAllConfigValues() ([]json.RawMessage, error) {
	return nil, nil
}

// SaveHomeSections 模拟批量保存区块并统计更新次数。
func (m *HomeConfigRepo) SaveHomeSections(sections map[string]json.RawMessage) error {
	for key, value := range sections {
		m.Configs[key] = value
		m.UpdateCalls++
	}
	return nil
}

// RepairHomeSections 模拟原始快照条件更新，任一区块已变则不写入。
func (m *HomeConfigRepo) RepairHomeSections(previous []model.HomeConfig, updates map[string]json.RawMessage) error {
	for _, row := range previous {
		if _, ok := updates[row.ConfigKey]; ok && !slices.Equal(m.Configs[row.ConfigKey], row.ConfigValue) {
			return errors.New("首页区块已变化")
		}
	}
	return m.SaveHomeSections(updates)
}

// SiteSettings 使用测试中的站点快照模拟已迁移的单例。
func (m *HomeConfigRepo) SiteSettings() (*model.SiteSettings, error) {
	row := &model.SiteSettings{
		ID:          1,
		ConfigValue: m.Configs["site"],
	}
	if row.ConfigValue != nil {
		var cfg site.Config
		if err := json.Unmarshal(row.ConfigValue, &cfg); err != nil {
			return nil, err
		}
		row.Revision = cfg.Revision
	}
	return row, nil
}

// ReplaceSite 模拟原子替换，旧版本不得覆盖新写入。
func (m *HomeConfigRepo) ReplaceSite(previous *model.SiteSettings, value json.RawMessage, _ model.OperationLog) (bool, error) {
	if !slices.Equal(previous.ConfigValue, m.Configs["site"]) {
		return false, nil
	}
	m.Configs["site"] = slices.Clone(value)
	return true, nil
}
