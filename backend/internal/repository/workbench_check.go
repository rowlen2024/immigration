//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  全站 SEO 检查的授权来源、稳定顺序、统计与分页
//
//  Date: 2026-12-29
//  Author: mixlinker

package repository

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// WorkbenchScope 只包含影响检查范围的三项读取权限。
type WorkbenchScope struct {
	// Home 允许将首页作为独立条目。
	Home bool
	// Pages 允许读取普通页面和新闻。
	Pages bool
	// Projects 允许读取项目和项目类目。
	Projects bool
}

// WorkbenchSource 是本次检查所需的投影，正文不进入结果缓存。
type WorkbenchSource struct {
	// WorkbenchKey 唯一标识来源。
	dto.WorkbenchKey `gorm:"embedded"`
	// Slug 保留数据库中的原始路径标识。
	Slug string
	// Subject 是文章标题或项目、类目名称。
	Subject string
	// MetaTitle 是配置的搜索标题。
	MetaTitle string
	// MetaDescription 是配置的搜索描述。
	MetaDescription string
	// Body 仅包含回退用的正文、类目简介或生成项目描述必需的概览。
	Body string
	// Tagline 是项目标语。
	Tagline string
	// InvestmentAmount 是投资金额文案。
	InvestmentAmount string
	// ProcessingPeriod 是办理周期文案。
	ProcessingPeriod string
	// TargetCrowd 是适用人群文案。
	TargetCrowd string
	// HasProjects 表明类目是否有公开项目。
	HasProjects bool
	// UpdatedAt 用于识别来源变动。
	UpdatedAt time.Time
}

// WorkbenchSources 在同一读取快照中按原全站扫描顺序取数，不按前端筛选缩小查重范围。
func (r *Repository) WorkbenchSources(ctx context.Context, scope WorkbenchScope) ([]WorkbenchSource, error) {
	var rows []WorkbenchSource
	if scope.Home {
		rows = append(rows, WorkbenchSource{
			WorkbenchKey: dto.WorkbenchKey{Kind: "home"},
		})
	}
	db := r.db.Session(&gorm.Session{
		Context: ctx,
		Logger:  logger.Discard,
	})
	err := db.Transaction(func(tx *gorm.DB) error {
		if scope.Pages {
			var pages []WorkbenchSource
			// 与官网 trim 一致，包含 BOM，排除不属于浏览器空白字符的 U+0085。
			const blank = "^[\t-\r \u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff]*$"
			err := tx.Model(&model.Page{}).Select(`id, IF(page_type = 'news', 'news', 'page') AS kind,
				slug, title AS subject, meta_title, meta_description, updated_at,
				CASE WHEN CAST(slug AS BINARY) <> 'about' AND meta_description REGEXP ? THEN content END AS body`, blank).
				Where("page_type IN ('default','news') AND status = 'published'").
				Order(pinnedListOrder).Find(&pages).Error
			if err != nil {
				return err
			}
			rows = append(rows, pages...)
		}
		if scope.Projects {
			var categories, projects []WorkbenchSource
			// 空类目仍有公开详情。用相同的发布范围检查成员，避免为每个类目加载详情。
			err := tx.Model(&model.ProjectCategory{}).Select(`id, 'category' AS kind, slug, name AS subject,
				seo_title AS meta_title, seo_description AS meta_description, updated_at,
				CASE WHEN OCTET_LENGTH(seo_description) = 0 THEN intro END AS body,
				`+categoryHasProjects+` AS has_projects`).
				Where("status = ?", model.ProjectCategoryPublished).Order("id ASC").Find(&categories).Error
			if err != nil {
				return err
			}
			err = tx.Model(&model.Project{}).Select(`id, 'project' AS kind, slug, name AS subject, updated_at,
				tagline, investment_amount, processing_period, target_crowd, overview_text AS body`).
				Where("status = 1").Order(pinnedListOrder).Find(&projects).Error
			if err != nil {
				return err
			}
			rows = append(rows, categories...)
			rows = append(rows, projects...)
		}
		return nil
	})
	return rows, err
}

// WorkbenchRow 保留轻量展示行和当前快照内的对照位置，避免复制全部对照文案。
type WorkbenchRow struct {
	// Item 是不含对照的检查结果。
	Item dto.WorkbenchItem
	// Others 指向同一有序快照中的记录，不以跨表可能重复的编号寻址。
	Others []int
	// Search 是原始标题、展示标题、名称和路径的搜索文本。
	Search string
}

