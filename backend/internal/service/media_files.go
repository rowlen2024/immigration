package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/model"
)

// The upload handler writes flat files under /uploads. Never turn an arbitrary
// URL or path into a deletion target by silently taking its basename.
func parseUploadURL(raw string) (*url.URL, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.HasPrefix(u.Path, "/uploads/") {
		return nil, "", errors.New("invalid upload URL")
	}
	name := strings.TrimPrefix(u.Path, "/uploads/")
	if !filepath.IsLocal(name) || name == "." || strings.ContainsAny(name, "/\\") {
		return nil, "", errors.New("invalid upload filename")
	}
	return u, name, nil
}

func mediaFilenames(m model.Media) ([]string, error) {
	_, original, err := parseUploadURL(m.URL)
	if err != nil {
		return nil, err
	}
	if m.Filename != "" && m.Filename != original {
		return nil, errors.New("inconsistent upload filename")
	}

	names := []string{original}
	if len(m.Variants) > 0 {
		var variants map[string]string
		if err := json.Unmarshal(m.Variants, &variants); err != nil {
			return nil, fmt.Errorf("decode media variants: %w", err)
		}
		for _, raw := range variants {
			_, name, err := parseUploadURL(raw)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names, nil
}

// Keep staging on the upload volume so each rename is local. A failed rename
// or database delete restores files already staged for this record.
func deleteMediaFiles(item model.Media, deleteRecord func(uint64) error) (err error) {
	names, err := mediaFilenames(item)
	if err != nil {
		return err
	}
	var stage string
	var moved []string
	committed := false
	defer func() {
		if stage == "" {
			return
		}
		for _, name := range moved {
			staged := filepath.Join(stage, name)
			if committed {
				if e := os.Remove(staged); e != nil {
					slog.Warn("media cleanup left staged file", "media_id", item.ID, "error", e)
				}
			} else {
				err = errors.Join(err, os.Rename(staged, filepath.Join("uploads", name)))
			}
		}
		if e := os.Remove(stage); e != nil {
			slog.Warn("media staging directory retained", "media_id", item.ID, "error", e)
		}
	}()

	for _, name := range names {
		path := filepath.Join("uploads", name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected regular upload file %s", name)
		}
		if stage == "" {
			stage, err = os.MkdirTemp("uploads", ".cleanup-*")
			if err != nil {
				return err
			}
		}
		if err := os.Rename(path, filepath.Join(stage, name)); err != nil {
			return err
		}
		moved = append(moved, name)
	}
	if err := deleteRecord(item.ID); err != nil {
		return fmt.Errorf("failed to delete media: %w", err)
	}
	committed = true
	return nil
}
