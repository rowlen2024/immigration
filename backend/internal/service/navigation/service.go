//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  导航树、项目与文章链接解析
//
//  Date: 2026-12-23
//  Author: mixlinker

package navigation

import (
	"fmt"
	"strings"
	"sync"

	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/projectlink"
	"mygo-immigration/backend/internal/service/publicversion"
)

// projectCategoryLookup 限定导航所需的单项和批量类目查询。
type projectCategoryLookup interface {
	FindByID(id uint64) (*model.ProjectCategory, error)
	FindByIDs(ids []uint64) ([]model.ProjectCategory, error)
}

// Service 负责导航树、关联链接和三级层级约束。
type Service struct {
	// repo 读写当前模块的数据。
	repo repository.NavigationRepository
	// projectRepo 查询关联项目与展示范围。
	projectRepo repository.ProjectRepository
	// pageRepo 读取关联页面。
	pageRepo repository.PageRepository
	// categoryRepo 查询项目类目。
	categoryRepo projectCategoryLookup
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// New 组装导航树、可见性和链接回显所需的仓储。
func New(repo repository.NavigationRepository, projects repository.ProjectRepository, pages repository.PageRepository, categories projectCategoryLookup, versions *repository.PublicVersionRepo) *Service {
	return &Service{
		repo:         repo,
		projectRepo:  projects,
		pageRepo:     pages,
		categoryRepo: categories,
		versionRepo:  versions,
	}
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:navigation:", func(key string) (repository.PublicVersion, error) {
		position := publicversion.Slug(key, "public:navigation:")
		nav, err := s.versionRepo.NavigationVersion(position)
		if err != nil {
			return repository.PublicVersion{}, err
		}
		projects, err := s.versionRepo.PublishedProjectsVersion()
		if err != nil {
			return repository.PublicVersion{}, err
		}
		return repository.MergePublicVersions(nav, projects), nil
	})
}

// GetTree 按展示位置组装官网可见导航树。
func (s *Service) GetTree(position string) ([]model.Navigation, error) {
	items, err := s.repo.FindAllActiveByPosition(position)
	if err != nil {
		return nil, err
	}
	items, err = s.publicProjectLinks(items)
	if err != nil {
		return nil, err
	}
	if err := s.fillLinks(items, true); err != nil {
		return nil, err
	}
	return removeUnavailableCategoryLinks(buildTree(items, nil)), nil
}

// 在建树前排除不可见的父节点，使其子树不会被提升到根级。
func (s *Service) publicProjectLinks(items []model.Navigation) ([]model.Navigation, error) {
	var ids []uint64
	var slugs []string
	for _, item := range items {
		if item.LinkType == "project" && item.ProjectID != nil {
			ids = append(ids, *item.ProjectID)
		} else if item.LinkType == "custom" && item.Link != nil {
			if slug := projectlink.Slug(*item.Link); slug != "" {
				slugs = append(slugs, slug)
			}
		}
	}
	byID := make(map[uint64]string, len(ids))
	if len(ids) > 0 {
		rows, err := s.projectRepo.FindByIDsLight(ids)
		if err != nil {
			return nil, fmt.Errorf("load navigation projects: %w", err)
		}
		for _, p := range rows {
			if projectlink.Visible(&p) {
				byID[p.ID] = p.Slug
			}
		}
	}
	bySlug, err := projectlink.PublishedSlugs(s.projectRepo, slugs)
	if err != nil {
		return nil, err
	}
	visible := items[:0]
	for _, item := range items {
		item.Project = nil
		if item.LinkType == "project" {
			if item.ProjectID == nil || byID[*item.ProjectID] == "" {
				continue
			}
			link := "/projects/" + byID[*item.ProjectID]
			item.Link = &link
		} else {
			item.ProjectID = nil
			if item.LinkType == "custom" && item.Link != nil {
				if slug := projectlink.Slug(*item.Link); slug != "" && !bySlug[slug] {
					continue
				}
			}
		}
		visible = append(visible, item)
	}
	return visible, nil
}

