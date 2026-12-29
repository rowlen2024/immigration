//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目详情子项公开字段映射
//
//  Date: 2026-12-29
//  Author: mixlinker

package project

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/internal/card"
)

// publicRequirements 按查询顺序组装公开申请条件。
func publicRequirements(rows []model.Requirement) []dto.PublicRequirement {
	items := make([]dto.PublicRequirement, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicRequirement{
			ID:         row.ID,
			ProjectID:  row.ProjectID,
			Label:      row.Label,
			IsRequired: row.IsRequired,
			SortOrder:  row.SortOrder,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		}
	}
	return items
}

// publicCostItems 按查询顺序组装公开费用明细。
func publicCostItems(rows []model.CostItem) []dto.PublicCostItem {
	items := make([]dto.PublicCostItem, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicCostItem{
			ID:             row.ID,
			ProjectID:      row.ProjectID,
			Name:           row.Name,
			Amount:         row.Amount,
			AmountValue:    row.AmountValue,
			AmountCurrency: row.AmountCurrency,
			Note:           row.Note,
			SortOrder:      row.SortOrder,
			CreatedAt:      row.CreatedAt,
			UpdatedAt:      row.UpdatedAt,
		}
	}
	return items
}

// publicTimelinePhases 按查询顺序组装公开办理流程。
func publicTimelinePhases(rows []model.TimelinePhase) []dto.PublicTimelinePhase {
	items := make([]dto.PublicTimelinePhase, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicTimelinePhase{
			ID:          row.ID,
			ProjectID:   row.ProjectID,
			PhaseNumber: row.PhaseNumber,
			PhaseName:   row.PhaseName,
			Duration:    row.Duration,
			Title:       row.Title,
			Description: row.Description,
			SortOrder:   row.SortOrder,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		}
	}
	return items
}

// publicMilestones 按查询顺序组装公开历史里程碑。
func publicMilestones(rows []model.Milestone) []dto.PublicMilestone {
	items := make([]dto.PublicMilestone, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicMilestone{
			ID:          row.ID,
			ProjectID:   row.ProjectID,
			Title:       row.Title,
			Description: row.Description,
			SortOrder:   row.SortOrder,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		}
	}
	return items
}

// publicAdvantages 按查询顺序组装公开项目优势。
func publicAdvantages(rows []model.ProjectAdvantage) []dto.PublicProjectAdvantage {
	items := make([]dto.PublicProjectAdvantage, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicProjectAdvantage{
			ID:          row.ID,
			ProjectID:   row.ProjectID,
			Icon:        row.Icon,
			IconType:    row.IconType,
			Title:       row.Title,
			Description: row.Description,
			SortOrder:   row.SortOrder,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		}
	}
	return items
}

// publicFAQs 按查询顺序组装公开关联问答。
func publicFAQs(rows []model.FAQ) []dto.PublicFAQ {
	items := make([]dto.PublicFAQ, len(rows))
	for i := range rows {
		row := &rows[i]
		items[i] = dto.PublicFAQ{
			FAQItem:   card.FAQ(row),
			SortOrder: row.SortOrder,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		}
	}
	return items
}
