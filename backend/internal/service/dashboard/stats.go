//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  后台概览的总数和月度趋势统计
//
//  Date: 2026-12-23
//  Author: mixlinker

package dashboard

import (
	"strconv"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/repository"
)

// Service 汇总后台概览使用的各项统计。
type Service struct {
	// project 统计项目数量。
	project *repository.ProjectRepo
	// page 统计页面数量。
	page *repository.PageRepo
	// lead 统计咨询和未读数量。
	lead *repository.LeadRepo
	// cases 统计案例数量。
	cases *repository.CaseRepo
}

// New 绑定后台统计所需的四个仓储。
func New(project *repository.ProjectRepo, page *repository.PageRepo, lead *repository.LeadRepo, cases *repository.CaseRepo) *Service {
	return &Service{
		project: project,
		page:    page,
		lead:    lead,
		cases:   cases,
	}
}

// Stats 返回存量及本月和上月的新增数量变化。
func (s *Service) Stats() (*dto.DashboardStats, error) {
	now := time.Now()
	thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	lastMonthStart := thisMonthStart.AddDate(0, -1, 0)
	lastMonthEnd := thisMonthStart

	projects, err := s.project.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count projects", "error", err)
	}
	pages, err := s.page.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count pages", "error", err)
	}
	leads, err := s.lead.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count leads", "error", err)
	}
	cases, err := s.cases.Count()
	if err != nil {
		logging.Logger.Warn("stats: failed to count cases", "error", err)
	}
	unread, err := s.lead.CountByStatus("new")
	if err != nil {
		logging.Logger.Warn("stats: failed to count unread leads", "error", err)
	}

	projectsThis, err := s.project.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count projects this month", "error", err)
	}
	projectsLast, err := s.project.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count projects last month", "error", err)
	}
	pagesThis, err := s.page.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count pages this month", "error", err)
	}
	pagesLast, err := s.page.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count pages last month", "error", err)
	}
	leadsThis, err := s.lead.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count leads this month", "error", err)
	}
	leadsLast, err := s.lead.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count leads last month", "error", err)
	}
	casesThis, err := s.cases.CountByRange(thisMonthStart, now)
	if err != nil {
		logging.Logger.Warn("stats: failed to count cases this month", "error", err)
	}
	casesLast, err := s.cases.CountByRange(lastMonthStart, lastMonthEnd)
	if err != nil {
		logging.Logger.Warn("stats: failed to count cases last month", "error", err)
	}

	// calc 以完整上月为基准，处理上月没有记录的情况。
	calc := func(this, last int64) dto.Trend {
		if last == 0 {
			if this == 0 {
				return dto.Trend{
					Direction: "neutral",
					Percent:   0,
					Label:     "持平",
				}
			}
			return dto.Trend{
				Direction: "up",
				Percent:   100,
				Label:     "本月新增",
			}
		}
		diff := float64(this-last) / float64(last) * 100
		if diff >= 0 {
			pct := int(diff + 0.5)
			if pct == 0 {
				return dto.Trend{
					Direction: "neutral",
					Percent:   0,
					Label:     "持平",
				}
			}
			return dto.Trend{
				Direction: "up",
				Percent:   pct,
				Label:     fmtLabel("up", pct),
			}
		}
		pct := int(-diff + 0.5)
		return dto.Trend{
			Direction: "down",
			Percent:   pct,
			Label:     fmtLabel("down", pct),
		}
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
			{
				Key:       "projects",
				Direction: pT.Direction,
				Percent:   pT.Percent,
				Label:     pT.Label,
			},
			{
				Key:       "pages",
				Direction: pgT.Direction,
				Percent:   pgT.Percent,
				Label:     pgT.Label,
			},
			{
				Key:       "leads",
				Direction: lT.Direction,
				Percent:   lT.Percent,
				Label:     lT.Label,
			},
			{
				Key:       "cases",
				Direction: cT.Direction,
				Percent:   cT.Percent,
				Label:     cT.Label,
			},
		},
	}, nil
}

// fmtLabel 生成后台环比趋势文字。
func fmtLabel(dir string, pct int) string {
	if dir == "up" {
		return "较上月 +" + strconv.Itoa(pct) + "%"
	}
	return "较上月 -" + strconv.Itoa(pct) + "%"
}