// removeUnavailableCategoryLinks 移除不可用类目的链接并保留仍有效的子项。
func removeUnavailableCategoryLinks(items []model.Navigation) []model.Navigation {
	visible := items[:0]
	for _, item := range items {
		item.Children = removeUnavailableCategoryLinks(item.Children)
		// 已下架的类目仍可能是现有快捷入口的标题。
		if item.LinkType == "category" && item.Link == nil && len(item.Children) == 0 {
			continue
		}
		visible = append(visible, item)
	}
	return visible
}

// GetAdminTree 读取后台完整导航树并补齐展示链接。
func (s *Service) GetAdminTree() ([]model.Navigation, error) {
	items, err := s.repo.FindAll()
	if err != nil {
		return nil, err
	}
	if err := s.fillLinks(items, false); err != nil {
		return nil, err
	}
	return buildTree(items, nil), nil
}

// AdminList 按页读取后台导航条目。
func (s *Service) AdminList(page, pageSize int) ([]model.Navigation, int64, error) {
	allItems, err := s.repo.FindAll()
	if err != nil {
		return nil, 0, err
	}
	total := int64(len(allItems))
	offset := (page - 1) * pageSize
	if offset >= int(total) {
		return []model.Navigation{}, total, nil
	}
	end := offset + pageSize
	if end > int(total) {
		end = int(total)
	}
	items := allItems[offset:end]
	if err := s.fillLinks(items, false); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// Create 校验层级和链接后新增导航项。
func (s *Service) Create(nav *model.Navigation) (*model.Navigation, error) {
	if err := s.validateNav(nav, nil); err != nil {
		return nil, err
	}
	if nav.ParentID != nil {
		if _, err := s.repo.FindByID(*nav.ParentID); err != nil {
			return nil, fmt.Errorf("父导航项不存在")
		}
		d, err := s.getDepth(nav.ParentID)
		if err != nil {
			return nil, fmt.Errorf("父导航项不存在")
		}
		if d+1 > 3 {
			return nil, fmt.Errorf("导航最大层级为3级")
		}
	}
	if err := s.repo.Create(nav); err != nil {
		return nil, err
	}
	s.fillLink(nav, false)
	return nav, nil
}

// Update 校验移动后整棵子树的层级，再保存导航项。
func (s *Service) Update(id uint64, nav *model.Navigation) (*model.Navigation, error) {
	existing, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("导航项不存在")
	}
	if err := s.validateNav(nav, existing); err != nil {
		return nil, err
	}
	if nav.ParentID != nil {
		if *nav.ParentID == id {
			return nil, fmt.Errorf("不能将导航项设为自身的子项")
		}
		if _, err := s.repo.FindByID(*nav.ParentID); err != nil {
			return nil, fmt.Errorf("父导航项不存在")
		}
		if s.isDescendantOf(*nav.ParentID, id) {
			return nil, fmt.Errorf("不能将导航项设为其后代项的子项")
		}
		d, err := s.getDepth(nav.ParentID)
		if err != nil {
			return nil, fmt.Errorf("父导航项不存在")
		}
		if d+1 > 3 {
			return nil, fmt.Errorf("导航最大层级为3级")
		}
		// 若父级发生变更，还需校验整棵子树不会超出三级
		if existing.ParentID == nil || *nav.ParentID != *existing.ParentID {
			subtreeDepth, err := s.getSubtreeMaxDepth(id)
			if err != nil {
				return nil, fmt.Errorf("获取子树深度失败")
			}
			if d+subtreeDepth > 3 {
				return nil, fmt.Errorf("导航最大层级为3级，移动此节点将导致子节点超出层级限制")
			}
		}
	}
	nav.ID = id
	nav.CreatedAt = existing.CreatedAt
	if err := s.repo.Update(nav); err != nil {
		return nil, err
	}
	s.fillLink(nav, false)
	return nav, nil
}