// WorkbenchIndex 按读取时的顺序保存筛选前的完整检查。
type WorkbenchIndex struct {
	// Rows 是有权检查的所有来源。
	Rows []WorkbenchRow
	// Summary 按条目和问题去重统计。
	Summary dto.WorkbenchSummary
}

// NewWorkbenchIndex 在筛选前固定统计和搜索文本，缓存中不保留正文。
func NewWorkbenchIndex(rows []WorkbenchRow, sources []WorkbenchSource) *WorkbenchIndex {
	index := &WorkbenchIndex{
		Rows: rows,
		Summary: dto.WorkbenchSummary{
			All:    len(rows),
			Issues: map[string]int{},
		},
	}
	for i := range rows {
		row := &rows[i]
		item := &row.Item
		path, _ := url.PathUnescape(item.Path)
		row.Search = strings.ToLower(strings.Join([]string{item.Subject, sources[i].MetaTitle, item.Title, item.Path, path}, " "))
		if len(item.Issues) == 0 {
			index.Summary.Issues["无异常"]++
		}
		for _, issue := range item.Issues {
			index.Summary.Issues[issue]++
		}
	}
	return index
}

// WorkbenchQuery 只在本次筛选中附带选中范围和本人可见的纠错状态，不进入共享索引。
type WorkbenchQuery struct {
	dto.WorkbenchCheckFilter
	Scope       map[dto.WorkbenchKey]bool
	Corrections map[uint64]dto.WorkbenchCorrection
}

func correctionFor(item *dto.WorkbenchItem, f WorkbenchQuery) (dto.WorkbenchCorrection, bool) {
	if item.Kind != "page" && item.Kind != "news" {
		return dto.WorkbenchCorrection{}, false
	}
	state, ok := f.Corrections[item.ID]
	return state, ok
}

// Select 在授权快照中按原顺序筛选、计数并截取当前页，仅展开本页对照。
func (idx *WorkbenchIndex) Select(f WorkbenchQuery) dto.WorkbenchCheckResult {
	query := strings.ToLower(f.Query)
	id, err := strconv.ParseUint(strings.TrimPrefix(query, "#"), 10, 64)
	exact := err == nil && strings.HasPrefix(query, "#")
	filterResult := f.Correction != "" && f.Correction != "all"
	var matches []int
	for i := range idx.Rows {
		row := &idx.Rows[i]
		item := &row.Item
		if f.Scope != nil && !f.Scope[item.WorkbenchKey] {
			continue
		}
		if filterResult || f.Handling != "" {
			state, ok := correctionFor(item, f)
			if !ok || (filterResult && state.State != f.Correction) || (f.Handling != "" && state.HandlingState != f.Handling) {
				continue
			}
		}
		if f.FocusID != 0 && (item.ID != f.FocusID || (item.Kind != "page" && item.Kind != "news")) {
			continue
		}
		if len(f.Kinds) > 0 && !slices.Contains(f.Kinds, item.Kind) ||
			f.Indexable != "" && f.Indexable != strconv.FormatBool(item.Indexable) {
			continue
		}
		if query != "" && (err != nil || id != item.ID) && (exact || !strings.Contains(row.Search, query)) {
			continue
		}
		if len(f.Issues) > 0 && !matchesIssues(item.Issues, f.Issues) {
			continue
		}
		matches = append(matches, i)
	}
	page := min(f.Page, max(1, (len(matches)+f.PerPage-1)/f.PerPage))
	start := (page - 1) * f.PerPage
	out := dto.WorkbenchCheckResult{
		Summary: idx.Summary,
		Page:    page,
		Total:   len(matches),
		Items:   make([]dto.WorkbenchItem, 0, f.PerPage),
	}
	for _, i := range matches[start:min(start+f.PerPage, len(matches))] {
		row := &idx.Rows[i]
		item := row.Item
		if state, ok := correctionFor(&item, f); ok {
			item.Correction = &state
		}
		item.Issues = append([]string{}, item.Issues...)
		item.Related = make([]dto.WorkbenchPeer, 0, len(row.Others))
		for _, j := range row.Others {
			item.Related = append(item.Related, idx.Rows[j].Item.WorkbenchPeer)
		}
		out.Items = append(out.Items, item)
	}
	return out
}

// matchesIssues 将无异常视为单独的筛选项，多选时匹配其中任一项。
func matchesIssues(issues, selected []string) bool {
	if len(issues) == 0 {
		return slices.Contains(selected, "无异常")
	}
	for _, issue := range issues {
		if slices.Contains(selected, issue) {
			return true
		}
	}
	return false
}
