//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  媒体资料管理与引用检查
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// Service 管理媒体文件及其业务引用。
type Service struct {
	// repo 读写媒体原件和变体登记信息。
	repo repository.MediaRepository
	// projectRepo 查询项目展示使用的图片。
	projectRepo repository.ProjectRepository
	// caseRepo 查询案例展示使用的图片。
	caseRepo repository.CaseRepository
	// pageRepo 查询页面封面与正文。
	pageRepo repository.PageRepository
	// lawyerRepo 查询律师照片。
	lawyerRepo repository.LawyerRepository
	// testimonialRepo 查询客户评价中的图片。
	testimonialRepo repository.TestimonialRepository
	// homeConfigRepo 查询首页配置中的图片。
	homeConfigRepo repository.HomeConfigRepository
	// navRepo 查询导航引用。
	navRepo repository.NavigationRepository
	// deleteMu 保证单个服务中的删除与批量清理串行执行。
	deleteMu sync.Mutex
}

// New 绑定媒体管理和引用检查所需的各业务仓储。
func New(repo *repository.Repository) *Service {
	return &Service{
		repo:            repo.Media,
		projectRepo:     repo.Project,
		caseRepo:        repo.Case,
		pageRepo:        repo.Page,
		lawyerRepo:      repo.Lawyer,
		testimonialRepo: repo.Testimonial,
		homeConfigRepo:  repo.HomeConfig,
		navRepo:         repo.Nav,
	}
}

