//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面公开展示、编辑与发布管理
//
//  Date: 2026-12-23
//  Author: mixlinker

package page

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/net/html"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/publicversion"
	"mygo-immigration/backend/internal/service/snapshot"
)

// Service 负责页面编辑和公开读取。
type Service struct {
	// repo 读写当前模块的数据。
	repo repository.PageEditRepository
	// navRepo 统计导航引用。
	navRepo repository.NavigationRepository
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// New 组装页面编辑、导航校验和官网版本查询。
func New(repo repository.PageEditRepository, nav repository.NavigationRepository, versions *repository.PublicVersionRepo) *Service {
	return &Service{
		repo:        repo,
		navRepo:     nav,
		versionRepo: versions,
	}
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:pages:list", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.PagesVersion(nil)
	})
	reg.Register("public:page:", func(key string) (repository.PublicVersion, error) {
		slug := publicversion.Slug(key, "public:page:")
		return s.versionRepo.PagesVersion(&slug)
	})
}

// GetBySlug 按完整路径读取已发布文章，并附上可见的关联项目。
func (s *Service) GetBySlug(slug string) (*dto.PageDetail, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	page, err := s.repo.FindBySlugPublished(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get page by slug: %w", err)
	}
	projects, err := s.repo.FindProjectsByPageID(page.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get page projects: %w", err)
	}
	detail := &dto.PageDetail{
		PageListItem: publicPageItem(*page),
		Projects:     projects,
	}
	detail.Content = media.DisplayRichText(page.Content)
	return detail, nil
}

// GetBySlugPreview 按路径预览页面，允许查看未发布内容。
func (s *Service) GetBySlugPreview(slug string) (*model.Page, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	page, err := s.repo.FindBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get page by slug: %w", err)
	}
	return pageForDisplay(page), nil
}

// pageForDisplay 基于页面副本整理标签与展示用图片，避免修改编辑原文。
func pageForDisplay(page *model.Page) *model.Page {
	detail := *page
	detail.Tags, _ = normalizePageTags(page.Tags)
	detail.Content = media.DisplayRichText(page.Content)
	return &detail
}

// GetRelatedBySlug 查询同一路径对应的关联页面卡片。
func (s *Service) GetRelatedBySlug(slug string) ([]dto.RelatedPage, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}

	pages, err := s.repo.FindRelatedBySlug(slug, 4)
	if err != nil {
		return nil, fmt.Errorf("failed to get related pages: %w", err)
	}
	return card.RelatedPages(pages), nil
}

// List 按筛选和分页条件查询后台页面。
func (s *Service) List(req dto.PageListRequest) ([]dto.AdminPage, int64, error) {
	pages, total, err := s.list(req, false)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.AdminPage, len(pages))
	for i, page := range pages {
		items[i] = adminPageItem(page)
	}
	return items, total, nil
}

// adminPageItem 先使用数据库底稿计算版本，再整理展示用的旧标签和封面变体。
func adminPageItem(page model.Page) dto.AdminPage {
	return dto.AdminPage{
		BaseRevision: snapshot.Page(page),
		Page:         pageListItem(page),
	}
}

// AuditSources 为待复查清单提供与后台列表一致的底稿和打开编辑器所需的位置。
func (s *Service) AuditSources(ids []uint64) ([]dto.PageAuditSource, error) {
	rows, err := s.repo.FindAuditSources(ids)
	if err != nil {
		return nil, err
	}
	items := make([]dto.PageAuditSource, len(rows))
	for i, row := range rows {
		items[i] = dto.PageAuditSource{
			AdminPage: adminPageItem(row.Page),
			Position:  row.Position,
		}
	}
	return items, nil
}

// ListPublic 按仓储排序返回全部已发布文章，沿用列表包含正文的契约。
func (s *Service) ListPublic() ([]dto.PageListItem, int64, error) {
	pages, total, err := s.list(dto.PageListRequest{}, true)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.PageListItem, len(pages))
	for i := range pages {
		items[i] = publicPageItem(pages[i])
	}
	return items, total, nil
}