// Delete 仅删除没有子项的导航。
func (s *Service) Delete(id uint64) error {
	hasChildren, err := s.repo.HasChildren(id)
	if err != nil {
		return err
	}
	if hasChildren {
		return fmt.Errorf("请先删除子导航项")
	}
	return s.repo.Delete(id)
}

// validateNav 按链接类型验证导航配置。
func (s *Service) validateNav(nav, existing *model.Navigation) error {
	if strings.TrimSpace(nav.Label) == "" {
		return fmt.Errorf("导航名称不能为空")
	}
	if nav.LinkType == "" {
		nav.LinkType = "custom"
	}
	if nav.LinkType != "category" {
		nav.CategoryID = nil
	}
	switch nav.LinkType {
	case "project":
		if nav.ProjectID == nil {
			return fmt.Errorf("项目链接必须选择项目")
		}
		nav.Link = nil // 由展示逻辑动态生成。
	case "page":
		if nav.PageID == nil {
			return fmt.Errorf("页面链接必须选择页面")
		}
		nav.Link = nil // 由展示逻辑动态生成。
	case "category":
		if nav.CategoryID == nil {
			return fmt.Errorf("类目链接必须选择项目类目")
		}
		category, err := s.categoryRepo.FindByID(*nav.CategoryID)
		if err != nil {
			return fmt.Errorf("无法读取所选项目类目")
		}
		// 类目处于草稿状态时仍允许编辑已有快捷入口。
		sameCategory := existing != nil && existing.LinkType == "category" &&
			existing.CategoryID != nil && *existing.CategoryID == *nav.CategoryID
		if category.Status != model.ProjectCategoryPublished && !sameCategory {
			return fmt.Errorf("只能选择已发布的项目类目")
		}
		nav.Category = category
		nav.Link, nav.ProjectID, nav.PageID = nil, nil, nil
	case "custom":
		// 自定义导航可作为分组标题，允许不填链接。
		// 填写时必须是以斜杠开头的站内链接。
		if nav.Link != nil && *nav.Link != "" {
			trimmed := strings.TrimSpace(*nav.Link)
			if trimmed == "" {
				nav.Link = nil
			} else if !isValidInternalURL(trimmed) {
				return fmt.Errorf("链接必须为内部路由（以/开头）")
			} else {
				nav.Link = &trimmed
			}
		} else {
			nav.Link = nil
		}
	default:
		return fmt.Errorf("不支持的链接类型: %s", nav.LinkType)
	}
	return nil
}

func (s *Service) fillLink(nav *model.Navigation, public bool) {
	switch nav.LinkType {
	case "project":
		if !public && nav.ProjectID != nil {
			slug := s.lookupProjectSlug(*nav.ProjectID)
			link := "/projects/" + slug
			nav.Link = &link
		}
	case "page":
		if nav.PageID != nil {
			var slug string
			if !public {
				slug = s.lookupPageSlug(*nav.PageID)
			} else if nav.Page != nil {
				slug = nav.Page.Slug
			}
			link := "/pages/" + slug
			nav.Link = &link
		}
	case "category":
		nav.Link = nil
		if nav.Category != nil && nav.Category.Status == model.ProjectCategoryPublished {
			link := "/projects/category/" + nav.Category.Slug
			nav.Link = &link
		}
	}
}

func (s *Service) fillLinks(items []model.Navigation, public bool) error {
	ids := make([]uint64, 0)
	for _, item := range items {
		if item.LinkType == "category" && item.CategoryID != nil {
			ids = append(ids, *item.CategoryID)
		}
	}
	categories := make(map[uint64]*model.ProjectCategory)
	if len(ids) > 0 {
		rows, err := s.categoryRepo.FindByIDs(ids)
		if err != nil {
			return fmt.Errorf("load navigation categories: %w", err)
		}
		for i := range rows {
			categories[rows[i].ID] = &rows[i]
		}
	}
	for i := range items {
		item := &items[i]
		if item.LinkType == "category" && item.CategoryID != nil {
			item.Category = categories[*item.CategoryID]
		}
		s.fillLink(item, public)
		if public {
			item.Page = nil // 关联页面仅用于生成链接，不进入导航响应。
		}
	}
	return nil
}

