package service

import (
	"encoding/json"
	"errors"
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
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

// 旧 JSON 未包含 revision 时按 0 读取。只有确实没有记录时才能提供默认值。
func (s *HomeConfigService) readSite() (*SiteConfig, *model.HomeConfig, error) {
	row, err := s.repo.FindByKey("site")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultSiteConfig(), nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var stored *struct {
		SiteConfig
		Revision json.RawMessage `json:"revision"`
	}
	if err := json.Unmarshal(row.ConfigValue, &stored); err != nil {
		return nil, nil, fmt.Errorf("failed to parse site config: %w", err)
	}
	if stored == nil {
		return nil, nil, errors.New("invalid site config")
	}
	if raw := stored.Revision; raw != nil {
		var rev *uint64
		if json.Unmarshal(raw, &rev) != nil || rev == nil || *rev >= 1<<53 {
			return nil, nil, errors.New("invalid site revision")
		}
		stored.SiteConfig.Revision = *rev
	}
	return &stored.SiteConfig, row, nil
}

// 对照读到的版本，再由仓储原子比较整条快照，避免检查后又发生并发修改。
func (s *HomeConfigService) UpdateSiteConfig(input *SiteConfig, actor uint64) error {
	current, row, err := s.readSite()
	if err != nil {
		return err
	}
	if current.Revision != input.Revision {
		return ErrSiteConflict
	}
	next := struct {
		SiteConfig
		UpdatedBy uint64 `json:"updated_by"`
	}{*input, actor}
	next.Revision++
	if next.Revision >= 1<<53 {
		return errors.New("site revision exceeds safe integer range")
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	ok, err := s.repo.ReplaceSite(row, raw)
	if err != nil {
		return err
	}
	if !ok {
		return ErrSiteConflict
	}
	input.Revision = next.Revision
	return nil
}