// List 按关键词与分页参数查询媒体条目。
func (s *Service) List(req dto.MediaListRequest) ([]model.Media, int64, error) {
	media, total, err := s.repo.FindAll(repository.MediaFilter{
		Search:  req.Search,
		Page:    req.Page,
		PerPage: req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list media: %w", err)
	}
	return media, total, nil
}

// Upload 只从已保存的原图生成 WebP。媒体库继续保存规格名到 URL 的映射。
func (s *Service) Upload(media *model.Media, context string) (*dto.MediaUploadResponse, error) {
	if media == nil || media.Filename == "" || media.URL == "" {
		return nil, errors.New("missing media file")
	}
	response := &dto.MediaUploadResponse{Media: media}
	var variants map[string]string
	if supportsImageSize(media.Filename) {
		if size, ok := uploadImageSize(media.Filename); ok {
			response.Width, response.Height = size.width, size.height
		}
	}
	if SupportsImageVariants(media.Filename) {
		base := strings.TrimSuffix(media.Filename, filepath.Ext(media.Filename))
		var err error
		variants, err = GenerateVariantsForContext(filepath.Join("uploads", media.Filename), base, context)
		if err != nil {
			slog.Warn("WebP generation failed, keeping original", "file", media.Filename, "error", err)
		}
	}
	media.Variants, _ = json.Marshal(variants)
	if err := s.repo.Create(media); err != nil {
		// 上传使用独占创建的文件名。只移除本次实际生成的文件，避免遗留未登记的原图或变体。
		names, namesErr := mediaFilenames(*media)
		err = errors.Join(err, namesErr)
		for _, name := range names {
			err = errors.Join(err, os.Remove(filepath.Join("uploads", name)))
		}
		return nil, fmt.Errorf("failed to save media metadata: %w", err)
	}
	return response, nil
}

// Delete 允许用户明确删除单条媒体记录，即使该媒体仍被引用。
func (s *Service) Delete(id uint64) error {
	if id == 0 {
		return errors.New("media id is required")
	}
	s.deleteMu.Lock()
	defer s.deleteMu.Unlock()

	m, err := s.repo.FindByID(id)
	if err != nil {
		return fmt.Errorf("media not found: %w", err)
	}
	return deleteMediaFiles(*m, s.repo.Delete)
}

// uploadPath 提取可能含空格、逗号或括号的上传路径。解析 srcset、CSS 和纯文本时，
// 逐个核对可能的结尾与已登记文件名，避免在第一个分隔符处截断真实文件名。
var uploadPath = regexp.MustCompile(`/uploads/([^<>?#/\\]+)`)

// MarkReferencedFiles 在媒体清理和历史变体迁移时检查同一批业务引用。
func (s *Service) MarkReferencedFiles(refs map[string]bool) error {
	maxEncodedLen := 0
	for name := range refs {
		maxEncodedLen = max(maxEncodedLen, 3*len(name)) // 单个字节编码为 %XX 后最多占三个字符。
	}
	add := func(value string) {
		for _, match := range uploadPath.FindAllStringSubmatch(html.UnescapeString(value), -1) {
			path := match[1]
			for end := 1; end <= min(len(path), maxEncodedLen); end++ {
				if end < len(path) && strings.IndexByte("\"' \t\r\n\f,()", path[end]) < 0 {
					continue
				}
				name, err := url.PathUnescape(path[:end])
				if err != nil {
					name = path[:end]
				}
				if _, known := refs[name]; known {
					refs[name] = true
				}
				// 批量转换会同时保护大小写不敏感的挂载卷，候选键统一为小写。
				if key := strings.ToLower(name); key != name {
					if _, known := refs[key]; known {
						refs[key] = true
					}
				}
			}
		}
	}

	// 任一引用来源读取失败时，不能将该媒体判定为未使用。
	for _, source := range []struct {
		name string
		load func() ([]string, error)
	}{
		{"projects.cover_image", s.projectRepo.FindAllCoverImages},
		{"cases.photo_url", s.caseRepo.FindAllPhotoURLs},
		{"pages.cover_image", s.pageRepo.FindAllCoverImages},
		{"lawyers.photo_url", s.lawyerRepo.FindAllPhotoURLs},
		{"testimonials.avatar_url", s.testimonialRepo.FindAllAvatarURLs},
		{"cases.content", s.caseRepo.FindAllContents},
		{"pages.content", s.pageRepo.FindAllContents},
	} {
		values, err := source.load()
		if err != nil {
			return fmt.Errorf("scan %s: %w", source.name, err)
		}
		for _, value := range values {
			add(value)
		}
	}

	items, err := s.navRepo.FindAll()
	if err != nil {
		return fmt.Errorf("scan navigation links: %w", err)
	}
	for _, item := range items {
		if item.Link != nil {
			add(*item.Link)
		}
	}

	values, err := s.homeConfigRepo.FindAllConfigValues()
	if err != nil {
		return fmt.Errorf("scan home config: %w", err)
	}
	for _, raw := range values {
		// 从嵌套的网站配置中解析转义的斜杠和字符串。
		if !json.Valid(raw) {
			return errors.New("invalid home config JSON")
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		for {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("decode home config: %w", err)
			}
			if value, ok := token.(string); ok {
				add(value)
			}
		}
	}
	return nil
}

// FindUnused 查找原件及所有已登记变体均未被使用的媒体。
func (s *Service) FindUnused() ([]model.Media, error) {
	media, _, err := s.repo.FindAll(repository.MediaFilter{})
	if err != nil {
		return nil, fmt.Errorf("failed to list media: %w", err)
	}
	unused := make([]model.Media, 0)
	if len(media) == 0 {
		return unused, nil
	}

	// 历史记录可能共用一个文件，自动清理时需要同时保留这些记录。
	files := make([][]string, len(media))
	refs := make(map[string]bool)
	for i, item := range media {
		names, err := mediaFilenames(item)
		if err != nil {
			return nil, fmt.Errorf("scan media %d: %w", item.ID, err)
		}
		files[i] = names
		for _, name := range names {
			_, shared := refs[name]
			refs[name] = shared
		}
	}
	if err := s.MarkReferencedFiles(refs); err != nil {
		return nil, err
	}
	for i, names := range files {
		if !slices.ContainsFunc(names, func(name string) bool { return refs[name] }) {
			unused = append(unused, media[i])
		}
	}
	return unused, nil
}

// CleanupUnused 重新扫描引用后清理指定媒体，避免依赖过时预览。
func (s *Service) CleanupUnused(ids []uint64) (int, []string, error) {
	if len(ids) == 0 {
		return 0, nil, nil
	}
	s.deleteMu.Lock()
	defer s.deleteMu.Unlock()

	unused, err := s.FindUnused()
	if err != nil {
		return 0, nil, err
	}
	candidates := make(map[uint64]model.Media, len(unused))
	for _, item := range unused {
		candidates[item.ID] = item
	}

	var deleted int
	var failed []string
	for _, id := range ids {
		item, ok := candidates[id]
		if !ok {
			failed = append(failed, fmt.Sprintf("id=%d: 媒体不存在或仍被引用", id))
			continue
		}
		delete(candidates, id)
		if err := deleteMediaFiles(item, s.repo.DeleteByIDPermanently); err != nil {
			failed = append(failed, fmt.Sprintf("id=%d: %v", id, err))
			continue
		}
		deleted++
	}
	return deleted, failed, nil
}
