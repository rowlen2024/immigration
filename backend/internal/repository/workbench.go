package repository

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// WorkbenchSEO 使用同一份查重结果筛选、统计和展示，不缓存正文。
type WorkbenchSEO struct {
	Title, Description string
	Issues             []string
	Related            []uint64
}

type workbenchIndex struct {
	pages     []model.Page
	positions map[uint64]int
	seo       map[uint64]WorkbenchSEO
}

// Workbench 在同一事务中先建立轻量索引，最后只为选中页加载后台编辑底稿。
func (r *PageRepo) Workbench(ctx context.Context, filter dto.WorkbenchFilter, audit func([]model.Page) map[uint64]WorkbenchSEO) (dto.WorkbenchResult, error) {
	var out dto.WorkbenchResult
	db := r.db.Session(&gorm.Session{
		Context: ctx,
		Logger:  logger.Discard,
	})
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = (&PageRepo{db: tx}).workbenchPage(filter, audit)
		return err
	})
	return out, err
}

// workbenchPage 在同一个读取快照中完成全站查重、分页和文章定位。
func (r *PageRepo) workbenchPage(filter dto.WorkbenchFilter, audit func([]model.Page) map[uint64]WorkbenchSEO) (dto.WorkbenchResult, error) {
	var out dto.WorkbenchResult
	index := workbenchIndex{positions: map[uint64]int{}}
	// 仅使用正文回退的文章需要读取长文本。
	fields := "id,slug,title,page_type,meta_title,meta_description,CASE WHEN meta_description REGEXP '^[[:space:]]*$' THEN content ELSE '' END AS content"
	if err := r.db.Model(&model.Page{}).Select(fields).Where("page_type IN ('default','news') AND status=?", "published").Order(pinnedListOrder).Find(&index.pages).Error; err != nil {
		return out, err
	}
	for i, p := range index.pages {
		index.positions[p.ID] = i + 1
	}
	index.seo = audit(index.pages)
	out, ids := index.selectPage(filter)
	if len(ids) == 0 {
		return out, nil
	}
	// 编辑器按所有已发布记录定位。即使存在工作台不支持的页面类型，页码也必须一致。
	sources, err := r.FindAuditSources(ids)
	if err != nil {
		return out, err
	}
	if len(sources) != len(ids) {
		return out, errors.New("工作台文章范围已变化")
	}
	for _, p := range sources {
		id := p.ID
		seo := index.seo[id]
		item := dto.WorkbenchArticle{
			Source: dto.PageAuditSource{
				AdminPage: dto.AdminPage{Page: p.Page},
				Position:  p.Position,
			},
			Issues:  append([]string{}, seo.Issues...),
			Related: []dto.WorkbenchRelated{},
		}
		for _, other := range seo.Related {
			if position := index.positions[other]; position > 0 {
				otherSEO := index.seo[other]
				item.Related = append(item.Related, dto.WorkbenchRelated{Path: articlePath(index.pages[position-1].Slug), Title: otherSEO.Title, Description: otherSEO.Description})
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func articlePath(slug string) string {
	parts := strings.Split(slug, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return "/pages/" + strings.Join(parts, "/")
}

// selectPage 的统计在全部来源上计算。筛选改变匹配数和分页，不能改变统计或重复关系。
func (idx workbenchIndex) selectPage(f dto.WorkbenchFilter) (dto.WorkbenchResult, []uint64) {
	summary := dto.WorkbenchSummary{All: len(idx.pages), Issues: map[string]int{}}
	query := strings.ToLower(strings.TrimSpace(f.Query))
	exactID, idErr := strconv.ParseUint(strings.TrimPrefix(query, "#"), 10, 64)
	matches := make([]uint64, 0, len(idx.pages))
	for _, p := range idx.pages {
		seo := idx.seo[p.ID]
		issues := seo.Issues
		if len(issues) == 0 {
			issues = []string{"无异常"}
		}
		hit := len(f.Issues) == 0
		for _, issue := range issues {
			summary.Issues[issue]++
			hit = hit || slices.Contains(f.Issues, issue)
		}
		if !hit || f.FocusID != 0 && p.ID != f.FocusID ||
			f.Kind != "" && (f.Kind == "news") != (p.PageType == "news") ||
			f.Indexable != nil && *f.Indexable == slices.Contains(issues, "不收录") {
			continue
		}
		if strings.HasPrefix(query, "#") && idErr == nil && exactID != p.ID {
			continue
		}
		if query != "" && (idErr != nil || exactID != p.ID) &&
			!strings.Contains(strings.ToLower(strings.Join([]string{p.Title, p.MetaTitle, seo.Title, "/pages/" + p.Slug, articlePath(p.Slug)}, " ")), query) {
			continue
		}
		matches = append(matches, p.ID)
	}
	size := max(1, min(f.PerPage, 20))
	number := max(1, min(f.Page, (len(matches)+size-1)/size))
	start := (number - 1) * size
	return dto.WorkbenchResult{Summary: summary, Page: number, Total: len(matches), Items: []dto.WorkbenchArticle{}}, matches[start:min(start+size, len(matches))]
}
