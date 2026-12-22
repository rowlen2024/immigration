package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	"mygo-immigration/backend/internal/seo"
)

type CategoryPreview struct {
	Revision string                `json:"context_revision"`
	Items    []seo.ProjectMaterial `json:"items"`
	Partial  bool                  `json:"partial"`
}

// Rebuild from the published projection on each request. A revision only
// identifies the preview and never grants access to a project.
func (s *AIService) CategoryPreview(ctx context.Context, uid, id uint64) (CategoryPreview, error) {
	const maxProjects = 12
	out := CategoryPreview{Items: []seo.ProjectMaterial{}}
	if id == 0 {
		return out, aiBadRequest
	}
	rows, found, err := s.repo.ForRequest(ctx).CategoryMaterials(id, maxProjects)
	if err != nil {
		return out, err
	}
	if !found {
		return out, &AIError{
			Code:    404,
			Message: "项目类目不存在",
		}
	}
	var ids []uint64
	size := 0
	for i, row := range rows {
		if i == maxProjects {
			out.Partial = true
			break
		}
		p := seo.ProjectMaterial{Ref: "P" + strconv.Itoa(i+1), Name: row.Name, Country: row.Country, Tagline: row.Tagline, TargetCrowd: row.TargetCrowd}
		if !p.Safe() {
			out.Partial = true
			continue
		}
		size += utf8.RuneCountInString(p.Text())
		if size > 2400 {
			out.Partial = true
			break
		}
		ids = append(ids, row.ID)
		out.Items = append(out.Items, p)
	}
	data, err := json.Marshal([]any{uid, id, ids, out})
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(data)
	out.Revision = hex.EncodeToString(digest[:])
	return out, nil
}
