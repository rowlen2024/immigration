//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  为编辑提供 SEO 类目材料和预览版本
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

// 每次从已发布投影重建材料，预览版本仅标识内容，不能替代项目访问权限。
func (s *Service) CategoryPreview(ctx context.Context, uid, id uint64) (ai.CategoryPreview, error) {
	const maxProjects = 12
	out := ai.CategoryPreview{Items: []seo.ProjectMaterial{}}
	if id == 0 {
		return out, ai.ErrBadRequest
	}
	rows, found, err := s.repo.ForRequest(ctx).CategoryMaterials(id, maxProjects)
	if err != nil {
		return out, err
	}
	if !found {
		return out, &ai.Error{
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
		p := seo.ProjectMaterial{
			Ref:         "P" + strconv.Itoa(i+1),
			Name:        row.Name,
			Country:     row.Country,
			Tagline:     row.Tagline,
			TargetCrowd: row.TargetCrowd,
		}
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
