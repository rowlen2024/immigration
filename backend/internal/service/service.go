package service

import (
	"strconv"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/mailer"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/extraction"
	"mygo-immigration/backend/internal/service/writing"
)

type Service struct {
	// Writing 负责写作任务、审核与采用保存。
	Writing  *writing.Service
	repo     *repository.Repository
	AI       *AIService
	Policies *PolicyService
	// PolicyDrafts 仅处理人工发起的政策草稿提取。
	PolicyDrafts    *extraction.Service
	Project         *ProjectService
	ProjectCategory *ProjectCategoryService
	Auth            *AuthService
	User            *UserService
	RBAC            *RBACService
	FAQ             *FAQService
	Page            *PageService
	Case            *CaseService
	Lead            *LeadService
	Lawyer          *LawyerService
	HomeConfig      *HomeConfigService
	Media           *MediaService
	Nav             *NavService
	Search          *SearchService
	Requirement     *RequirementService
	CostItem        *CostItemService
	TimelinePhase   *TimelinePhaseService
	CompareConfig   *CompareConfigService
	Advantage       *ProjectAdvantageService
	Testimonial     *TestimonialService
	PublicVersion   *PublicVersionService
}

func New(repo *repository.Repository, cfg *config.Config) *Service {
	svc := &Service{
		repo:            repo,
		AI:              newAIService(repo.AI, cfg),
		Policies:        NewPolicyService(repo.Policies),
		Project:         NewProjectService(repo.Project, repo.Nav),
		ProjectCategory: &ProjectCategoryService{repo: repo.ProjectCategory, versionRepo: repo.PublicVersion},
		Auth:            NewAuthService(repo.User, cfg),
		RBAC:            NewRBACService(repo.RBAC, repo.User),
		User:            NewUserService(repo.User, repo.RBAC),
		FAQ:             NewFAQService(repo.FAQ),
		Page:            NewPageService(repo.Page, repo.Nav),
		Case:            NewCaseService(repo.Case, nil),
		Lawyer:          NewLawyerService(repo.Lawyer),
		HomeConfig:      newHomeConfigService(repo.HomeConfig, repo.Project, repo.Case, repo.Testimonial, repo.PublicVersion),
		Media: &MediaService{
			repo:            repo.Media,
			projectRepo:     repo.Project,
			caseRepo:        repo.Case,
			pageRepo:        repo.Page,
			lawyerRepo:      repo.Lawyer,
			testimonialRepo: repo.Testimonial,
			homeConfigRepo:  repo.HomeConfig,
			navRepo:         repo.Nav,
		},
		Nav:           &NavService{repo: repo.Nav, projectRepo: repo.Project, pageRepo: repo.Page, categoryRepo: repo.ProjectCategory},
		Search:        &SearchService{faqRepo: repo.FAQ, pageRepo: repo.Page},
		Requirement:   &RequirementService{repo: repo.Requirement},
		CostItem:      &CostItemService{repo: repo.CostItem},
		TimelinePhase: &TimelinePhaseService{repo: repo.TimelinePhase},
		CompareConfig: &CompareConfigService{repo: repo.CompareConfig},
		Advantage:     &ProjectAdvantageService{repo: repo.ProjectAdvantage},
		Testimonial:   &TestimonialService{repo: repo.Testimonial},
		PublicVersion: NewPublicVersionService(),
	}

	svc.Writing = writing.New(writingDependencies(repo, svc.AI, svc.RBAC.EffectivePermissions, time.Now))

	svc.PolicyDrafts = extraction.New(svc.AI, svc.RBAC.HasPermission, svc.Policies.draftSource)

	// 网站设置服务构造完成后，注入联系咨询的邮件通知依赖。
	svc.Lead = NewLeadService(repo.Lead, NewLeadEmailNotifier(svc.HomeConfig.siteService, repo.Project, mailer.NewSMTPClient(cfg.SMTP)))

	// Wire home_config cleanup into entity services
	svc.Case.homeConfigSvc = svc.HomeConfig
	svc.Project.homeConfigSvc = svc.HomeConfig
	svc.Testimonial.homeConfigSvc = svc.HomeConfig

	// Wire projectRepo into LeadService for preloading project names
	svc.Lead.projectRepo = repo.Project

	svc.Project.deleteRepos = repo
	svc.User.transaction = repo.Tx
	svc.Project.regionRepo = repo.Project
	svc.Project.categoryRepo = repo.ProjectCategory
	svc.Project.versionRepo = repo.PublicVersion
	svc.Page.versionRepo = repo.PublicVersion
	svc.Case.versionRepo = repo.PublicVersion
	svc.FAQ.versionRepo = repo.PublicVersion
	svc.Nav.versionRepo = repo.PublicVersion
	svc.Lawyer.versionRepo = repo.PublicVersion
	svc.Testimonial.versionRepo = repo.PublicVersion

	registerPublicVersionRegistrars(svc)

	return svc
}

