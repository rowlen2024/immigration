//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  网站设置的公开投影、持久化快照和修订冲突处理
//
//  Date: 2026-12-22
//  Author: mixlinker

package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/publicversion"
)

// Repository 限定网站服务可使用的单例读取和原子更新操作。
type Repository interface {
	// SiteSettings 读取当前网站快照及修订号。
	SiteSettings() (*model.SiteSettings, error)
	// ReplaceSite 比对原始快照，同一事务写入新值和审计，快照过期时返回 false。
	ReplaceSite(previous *model.SiteSettings, value json.RawMessage, audit model.OperationLog) (bool, error)
}

// VersionReader 读取网站设置单例对应的公开版本。
type VersionReader interface {
	// SiteConfigVersion 按修订号区分同一秒的多次更新。
	SiteConfigVersion() (repository.PublicVersion, error)
}

// Service 负责网站配置，不持有首页区块、政策设置或邮件发送依赖。
type Service struct {
	// repo 提供网站设置单例的读写操作。
	repo Repository
	// versions 提供公开设置版本，供客户端检查刷新。
	versions VersionReader
}

// New 使用网站设置仓储构造独立的读写服务。
func New(repo Repository, versions VersionReader) *Service {
	return &Service{
		repo:     repo,
		versions: versions,
	}
}

// RegisterPublicVersions 将网站设置与首页区块的刷新入口分开登记。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:site-config", func(string) (repository.PublicVersion, error) {
		return s.versions.SiteConfigVersion()
	})
}

// ErrConflict 表示读取的修订号或提交时比较的数据库快照已过期。
var ErrConflict = errors.New("网站设置已被其他人修改，请核对最新版本")

// Config 复用公开字段，后台读写和已有 JSON 仍使用同一层级。
type Config struct {
	// PublicSiteConfig 包含官网允许读取的配置字段。
	dto.PublicSiteConfig
	// Revision 用于比较后台编辑时的快照版本。
	Revision uint64 `json:"revision"`
	// NotificationEmail 是独立于客服邮箱的运营通知地址，留空时不发送邮件。
	NotificationEmail string `json:"notification_email" binding:"omitempty,email"`
}

// DefaultConfig 只提供站点名和版权格式，运营文案由后台填写。
func DefaultConfig() *Config {
	return &Config{
		PublicSiteConfig: dto.PublicSiteConfig{
			SiteName:      "北极星移民",
			CopyrightText: "© {year} {site_name}. All rights reserved.",
		},
	}
}

// GetPublicSiteConfig 从同一行生成公开字段和刷新版本，不在公开 JSON 中返回修订号或通知邮箱。
func (s *Service) GetPublicSiteConfig() (*dto.PublicSiteConfig, string, error) {
	settings, row, err := s.readSite()
	if err != nil {
		return nil, "", err
	}
	// 与 SiteConfigVersion 的未配置状态及首次写入计数保持一致。
	var version repository.PublicVersion
	if row.ConfigValue != nil {
		version.UpdatedAt = row.UpdatedAt
		version.Count = 1 + int64(row.Revision)
	}
	return &settings.PublicSiteConfig, version.String(), nil
}

// GetSiteConfig 读取完整快照，供后台投影、设置维护和通知使用。
func (s *Service) GetSiteConfig() (*Config, error) {
	settings, _, err := s.readSite()
	return settings, err
}

// Check 在启动和迁移时读取网站快照，保留读取故障与内容损坏的错误区分。
func Check(repo Repository) error {
	row, err := repo.SiteSettings()
	if err != nil {
		return fmt.Errorf("读取网站设置失败: %w", err)
	}
	_, err = parseSiteSettings(row)
	return err
}

// readSite 对照持久化修订号。只有迁移明确标记的未保存状态才使用默认值。
func (s *Service) readSite() (*Config, *model.SiteSettings, error) {
	row, err := s.repo.SiteSettings()
	if err != nil {
		return nil, nil, err
	}
	cfg, err := parseSiteSettings(row)
	return cfg, row, err
}

// parseSiteSettings 区分未保存、旧版无修订号、损坏记录与已保存配置。
func parseSiteSettings(row *model.SiteSettings) (*Config, error) {
	if row.ConfigValue == nil && row.Revision == 0 {
		return DefaultConfig(), nil
	}
	var stored *struct {
		// Config 是兼容旧站点记录的完整字段。
		Config
		// Revision 保留原始值，区分旧记录缺少版本与损坏的显式 null。
		Revision json.RawMessage `json:"revision"`
	}
	if err := json.Unmarshal(row.ConfigValue, &stored); err != nil {
		return nil, fmt.Errorf("解析网站设置失败: %w", err)
	}
	if stored == nil {
		return nil, errors.New("网站设置无效")
	}
	if raw := stored.Revision; raw != nil {
		var rev *uint64
		if json.Unmarshal(raw, &rev) != nil || rev == nil || *rev >= 1<<53 {
			return nil, errors.New("网站设置版本无效")
		}
		stored.Config.Revision = *rev
	}
	if stored.Config.Revision != row.Revision {
		return nil, errors.New("网站设置与修订号不一致")
	}
	return &stored.Config, nil
}

// UpdateSiteConfig 保存携带完整快照和修订号的网站设置。
func (s *Service) UpdateSiteConfig(input *Config, actor uint64) error {
	current, row, err := s.readSite()
	if err != nil {
		return err
	}
	return s.saveSiteConfig(input, current, row, actor)
}

// saveSiteConfig 让完整保存和分权合并共用版本校验、条件更新及审计事务。
func (s *Service) saveSiteConfig(input, current *Config, row *model.SiteSettings, actor uint64) error {
	if current.Revision != input.Revision {
		return ErrConflict
	}
	next := struct {
		// Config 保存合并后的全部设置。
		Config
		// UpdatedBy 保留最后一次成功修改的后台账号。
		UpdatedBy uint64 `json:"updated_by"`
	}{
		Config:    *input,
		UpdatedBy: actor,
	}
	next.Revision++
	if next.Revision >= 1<<53 {
		return errors.New("网站设置版本超出安全整数范围")
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	// 只记录实际变化的字段名，绝不把脚本、联系方式或通知收件地址写入日志。
	details, err := json.Marshal(map[string]any{
		"revision": next.Revision,
		"fields":   changedSiteFields(current, input),
	})
	if err != nil {
		return err
	}
	ok, err := s.repo.ReplaceSite(row, raw, model.OperationLog{
		OperatorID: &actor,
		Target:     "site_settings",
		TargetID:   &row.ID,
		Action:     "update",
		Details:    details,
	})
	if err != nil {
		return err
	}
	if !ok {
		return ErrConflict
	}
	input.Revision = next.Revision
	return nil
}

// changedSiteFields 沿用授权分组的 JSON 名称，确保审计不会包含原始值。
func changedSiteFields(before, after *Config) []string {
	previous := before.siteFields()
	changed := make([]string, 0)
	for module, fields := range after.siteFields() {
		for name, value := range fields {
			if !reflect.DeepEqual(previous[module][name], value) {
				changed = append(changed, name)
			}
		}
	}
	slices.Sort(changed)
	return changed
}

// NotificationEmail 仅向咨询通知器交付收件地址。
func (s *Service) NotificationEmail() (string, error) {
	cfg, err := s.GetSiteConfig()
	if err != nil {
		return "", err
	}
	return cfg.NotificationEmail, nil
}
