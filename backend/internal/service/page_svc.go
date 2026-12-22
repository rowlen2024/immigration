package service

import (
	"errors"
	"fmt"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"golang.org/x/net/html"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service/snapshot"
)

// PageService handles business logic for content pages.
type PageService struct {
	repo        repository.PageEditRepository
	navRepo     repository.NavigationRepository
	versionRepo *repository.PublicVersionRepo
}

// NewPageService creates a new PageService with the given dependencies.
func NewPageService(repo repository.PageEditRepository, navRepo repository.NavigationRepository) *PageService {
	return &PageService{repo: repo, navRepo: navRepo}
}

func (s *PageService) RegisterPublicVersions(reg *PublicVersionRegistry) {
	reg.Register("public:pages:list", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.PagesVersion(nil)
	})
	reg.Register("public:page:", func(key string) (repository.PublicVersion, error) {
		slug := publicSlug(key, "public:page:")
		return s.versionRepo.PagesVersion(&slug)
	})
}

// GetBySlug 按完整路径读取已发布文章，并附上可见的关联项目。
func (s *PageService) GetBySlug(slug string) (*dto.PageDetail, error) {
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
	detail.Content = displayRichText(page.Content)
	return detail, nil
}

// GetBySlugPreview returns a page by slug regardless of status.
func (s *PageService) GetBySlugPreview(slug string) (*model.Page, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	page, err := s.repo.FindBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get page by slug: %w", err)
	}
	return pageForDisplay(page), nil
}

func pageForDisplay(page *model.Page) *model.Page {
	detail := *page
	detail.Tags, _ = normalizePageTags(page.Tags)
	detail.Content = displayRichText(page.Content)
	return &detail
}

func (s *PageService) GetRelatedBySlug(slug string) ([]dto.RelatedPage, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}

	pages, err := s.repo.FindRelatedBySlug(slug, 4)
	if err != nil {
		return nil, fmt.Errorf("failed to get related pages: %w", err)
	}
	return relatedPageCards(pages), nil
}

func relatedPageCards(pages []model.Page) []dto.RelatedPage {
	items := make([]dto.RelatedPage, 0, len(pages))
	for _, page := range pages {
		items = append(items, dto.RelatedPage{
			ID:                 page.ID,
			Title:              page.Title,
			Slug:               page.Slug,
			CoverImage:         page.CoverImage,
			CoverImageVariants: ResolveImageVariants(page.CoverImage, UploadContextPageCover),
			CreatedAt:          page.CreatedAt,
		})
	}
	return items
}

// List returns pages with optional filtering and pagination.
func (s *PageService) List(req dto.PageListRequest) ([]dto.AdminPage, int64, error) {
	pages, total, err := s.list(req, false)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.AdminPage, len(pages))
	for i, page := range pages {
		// 必须使用数据库底稿计算版本，旧标签整理和封面变体均属于展示处理。
		items[i] = dto.AdminPage{BaseRevision: snapshot.Page(page), Page: pageListItem(page)}
	}
	return items, total, nil
}

// ListPublic 按仓储排序返回全部已发布文章，沿用列表包含正文的契约。
func (s *PageService) ListPublic() ([]dto.PageListItem, int64, error) {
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

func pageListItem(page model.Page) model.Page {
	page.Tags, _ = normalizePageTags(page.Tags)
	page.CoverImageVariants = ResolveImageVariants(page.CoverImage, UploadContextPageCover)
	return page
}

func (s *PageService) list(req dto.PageListRequest, public bool) ([]model.Page, int64, error) {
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

// Search returns pages matching a search query.
func (s *PageService) Search(q string) ([]model.Page, error) {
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
func (s *PageService) Create(req *dto.CreatePageRequest) (*model.Page, error) {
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
	page.Content = SanitizeRichText(page.Content)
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

func checkPageRevision(page model.Page, revision string) error {
	if snapshot.Page(page) != revision {
		return ErrPageConflict
	}
	return nil
}

func (s *PageService) UpdateStatus(id uint64, req dto.UpdatePageStatusRequest) error {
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

// Update 在页面行锁内校验版本并保存，避免检查与写入之间被其他编辑覆盖。
func (s *PageService) Update(id uint64, req dto.UpdatePageRequest) (*model.Page, error) {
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
			if nav != nil {
				count, err := nav.CountByPageID(id)
				if err != nil {
					return fmt.Errorf("failed to check navigation references: %w", err)
				}
				if count > 0 {
					return fmt.Errorf("%w，%d 个导航项引用了此页面，请先解除引用", ErrPageInput, count)
				}
			}
			page.Slug = req.Slug
		}
		tags, err := normalizePageTags(req.Tags)
		if err != nil {
			return fmt.Errorf("%w，%v", ErrPageInput, err)
		}
		page.ProjectID = req.ProjectID
		page.Title = req.Title
		page.Content = SanitizeRichText(req.Content)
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

// Delete removes a page by ID.
func (s *PageService) Delete(id uint64) error {
	if id == 0 {
		return errors.New("page id is required")
	}
	if s.navRepo != nil {
		count, err := s.navRepo.CountByPageID(id)
		if err != nil {
			return fmt.Errorf("failed to check navigation references: %w", err)
		}
		if count > 0 {
			return fmt.Errorf("%d 个导航项引用了此页面，请先解除引用", count)
		}
	}
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete page: %w", err)
	}
	return nil
}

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
