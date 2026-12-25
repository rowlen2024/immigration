package repository

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// WorkbenchSEO 使用同一份查重结果筛选、统计和展示，不缓存正文或审核状态。
type WorkbenchSEO struct {
	Title, Description string
	Issues             []string
	Related            []uint64
}

type workbenchIndex struct {
	pages     []model.Page
	positions map[uint64]int
	seo       map[uint64]WorkbenchSEO
	reviews   map[uint64]*dto.WorkbenchReview
}

// ClassifyWorkbench 以相同规则核验每批文章，仓储按核验结果计数和分页。
type ClassifyWorkbench func([]model.Page, []model.PagePolicyRef, []VersionState) []dto.WorkbenchReview

// Workbench 在同一事务中先建立轻量索引，最后只为选中页加载后台编辑底稿。
func (r *PolicyRepo) Workbench(filter dto.WorkbenchFilter, audit func([]model.Page) map[uint64]WorkbenchSEO, classify ClassifyWorkbench) (dto.WorkbenchResult, error) {
	var out dto.WorkbenchResult
	index := workbenchIndex{positions: map[uint64]int{}}
	// 仅使用正文回退的文章需要读取长文本。
	fields := "id,slug,title,page_type,meta_title,meta_description,CASE WHEN meta_description REGEXP '^[[:space:]]*$' THEN content ELSE '' END AS content"
	if err := r.reviewPages().Select(fields).Where("status=?", "published").Order(pinnedListOrder).Find(&index.pages).Error; err != nil {
		return out, err
	}
	for i, p := range index.pages {
		index.positions[p.ID] = i + 1
	}
	index.seo = audit(index.pages)
	if classify != nil {
		reviews, err := r.workbenchReviews(index.pages, classify)
		if err != nil {
			return out, err
		}
		index.reviews = reviews
	}
	out, ids := index.selectPage(filter)
	if len(ids) == 0 {
		return out, nil
	}
	// 编辑器按所有已发布记录定位。即使存在工作台不支持的页面类型，页码也必须一致。
	sources, err := (&PageRepo{db: r.db}).FindAuditSources(ids)
	if err != nil {
		return out, err
	}
	if len(sources) != len(ids) {
		return out, errors.New("工作台文章范围已变化")
	}
	for _, p := range sources {
		id := p.ID
		if view := index.reviews[id]; view != nil {
			view.UpdatedAt = p.UpdatedAt
		}
		seo := index.seo[id]
		item := dto.WorkbenchArticle{
			Source: dto.PageAuditSource{AdminPage: dto.AdminPage{Page: p.Page}, Position: p.Position},
			Review: index.reviews[id], Issues: append([]string{}, seo.Issues...), Related: []dto.WorkbenchRelated{},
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

// 有审核凭据或历史的文章才需要重算底稿摘要，分批向分类器提供完整文章。
func (r *PolicyRepo) workbenchReviews(pages []model.Page, classify ClassifyWorkbench) (map[uint64]*dto.WorkbenchReview, error) {
	reviews := make(map[uint64]*dto.WorkbenchReview, len(pages))
	for _, p := range pages {
		reviews[p.ID] = &dto.WorkbenchReview{PolicyPageReview: dto.PolicyPageReview{PageID: p.ID, Title: p.Title, PageType: p.PageType, Status: "untracked", Reason: "尚无完整审核记录。"}}
	}
	var batch []model.Page
	err := r.reviewPages().Where(`status = ? AND (
		EXISTS (SELECT 1 FROM page_policy_refs f WHERE f.page_id=pages.id)
		OR EXISTS (SELECT 1 FROM article_review_events e WHERE e.page_id=pages.id))`, "published").
		FindInBatches(&batch, 32, func(_ *gorm.DB, _ int) error {
			ids := make([]uint64, len(batch))
			for i, p := range batch {
				ids[i] = p.ID
			}
			links, versions, err := r.ReviewData(ids, 0, 0)
			if err != nil {
				return err
			}
			for _, item := range classify(batch, links, versions) {
				reviews[item.PageID] = &item
			}
			return nil
		}).Error
	return reviews, err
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
	if idx.reviews != nil {
		summary.Pending, summary.Approved = new(int), new(int)
		summary.Reasons = map[string]int{"untracked": 0, "evidence": 0, "review": 0, "revise": 0, "seo": 0}
	}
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
		state, reason := "", ""
		if view := idx.reviews[p.ID]; view != nil {
			if view.Status == "approved" {
				state = "approved"
				(*summary.Approved)++
			} else {
				state, reason = "pending", view.Status
				if view.SEOReview != nil {
					reason = "seo"
				}
				(*summary.Pending)++
				summary.Reasons[reason]++
			}
		}
		if !hit || f.FocusID != 0 && p.ID != f.FocusID || f.State != "" && f.State != state ||
			len(f.Reasons) > 0 && !slices.Contains(f.Reasons, reason) ||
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
