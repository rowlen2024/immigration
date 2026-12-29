//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 权限、底稿版本与类目项目材料复核
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/snapshot"
)

// ErrDenied 表示当前账号或权限不再符合任务要求。
var ErrDenied = &ai.Error{
	Code:    403,
	Message: "当前账号无权执行此任务",
}

func writingPageType(scene string) string {
	switch scene {
	case "seo-page":
		return "default"
	case "seo-news":
		return "news"
	}
	return ""
}

func writingInput(in dto.WritingInput) seo.Input {
	return seo.Input{
		PageType:    writingPageType(in.Scene),
		Subject:     in.Subject,
		Title:       in.SEO.Title,
		Description: in.SEO.Description,
		Body:        in.SEO.Body,
		Extra:       &seo.Materials{},
	}
}

// validateWritingInput 在创建任务时核对页面或类目绑定及待发送的纯文字。
func validateWritingInput(in dto.WritingInput) error {
	if _, err := uuid.Parse(in.ClientRequestID); err != nil || len(in.ClientRequestID) != 36 ||
		(in.PageID == 0) != (in.BaseRevision == "") || (in.CategoryID == 0) != (in.ContextRevision == "") ||
		in.Scene == "seo-category" && in.PageID != 0 || in.Scene != "seo-category" && in.CategoryID != 0 {
		return ai.ErrBadRequest
	}
	if err := ai.ValidateInput(writingInput(in), in.Scene); err != nil {
		return err
	}
	// 纠错占位符和编辑器预览应已去除的联系方式不能作为 SEO 材料。
	text := strings.Join([]string{in.Subject, in.SEO.Title, in.SEO.Description, in.SEO.Body}, "\n")
	if containsOriginalMask(text) || redactWritingField(text) != strings.Join(strings.Fields(text), " ") {
		return ai.ErrBlocked
	}
	return nil
}

// writingAccess 按当前场景复查账号和内容操作权限。
func (s *Service) writingAccess(ctx context.Context, uid uint64, in dto.WritingInput) error {
	if uid == 0 || !s.deps.ActiveUser(ctx, uid) {
		return ErrDenied
	}
	codes, err := s.deps.Permissions(uid)
	if err != nil {
		return err
	}
	needs := []string{"ai:seo"}
	if in.Scene == "seo-category" {
		needs = append(needs, "projects:write")
	} else {
		needs = append(needs, "pages:write")
	}
	if in.PageID != 0 {
		needs = append(needs, "pages:read")
	}
	if in.CategoryID != 0 {
		needs = append(needs, "projects:read")
	}
	for _, code := range needs {
		if !slices.Contains(codes, code) {
			return ErrDenied
		}
	}
	return nil
}

// WritingPageRevision 读取已授权页面的底稿版本和更新时间。
func (s *Service) WritingPageRevision(ctx context.Context, uid, id uint64) (map[string]any, error) {
	if err := s.writingAccess(ctx, uid, dto.WritingInput{
		PageID: id,
	}); err != nil {
		return nil, err
	}
	page, err := s.deps.Page(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ai.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"base_revision": snapshot.Page(*page),
		"updated_at":    page.UpdatedAt,
	}, nil
}

// writingRun 在任务创建、查询、推进及签发凭证时复核当前底稿与生成条件。
func (s *Service) writingRun(ctx context.Context, t *seoTask) (ai.Run, error) {
	if t.in.PageID != 0 {
		p, err := s.deps.Page(ctx, t.in.PageID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ai.Run{}, ai.ErrConflict
		}
		if err != nil {
			return ai.Run{}, err
		}
		if snapshot.Page(*p) != t.in.BaseRevision {
			return ai.Run{}, ai.ErrConflict
		}
	}
	return s.bindWritingRun(ctx, t)
}

// bindWritingRun 核对模型连接、技能和类目材料，页面保存时由编辑事务核对底稿。
func (s *Service) bindWritingRun(ctx context.Context, t *seoTask) (ai.Run, error) {
	var run ai.Run
	var projects ai.CategoryPreview
	if t.in.CategoryID != 0 {
		preview, err := s.deps.Category(ctx, t.owner, t.in.CategoryID)
		if err != nil {
			return run, err
		}
		if preview.Revision != t.in.ContextRevision {
			return run, ai.ErrConflict
		}
		projects = preview
	}
	settings, err := s.deps.Models.Settings(ctx)
	if err != nil {
		return run, err
	}
	if !settings.Enabled {
		return run, ai.ErrDisabled
	}
	versions, err := s.deps.Models.Skills(ctx, skills.SEO())
	if err != nil {
		return run, err
	}
	stamp := snapshot.Digest([]any{ai.Target(settings), settings.Model, settings.UseProxy, settings.TokenCipher, versions, projects})
	if t.stamp != [32]byte{} && stamp != t.stamp {
		return run, ai.ErrConflict
	}
	t.stamp = stamp
	input := writingInput(t.in)
	input.Extra.Projects = projects.Items
	input.Extra.Partial = projects.Partial
	return ai.Run{
		Call: ai.Call{
			User:     t.owner,
			Kind:     "suggest",
			Scene:    t.in.Scene,
			Settings: settings,
		},
		Input:  input,
		Common: versions[skills.Common],
		Skill:  versions[skills.Optimization],
	}, nil
}
