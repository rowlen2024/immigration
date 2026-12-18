package service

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

// MediaService handles business logic for media file metadata.
type MediaService struct {
	repo            repository.MediaRepository
	projectRepo     repository.ProjectRepository
	caseRepo        repository.CaseRepository
	pageRepo        repository.PageRepository
	lawyerRepo      repository.LawyerRepository
	testimonialRepo repository.TestimonialRepository
	homeConfigRepo  repository.HomeConfigRepository
	navRepo         repository.NavigationRepository
	deleteMu        sync.Mutex
}

// List returns paginated media entries.
func (s *MediaService) List(req dto.MediaListRequest) ([]model.Media, int64, error) {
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
func (s *MediaService) Upload(media *model.Media, context string) (*dto.MediaUploadResponse, error) {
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

// Delete preserves the explicit single-record delete action, even for linked media.
func (s *MediaService) Delete(id uint64) error {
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

// Imported filenames may contain spaces, commas or parentheses. These are
// ambiguous in srcset, CSS and plain text, so check every plausible end
// against registered names instead of cutting at the first separator.
var uploadPath = regexp.MustCompile(`/uploads/([^<>?#/\\]+)`)

// MarkReferencedFiles 在媒体清理和历史变体迁移时检查同一批业务引用。
func (s *MediaService) MarkReferencedFiles(refs map[string]bool) error {
	maxEncodedLen := 0
	for name := range refs {
		maxEncodedLen = max(maxEncodedLen, 3*len(name)) // each byte may be escaped as %XX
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

	// Any failed source makes the entire unused list unreliable.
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

	if s.navRepo != nil {
		items, err := s.navRepo.FindAll()
		if err != nil {
			return fmt.Errorf("scan navigation links: %w", err)
		}
		for _, item := range items {
			if item.Link != nil {
				add(*item.Link)
			}
		}
	}

	values, err := s.homeConfigRepo.FindAllConfigValues()
	if err != nil {
		return fmt.Errorf("scan home config: %w", err)
	}
	for _, raw := range values {
		// Decode escaped slashes and strings embedded in nested site settings.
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

// FindUnused returns non-deleted media whose original and registered variants are all unused.
func (s *MediaService) FindUnused() ([]model.Media, error) {
	media, _, err := s.repo.FindAll(repository.MediaFilter{})
	if err != nil {
		return nil, fmt.Errorf("failed to list media: %w", err)
	}
	unused := make([]model.Media, 0)
	if len(media) == 0 {
		return unused, nil
	}

	// Legacy rows can share a file. Keep both records out of automatic cleanup.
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

// CleanupUnused rechecks the submitted IDs against a fresh scan, independent of the preview.
func (s *MediaService) CleanupUnused(ids []uint64) (int, []string, error) {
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
