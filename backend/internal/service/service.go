// Package service 组装各业务服务及跨模块依赖。
package service

import (
	"context"
	"fmt"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/mailer"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai/assistant"
	"mygo-immigration/backend/internal/service/cases"
	"mygo-immigration/backend/internal/service/correction"
	"mygo-immigration/backend/internal/service/dashboard"
	"mygo-immigration/backend/internal/service/faq"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/identity"
	"mygo-immigration/backend/internal/service/lawyer"
	"mygo-immigration/backend/internal/service/lead"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/navigation"
	"mygo-immigration/backend/internal/service/operationlog"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/policy"
	"mygo-immigration/backend/internal/service/policy/extraction"
	"mygo-immigration/backend/internal/service/project"
	"mygo-immigration/backend/internal/service/publicversion"
	"mygo-immigration/backend/internal/service/search"
	"mygo-immigration/backend/internal/service/site"
	"mygo-immigration/backend/internal/service/sitemap"
	"mygo-immigration/backend/internal/service/testimonial"
	"mygo-immigration/backend/internal/service/workbenchseo"
	"mygo-immigration/backend/internal/service/writing"
)

// Service 提供应用各业务模块的统一访问入口。
type Service struct {
	// OperationLogs 负责后台操作记录、查询及过期清理。
	OperationLogs *operationlog.Service
	// Auth 负责账号认证。
	Auth *identity.AuthService
	// User 负责后台用户和权限覆盖。
	User *identity.UserService
	// RBAC 负责角色及有效权限。
	RBAC *identity.RBACService
	// Project 负责项目详情、列表和地区。
	Project *project.Service
	// ProjectCategory 负责项目类目。
	ProjectCategory *project.CategoryService
	// Requirement 负责项目申请条件。
	Requirement *project.RequirementService
	// CostItem 负责项目费用明细。
	CostItem *project.CostItemService
	// TimelinePhase 负责项目办理阶段。
	TimelinePhase *project.TimelinePhaseService
	// CompareConfig 负责项目对比配置。
	CompareConfig *project.CompareConfigService
	// Advantage 负责项目优势。
	Advantage *project.AdvantageService
	// HomeConfig 负责官网首页区块。
	HomeConfig *homepage.Service
	// Site 负责独立网站设置。
	Site *site.Service
	// Nav 负责站点导航。
	Nav *navigation.Service
	// Page 负责页面、文章及项目关联。
	Page *page.Service
	// Case 负责案例管理和展示。
	Case *cases.Service
	// Testimonial 负责客户评价。
	Testimonial *testimonial.Service
	// Lawyer 负责律师资料。
	Lawyer *lawyer.Service
	// FAQ 负责常见问答。
	FAQ *faq.Service
	// Media 负责媒体文件和引用清理。
	Media *media.Service
	// Lead 负责咨询及邮件通知。
	Lead *lead.Service
	// Search 负责公开内容检索。
	Search *search.Service
	// Dashboard 负责后台概览。
	Dashboard *dashboard.Service
	// Sitemap 负责站点地图资源。
	Sitemap *sitemap.Service
	// PublicVersion 负责公开数据版本。
	PublicVersion publicversion.Registry
	// AI 负责模型设置、技能和调用计量。
	AI *assistant.Service
	// Policies 负责政策管理、知识库及自动维护。
	Policies *policy.Service
	// PolicyDrafts 负责人工发起的政策草稿提取。
	PolicyDrafts *extraction.Service
	// Workbench 负责授权来源的 SEO 检查、筛选和定位。
	Workbench *workbenchseo.Service
	// Writing 负责 SEO 建议任务与采用保存。
	Writing *writing.Service
	// Corrections 核查已保存文章，按用户确认的建议写回，保留发布状态。
	Corrections *correction.Service
}

// New 按依赖顺序组装模块，首页和网站设置分别注入引用清理和邮件通知。
func New(repo *repository.Repository, cfg *config.Config) *Service {
	home := homepage.New(repo.HomeConfig, repo.Project, repo.Case, repo.Testimonial, repo.PublicVersion)
	settings := site.New(repo.HomeConfig, repo.PublicVersion)
	svc := &Service{
		OperationLogs:   operationlog.New(repo.OperationLogs),
		Auth:            identity.NewAuthService(repo.User, cfg),
		User:            identity.NewUserService(repo.User, repo.RBAC, repo.Tx),
		RBAC:            identity.NewRBACService(repo.RBAC, repo.User),
		Project:         project.New(project.NewDependencies(repo, home)),
		ProjectCategory: project.NewCategory(repo.ProjectCategory, repo.PublicVersion),
		Requirement:     project.NewRequirementService(repo.Requirement),
		CostItem:        project.NewCostItemService(repo.CostItem),
		TimelinePhase:   project.NewTimelinePhaseService(repo.TimelinePhase),
		CompareConfig:   project.NewCompareConfig(repo.CompareConfig),
		Advantage:       project.NewAdvantage(repo.ProjectAdvantage),
		HomeConfig:      home,
		Site:            settings,
		Nav:             navigation.New(repo.Nav, repo.Project, repo.Page, repo.ProjectCategory, repo.PublicVersion),
		Page:            page.New(repo.Page, repo.Nav, repo.PublicVersion),
		Case:            cases.New(repo.Case, home, repo.PublicVersion),
		Testimonial:     testimonial.New(repo.Testimonial, home, repo.PublicVersion),
		Lawyer:          lawyer.New(repo.Lawyer, repo.PublicVersion),
		FAQ:             faq.New(repo.FAQ, repo.PublicVersion),
		Media:           media.New(repo),
		Lead:            lead.New(repo.Lead, repo.Project, lead.NewEmailNotifier(settings, repo.Project, mailer.NewSMTPClient(cfg.SMTP))),
		Search:          search.New(repo.FAQ, repo.Page),
		Dashboard:       dashboard.New(repo.Project, repo.Page, repo.Lead, repo.Case),
		Sitemap:         sitemap.New(repo.Project, repo.Page, repo.Case),
		AI:              assistant.New(repo.AI, cfg),
		Policies:        policy.New(repo.Policies),
	}
	svc.PublicVersion = publicversion.New(
		svc.Project, svc.ProjectCategory, svc.FAQ, svc.Page, svc.Case,
		svc.Lawyer, svc.HomeConfig, svc.Site, svc.Nav, svc.Testimonial,
	)
	svc.PolicyDrafts = extraction.New(svc.AI, svc.RBAC.HasPermission, svc.Policies.DraftSource)
	svc.Writing = writing.New(assistant.WritingDependencies(repo, svc.AI, svc.RBAC.EffectivePermissions, time.Now))
	svc.Corrections = correction.New(repo, svc.AI, svc.RBAC.EffectivePermissions)
	svc.Workbench = workbenchseo.New(repo, svc.Project, svc.Site, svc.Corrections)
	return svc
}

// CheckSettings 在启动和迁移时核对两个模块的持久化设置，不启动后台任务。
func CheckSettings(ctx context.Context, repos *repository.Repository) error {
	if err := policy.CheckSettings(ctx, repos.Policies); err != nil {
		return fmt.Errorf("核对政策监测设置失败: %w", err)
	}
	return site.Check(repos.HomeConfig)
}
