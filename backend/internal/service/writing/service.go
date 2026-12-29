//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 服务依赖与采用事务边界
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

// Pages 只允许通过页面服务执行原有的创建和更新校验。
type Pages interface {
	// Create 创建页面。
	Create(*dto.CreatePageRequest) (*model.Page, error)
	// Update 按已验证的底稿版本更新页面。
	Update(uint64, dto.UpdatePageRequest) (*model.Page, error)
}

// SaveTx 的所有操作必须共用一个数据库事务。
type SaveTx struct {
	// LockPage 读取并锁定待覆盖的页面。
	LockPage func(uint64) (model.Page, error)
	// Pages 复用同一事务中的页面服务。
	Pages Pages
}

// Models 只向 SEO 任务提供生效配置、技能和带计量的调用。
type Models struct {
	// Settings 获取本次请求使用的运行配置。
	Settings func(context.Context) (model.AISettings, error)
	// Skills 按场景实际使用的键读取已发布技能。
	Skills func(context.Context, []string) (map[string]model.AISkillVersion, error)
	// Generate 创建 SEO 建议。
	Generate func(context.Context, ai.Run) (seo.Result, error)
	// RetryAt 查询账号下一次可调用的时间。
	RetryAt func(uint64) time.Time
}

// Dependencies 由应用组装层按用途提供请求级能力。
type Dependencies struct {
	// Models 提供生成建议所需的网关和计量。
	Models Models
	// ActiveUser 检查账号状态。
	ActiveUser func(context.Context, uint64) bool
	// Permissions 查询当前账号的有效权限。
	Permissions func(uint64) ([]string, error)
	// Page 读取编辑底稿，不持有保存事务的锁。
	Page func(context.Context, uint64) (model.Page, error)
	// Category 重新生成类目材料以核对预览版本。
	Category func(context.Context, uint64, uint64) (ai.CategoryPreview, error)
	// Transaction 在原子事务内锁定、复核并保存页面。
	Transaction func(context.Context, func(SaveTx) error) error
	// AdoptionTime 提供采用凭证签发和校验所用的时间。
	AdoptionTime func() time.Time
}

// Service 持有 SEO 任务及其依赖。
type Service struct {
	// deps 按调用用途隔离外部服务。
	deps Dependencies
	// tasks 独立保存各账号的任务、调用状态和采用凭证。
	tasks taskStore
}

// New 按应用注入的请求级能力创建独立任务服务。
func New(deps Dependencies) *Service {
	return &Service{deps: deps}
}