// slugCache 缓存已查出的路径，避免遍历导航树时重复查库。
var (
	projectSlugMu    sync.RWMutex
	projectSlugCache = map[uint64]string{}
	pageSlugMu       sync.RWMutex
	pageSlugCache    = map[uint64]string{}
)

func (s *Service) lookupProjectSlug(id uint64) string {
	projectSlugMu.RLock()
	if slug, ok := projectSlugCache[id]; ok {
		projectSlugMu.RUnlock()
		return slug
	}
	projectSlugMu.RUnlock()

	p, err := s.projectRepo.FindByID(id)
	if err != nil {
		logging.Logger.Warn("nav: failed to lookup project slug", "id", id, "error", err)
		return ""
	}

	projectSlugMu.Lock()
	projectSlugCache[p.ID] = p.Slug
	projectSlugMu.Unlock()

	return p.Slug
}

func (s *Service) lookupPageSlug(id uint64) string {
	pageSlugMu.RLock()
	if slug, ok := pageSlugCache[id]; ok {
		pageSlugMu.RUnlock()
		return slug
	}
	pageSlugMu.RUnlock()

	p, err := s.pageRepo.FindByID(id)
	if err != nil {
		logging.Logger.Warn("nav: failed to lookup page slug", "id", id, "error", err)
		return ""
	}

	pageSlugMu.Lock()
	pageSlugCache[p.ID] = p.Slug
	pageSlugMu.Unlock()

	return p.Slug
}

// CountByProjectID 统计引用指定项目的导航项。
func (s *Service) CountByProjectID(projectID uint64) (int64, error) {
	return s.repo.CountByProjectID(projectID)
}

// CountByPageID 统计引用指定页面的导航项。
func (s *Service) CountByPageID(pageID uint64) (int64, error) {
	return s.repo.CountByPageID(pageID)
}

func (s *Service) getDepth(navID *uint64) (int, error) {
	if navID == nil {
		return 0, nil
	}
	depth := 0
	currentID := *navID
	for depth < 3 {
		nav, err := s.repo.FindByID(currentID)
		if err != nil {
			return 0, err
		}
		if nav.ParentID == nil {
			return depth + 1, nil
		}
		currentID = *nav.ParentID
		depth++
	}
	return depth, nil
}

// getSubtreeMaxDepth 计算以 nodeID 为根的子树最大相对深度。
// 叶子节点返回 1，有一层子节点返回 2，有孙节点返回 3。
func (s *Service) getSubtreeMaxDepth(nodeID uint64) (int, error) {
	children, err := s.repo.FindByParentID(nodeID)
	if err != nil {
		return 0, err
	}
	if len(children) == 0 {
		return 1, nil
	}
	maxChildDepth := 0
	for _, child := range children {
		childDepth, err := s.getSubtreeMaxDepth(child.ID)
		if err != nil {
			return 0, err
		}
		if childDepth > maxChildDepth {
			maxChildDepth = childDepth
		}
	}
	return 1 + maxChildDepth, nil
}

func (s *Service) isDescendantOf(parentID uint64, targetID uint64) bool {
	depth := 0
	currentID := parentID
	for depth < 3 {
		if currentID == targetID {
			return true
		}
		nav, err := s.repo.FindByID(currentID)
		if err != nil {
			return false
		}
		if nav.ParentID == nil {
			return false
		}
		currentID = *nav.ParentID
		depth++
	}
	return false
}

func isValidInternalURL(link string) bool {
	return strings.HasPrefix(link, "/") && !strings.Contains(link, "://")
}

func buildTree(items []model.Navigation, parentID *uint64) []model.Navigation {
	result := make([]model.Navigation, 0)
	for _, item := range items {
		matches := (parentID == nil && item.ParentID == nil) ||
			(parentID != nil && item.ParentID != nil && *item.ParentID == *parentID)
		if matches {
			item.Children = buildTree(items, &item.ID)
			result = append(result, item)
		}
	}
	return result
}
