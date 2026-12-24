//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  从数据库已保存的页面准备只读审核任务
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// StartOriginalReview 在同一个请求内读齐原稿。预览完成后用户才可授权第一步模型调用。
func (s *Service) StartOriginalReview(ctx context.Context, uid, id uint64, req dto.OriginalReviewInput) (dto.OriginalReviewPreview, error) {
	var empty dto.OriginalReviewPreview
	if id == 0 || req.BaseRevision == "" || len(req.ProjectIDs) > 12 {
		return empty, ai.ErrBadRequest
	}
	for i, projectID := range req.ProjectIDs {
		if projectID == 0 || slices.Contains(req.ProjectIDs[:i], projectID) {
			return empty, ai.ErrBadRequest
		}
	}
	in := dto.WritingInput{
		Mode: "review", PageID: id, BaseRevision: req.BaseRevision, ClientRequestID: req.ClientRequestID,
		Reader: req.Reader, References: req.References, ProjectIDs: req.ProjectIDs,
	}
	if err := s.writingAccess(ctx, uid, in, nil); err != nil {
		return empty, err
	}
	page, err := s.deps.Page(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, ai.ErrNotFound
	}
	if err != nil {
		return empty, err
	}
	if page.ID != id || snapshot.Page(page) != req.BaseRevision {
		return empty, ai.ErrConflict
	}
	switch page.PageType {
	case "news":
		in.Scene = "seo-news"
	case "default":
		in.Scene = "seo-page"
	default:
		return empty, ai.ErrBadRequest
	}
	if strings.Trim(strings.TrimSpace(page.Slug), "/") == "about" {
		return empty, ai.ErrBadRequest
	}
	// 标题和正文要逐项覆盖，遇到敏感材料拒绝整篇送审。仅供 SEO 建议参考的字段沿用脱敏规则。
	if !seo.ValidMaterialText(page.Title, 255) || redactWritingField(page.Title) != strings.Join(strings.Fields(page.Title), " ") {
		return empty, ai.ErrBlocked
	}
	in.Subject = page.Title
	in.SEO = dto.WritingSEO{Title: redactWritingField(page.MetaTitle), Description: redactWritingField(page.MetaDescription)}
	parts, err := originalReviewParts(page.Content)
	if err != nil {
		return empty, err
	}
	if len(parts) == 0 {
		return empty, ai.ErrBlocked
	}
	in.PartCount, in.Budget, in.Blocks = len(parts), len(parts)+2, parts[0]
	if err := validateWritingInput(in); err != nil {
		return empty, err
	}
	flow, err := NewFlow(in.Mode, in.PartCount, in.Budget)
	if err != nil {
		return empty, err
	}
	// 私有副本在注册前收齐所有批次，客户端无法通过 /parts 替换待审内容。
	for part := 2; part <= in.PartCount; part++ {
		if err := flow.AddPart(flow.Revision, part); err != nil {
			return empty, err
		}
	}
	w := writingWork{fromDatabase: true, in: in, original: parts, candidate: make([][]dto.WritingBlock, len(parts))}
	// 不能与相同请求编号、相同首批材料的编辑器复审共享任务。
	task, err := s.registerWriting(ctx, uid, w, flow, snapshot.Digest([]any{"original-review", in}))
	if err != nil {
		return empty, err
	}
	if task.State == "cancelled" {
		return empty, ai.ErrConflict
	}
	return dto.OriginalReviewPreview{
		Task: task, Subject: in.Subject, BaseRevision: in.BaseRevision, SEO: in.SEO,
		Blocks: slices.Concat(parts...), PartCount: in.PartCount,
	}, nil
}