// publicPageItem 复用标签和封面展示处理，显式选取列表与详情共用的公开字段。
func publicPageItem(page model.Page) dto.PageListItem {
	page = pageListItem(page)
	return dto.PageListItem{
		ID:                 page.ID,
		ProjectID:          page.ProjectID,
		Title:              page.Title,
		Slug:               page.Slug,
		Content:            page.Content,
		CoverImage:         page.CoverImage,
		Tags:               page.Tags,
		CoverImageVariants: page.CoverImageVariants,
		MetaTitle:          page.MetaTitle,
		MetaDescription:    page.MetaDescription,
		Template:           page.Template,
		PageType:           page.PageType,
		Status:             page.Status,
		SortOrder:          page.SortOrder,
		IsPinned:           page.IsPinned,
		CreatedAt:          page.CreatedAt,
		UpdatedAt:          page.UpdatedAt,
	}
}

// pageListItem 基于页面副本整理标签并填充封面图片变体。
func pageListItem(page model.Page) model.Page {
	page.Tags, _ = normalizePageTags(page.Tags)
	page.CoverImageVariants = media.ResolveImageVariants(page.CoverImage, media.UploadContextPageCover)
	return page
}

// list 按后台或公开范围查询页面。
func (s *Service) list(req dto.PageListRequest, public bool) ([]model.Page, int64, error) {
	pages, total, err := s.repo.FindAll(repository.PageFilter{
		Public:   public,
		PageType: req.PageType,
		Title:    req.Title,
		Status:   req.Status,
		Page:     req.Page,
		PerPage:  req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list pages: %w", err)
	}
	return pages, total, nil
}

// Search 检索匹配查询词的页面。
func (s *Service) Search(q string) ([]model.Page, error) {
	if q == "" {
		return nil, errors.New("search query is required")
	}

	pages, err := s.repo.Search(q)
	if err != nil {
		return nil, fmt.Errorf("failed to search pages: %w", err)
	}
	return pages, nil
}

// Create 创建页面并净化正文中的不安全 HTML。
func (s *Service) Create(req *dto.CreatePageRequest) (*model.Page, error) {
	if req == nil {
		return nil, errors.New("page is nil")
	}
	if req.Title == "" {
		return nil, errors.New("page title is required")
	}
	if req.Slug == "" {
		return nil, errors.New("page slug is required")
	}

	page := &model.Page{
		ProjectID:       req.ProjectID,
		Title:           req.Title,
		Slug:            req.Slug,
		Content:         req.Content,
		CoverImage:      req.CoverImage,
		Tags:            req.Tags,
		MetaTitle:       req.MetaTitle,
		MetaDescription: req.MetaDescription,
		Template:        req.Template,
		PageType:        req.PageType,
		Status:          req.Status,
		SortOrder:       req.SortOrder,
		IsPinned:        req.IsPinned,
	}

	var err error
	page.Tags, err = normalizePageTags(page.Tags)
	if err != nil {
		return nil, err
	}
	page.Content = media.SanitizeRichText(page.Content)
	if err := validatePagePublication(page); err != nil {
		return nil, err
	}
	if err := s.repo.Create(page); err != nil {
		return nil, fmt.Errorf("failed to create page: %w", err)
	}
	return page, nil
}

var (
	ErrPageConflict = errors.New("页面已更新，请重新核对最新稿件")
	ErrPageInput    = errors.New("页面参数有误")
)

// validatePagePublication 在保存净化后的正文或锁定底稿切换状态时，检查官网能否展示该稿件。
// 草稿可以暂时留空，存量异常页也必须能下架。
func validatePagePublication(page *model.Page) error {
	// MySQL 枚举可按不区分大小写的排序规则匹配。必须按接口枚举判断，避免绕过发布检查。
	switch page.Status {
	case "", "draft":
		return nil
	case "published":
	default:
		return fmt.Errorf("%w，页面状态无效", ErrPageInput)
	}
	switch page.Template {
	case "", "default", "fullwidth", "landing":
	default:
		return fmt.Errorf("%w，官网不支持该页面模板", ErrPageInput)
	}
	if strings.TrimSpace(page.Title) == "" {
		return fmt.Errorf("%w，发布前请填写标题", ErrPageInput)
	}
	// 富文本编辑器会为留空的正文生成段落和换行。独立图片或嵌入视频也可以作为正文。
	tokens := html.NewTokenizer(strings.NewReader(page.Content))
	video := false
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return fmt.Errorf("%w，发布前请填写正文", ErrPageInput)
		case html.TextToken:
			if strings.TrimSpace(string(tokens.Text())) != "" {
				return nil
			}
		case html.EndTagToken:
			if name, _ := tokens.TagName(); string(name) == "video" {
				video = false
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := tokens.TagName()
			tag := string(name)
			if tag == "video" {
				video = true
			} else if tag != "iframe" && tag != "img" && !(video && tag == "source") {
				continue
			}
			for more {
				key, value, next := tokens.TagAttr()
				if string(key) == "src" && strings.TrimSpace(string(value)) != "" {
					return nil
				}
				more = next
			}
		}
	}
}

