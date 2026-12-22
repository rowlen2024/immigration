package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

var ErrSiteConflict = errors.New("网站设置已被其他人修改，请核对最新版本")

// SiteConfig 复用公开字段，后台读写和已有 JSON 仍使用同一层级。
type SiteConfig struct {
	dto.PublicSiteConfig
	Revision uint64 `json:"revision"`
	// NotificationEmail 是独立于客服邮箱的运营通知地址，留空时不发送邮件。
	NotificationEmail string `json:"notification_email" binding:"omitempty,email"`
}

// DefaultSiteConfig returns sensible zero-value defaults.
//
// 注意：这里只放【结构性】默认值（站点名、版权声明格式），
// 不放任何业务文案（SEO 标题、描述、标语等）——
// 那些属于运营内容，由运营在后台「站点设置」里配置。
func DefaultSiteConfig() *SiteConfig {
	return &SiteConfig{PublicSiteConfig: dto.PublicSiteConfig{
		SiteName:      "北极星移民",
		CopyrightText: "© {year} {site_name}. All rights reserved.",
	}}
}

func (s *HomeConfigService) GetPublicSiteConfig() (*dto.PublicSiteConfig, error) {
	settings, err := s.GetSiteConfig()
	if err != nil {
		return nil, err
	}
	return &settings.PublicSiteConfig, nil
}

func (s *HomeConfigService) GetSiteConfig() (*SiteConfig, error) {
	settings, _, err := s.readSite()
	return settings, err
}

// CheckSettings 在迁移和启动时沿用运行期读取逻辑，只检查配置，不启动网络请求或定时作业。
func CheckSettings(ctx context.Context, repos *repository.Repository) error {
	if _, err := loadPolicySettings(repos.Policies.ForRequest(ctx), false); err != nil {
		return fmt.Errorf("核对政策监测设置失败: %w", err)
	}
	row, err := repos.HomeConfig.SiteSettings()
	if err != nil {
		return fmt.Errorf("读取网站设置失败: %w", err)
	}
	_, err = parseSiteSettings(row)
	return err
}

// readSite 对照持久化修订号。只有迁移明确标记的未保存状态才使用默认值。
func (s *HomeConfigService) readSite() (*SiteConfig, *model.SiteSettings, error) {
	row, err := s.repo.SiteSettings()
	if err != nil {
		return nil, nil, err
	}
	cfg, err := parseSiteSettings(row)
	return cfg, row, err
}

// parseSiteSettings 区分未保存、旧版无修订号、损坏记录与已保存配置。
func parseSiteSettings(row *model.SiteSettings) (*SiteConfig, error) {
	if row.ConfigValue == nil && row.Revision == 0 {
		return DefaultSiteConfig(), nil
	}
	var stored *struct {
		// SiteConfig 是兼容旧站点记录的完整字段。
		SiteConfig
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
		stored.SiteConfig.Revision = *rev
	}
	if stored.SiteConfig.Revision != row.Revision {
		return nil, errors.New("网站设置与修订号不一致")
	}
	return &stored.SiteConfig, nil
}

// UpdateSiteConfig 保存携带完整快照和修订号的网站设置。
func (s *HomeConfigService) UpdateSiteConfig(input *SiteConfig, actor uint64) error {
	current, row, err := s.readSite()
	if err != nil {
		return err
	}
	return s.saveSiteConfig(input, current, row, actor)
}

// saveSiteConfig 让完整保存和分权合并共用版本校验、条件更新及审计事务。
func (s *HomeConfigService) saveSiteConfig(input, current *SiteConfig, row *model.SiteSettings, actor uint64) error {
	if current.Revision != input.Revision {
		return ErrSiteConflict
	}
	next := struct {
		// SiteConfig 保存合并后的全部设置。
		SiteConfig
		// UpdatedBy 保留最后一次成功修改的后台账号。
		UpdatedBy uint64 `json:"updated_by"`
	}{
		SiteConfig: *input,
		UpdatedBy:  actor,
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
		return ErrSiteConflict
	}
	input.Revision = next.Revision
	return nil
}

// changedSiteFields 沿用授权分组的 JSON 名称，确保审计不会包含原始值。
func changedSiteFields(before, after *SiteConfig) []string {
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
func (s *HomeConfigService) NotificationEmail() (string, error) {
	cfg, err := s.GetSiteConfig()
	if err != nil {
		return "", err
	}
	return cfg.NotificationEmail, nil
}
