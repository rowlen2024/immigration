package service

import (
	"context"
	"encoding/json"
	"fmt"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/site"
)

// siteService 将网站读取和保存方法保留在原有 HomeConfigService 入口。
type siteService = site.Service

// SiteConfig 保留处理器和迁移测试使用的完整网站配置类型。
type SiteConfig = site.Config

// SitePatch 保留处理器的授权更新类型。
type SitePatch = site.Patch

var (
	// ErrSiteConflict 供处理器识别并发更新冲突。
	ErrSiteConflict = site.ErrConflict
	// ErrSiteForbidden 供处理器识别未授权的字段修改。
	ErrSiteForbidden = site.ErrForbidden
	// ErrSiteFields 表示网站字段或类型不符合契约。
	ErrSiteFields = site.ErrFields
)

// DefaultSiteConfig 沿用未保存网站设置的结构性默认值。
func DefaultSiteConfig() *SiteConfig {
	return site.DefaultConfig()
}

// ParseSitePatch 沿用后台字段授权与解码入口。
func ParseSitePatch(fields map[string]json.RawMessage, permissions []string) (*SitePatch, error) {
	return site.ParsePatch(fields, permissions)
}

// CheckSettings 在迁移和启动时沿用运行期读取逻辑，只检查配置，不启动网络请求或定时作业。
func CheckSettings(ctx context.Context, repos *repository.Repository) error {
	if _, err := loadPolicySettings(repos.Policies.ForRequest(ctx), false); err != nil {
		return fmt.Errorf("核对政策监测设置失败: %w", err)
	}
	return site.Check(repos.HomeConfig)
}