func registerPublicVersionRegistrars(svc *Service) {
	for _, registrar := range []PublicVersionRegistrar{
		svc.Project, svc.ProjectCategory, svc.FAQ, svc.Page, svc.Case,
		svc.Lawyer, svc.HomeConfig, svc.Nav, svc.Testimonial,
	} {
		registrar.RegisterPublicVersions(svc.PublicVersion.registry)
	}
}

// Stats returns dashboard statistics with month-over-month trends.
func (s *Service) Stats() (*dto.DashboardStats, error) {
	now := time.Now()
	thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	lastMonthStart := thisMonthStart.AddDate(0, -1, 0)
	lastMonthEnd := thisMonthStart

	projects, err := s.repo.Project.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count projects", "error", err)
	}
	pages, err := s.repo.Page.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count pages", "error", err)
	}
	leads, err := s.repo.Lead.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count leads", "error", err)
	}
	cases, err := s.repo.Case.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count cases", "error", err)
	}
	unread, err := s.repo.Lead.CountByStatus("new")
	if err != nil {
		logging.Logger.Warn("stats: failed to count unread leads", "error", err)
	}

	projectsThis, err := s.repo.Project.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count projects this month", "error", err)
	}
	projectsLast, err := s.repo.Project.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count projects last month", "error", err)
	}
	pagesThis, err := s.repo.Page.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count pages this month", "error", err)
	}
	pagesLast, err := s.repo.Page.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count pages last month", "error", err)
	}
	leadsThis, err := s.repo.Lead.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count leads this month", "error", err)
	}
	leadsLast, err := s.repo.Lead.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count leads last month", "error", err)
	}
	casesThis, err := s.repo.Case.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count cases this month", "error", err)
	}
	casesLast, err := s.repo.Case.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count cases last month", "error", err)
	}

	calc := func(this, last int64) dto.Trend {
		if last == 0 {
			if this == 0 {
				return dto.Trend{Direction: "neutral", Percent: 0, Label: "持平"}
			}
			return dto.Trend{Direction: "up", Percent: 100, Label: "本月新增"}
		}
		diff := float64(this-last) / float64(last) * 100
		if diff >= 0 {
			pct := int(diff + 0.5)
			if pct == 0 {
				return dto.Trend{Direction: "neutral", Percent: 0, Label: "持平"}
			}
			return dto.Trend{Direction: "up", Percent: pct, Label: fmtLabel("up", pct)}
		}
		pct := int(-diff + 0.5)
		return dto.Trend{Direction: "down", Percent: pct, Label: fmtLabel("down", pct)}
	}

	pT := calc(projectsThis, projectsLast)
	pgT := calc(pagesThis, pagesLast)
	lT := calc(leadsThis, leadsLast)
	cT := calc(casesThis, casesLast)

	return &dto.DashboardStats{
		TotalProjects: projects,
		TotalPages:    pages,
		TotalLeads:    leads,
		TotalCases:    cases,
		UnreadLeads:   unread,
		Trends: []dto.Trend{
			{Key: "projects", Direction: pT.Direction, Percent: pT.Percent, Label: pT.Label},
			{Key: "pages", Direction: pgT.Direction, Percent: pgT.Percent, Label: pgT.Label},
			{Key: "leads", Direction: lT.Direction, Percent: lT.Percent, Label: lT.Label},
			{Key: "cases", Direction: cT.Direction, Percent: cT.Percent, Label: cT.Label},
		},
	}, nil
}

func fmtLabel(dir string, pct int) string {
	if dir == "up" {
		return "较上月 +" + strconv.Itoa(pct) + "%"
	}
	return "较上月 -" + strconv.Itoa(pct) + "%"
}