// checkPageRevision 核对页面底稿版本，防止覆盖并发编辑。
func checkPageRevision(page model.Page, revision string) error {
	if snapshot.Page(page) != revision {
		return ErrPageConflict
	}
	return nil
}

// UpdateStatus 在行锁内再次核对底稿并校验发布条件。
func (s *Service) UpdateStatus(id uint64, req dto.UpdatePageStatusRequest) error {
	if id == 0 || strings.TrimSpace(req.BaseRevision) == "" || (req.Status != "draft" && req.Status != "published") {
		return fmt.Errorf("%w，状态或底稿版本无效", ErrPageInput)
	}
	return s.repo.UpdateStatus(id, req.Status, func(page model.Page) error {
		if err := checkPageRevision(page, req.BaseRevision); err != nil {
			return err
		}
		page.Status = req.Status
		return validatePagePublication(&page)
	})
}

// UpdateSEO 只修改锁内最新页面的搜索文案，沿用编辑事务维护政策复查标记。
func (s *Service) UpdateSEO(id uint64, revision, title, description string) error {
	_, err := s.repo.Edit(id, func(page *model.Page, _ repository.PageRepository, _ repository.NavigationRepository) error {
		if err := checkPageRevision(*page, revision); err != nil {
			return err
		}
		page.MetaTitle = title
		page.MetaDescription = description
		return nil
	})
	return err
}

// Update 在页面行锁内校验版本并保存，避免检查与写入之间被其他编辑覆盖。
func (s *Service) Update(id uint64, req dto.UpdatePageRequest) (*model.Page, error) {
	if id == 0 {
		return nil, errors.New("page id is required")
	}
	if strings.TrimSpace(req.BaseRevision) == "" {
		return nil, fmt.Errorf("%w，缺少底稿版本，请刷新页面后重新编辑", ErrPageInput)
	}
	return s.repo.Edit(id, func(page *model.Page, pages repository.PageRepository, nav repository.NavigationRepository) error {
		if err := checkPageRevision(*page, req.BaseRevision); err != nil {
			return err
		}
		if req.Slug != "" && req.Slug != page.Slug {
			other, err := pages.FindBySlug(req.Slug)
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil && other != nil && other.ID != id {
				return fmt.Errorf("%w，slug %s 已被使用", ErrPageInput, req.Slug)
			}
			count, err := nav.CountByPageID(id)
			if err != nil {
				return fmt.Errorf("failed to check navigation references: %w", err)
			}
			if count > 0 {
				return fmt.Errorf("%w，%d 个导航项引用了此页面，请先解除引用", ErrPageInput, count)
			}
			page.Slug = req.Slug
		}
		tags, err := normalizePageTags(req.Tags)
		if err != nil {
			return fmt.Errorf("%w，%v", ErrPageInput, err)
		}
		page.ProjectID = req.ProjectID
		page.Title = req.Title
		page.Content = media.SanitizeRichText(req.Content)
		page.CoverImage = req.CoverImage
		page.Tags = tags
		page.MetaTitle = req.MetaTitle
		page.MetaDescription = req.MetaDescription
		page.Template = req.Template
		page.PageType = req.PageType
		page.Status = req.Status
		page.SortOrder = req.SortOrder
		page.IsPinned = req.IsPinned
		return validatePagePublication(page)
	})
}

// Delete 删除指定编号的页面。
func (s *Service) Delete(id uint64) error {
	if id == 0 {
		return errors.New("page id is required")
	}
	count, err := s.navRepo.CountByPageID(id)
	if err != nil {
		return fmt.Errorf("failed to check navigation references: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("%d 个导航项引用了此页面，请先解除引用", count)
	}
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete page: %w", err)
	}
	return nil
}

// normalizePageTags 规范展示标签并去重。
func normalizePageTags(tags []string) ([]string, error) {
	normalized := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if len([]rune(tag)) > 50 {
			return nil, errors.New("page tag cannot exceed 50 characters")
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}
	if len(normalized) > 10 {
		return nil, errors.New("page tags cannot exceed 10")
	}
	return normalized, nil
}
