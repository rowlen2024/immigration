//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 建议采用与页面事务
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
)

// allowsWritingFields 按生成结果核对可采用的搜索标题、描述或两项组合。
func allowsWritingFields(t *seoTask, fields []string) bool {
	if t.Saved || t.Flow.State != "done" || t.seo.Status != "suggested" {
		return false
	}
	title, description := slices.Contains(fields, "title"), slices.Contains(fields, "description")
	result := t.seo
	if title && containsOriginalMask(result.Suggestion.Title) || description && containsOriginalMask(result.Suggestion.Description) {
		return false
	}
	switch len(fields) {
	case 1:
		return title && result.Apply.Title.Allowed || description && result.Apply.Description.Allowed
	case 2:
		return title && description && result.Apply.Both.Allowed
	default:
		return false
	}
}

// VerifyWriting 复查当前材料与允许采用的字段，为本次选择签发凭证。
func (s *Service) VerifyWriting(ctx context.Context, uid uint64, id string, rev uint64, fields []string) (dto.WritingAdoption, error) {
	var empty dto.WritingAdoption
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	defer t.Unlock()
	if rev != t.Flow.Revision || !allowsWritingFields(t, fields) {
		return empty, ai.ErrConflict
	}
	if _, err := s.writingRun(ctx, t); err != nil {
		return empty, err
	}
	t.VerifiedUntil = s.deps.AdoptionTime().Add(15 * time.Minute)
	proof := dto.WritingAdoption{
		TaskID:           id,
		AdoptionRevision: uuid.NewString(),
		BaseRevision:     t.in.BaseRevision,
		Fields:           fields,
	}
	t.AdoptionDigest = snapshot.Digest(proof)
	return proof, nil
}

var writingVisibleURL = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s，。；！？、]+`)

// 与 seo-input.ts 的 redact 对齐。用于发送前安全检查和核对锁定版本的原值，
// 不得用脱敏后的相等代替新采用字段的逐字比对。
var writingRedactions = []*regexp.Regexp{
	regexp.MustCompile(`\p{Cf}`),
	writingVisibleURL,
	regexp.MustCompile(`(?i)[\w.+%-]{1,100}\s*[@＠]\s*[\w.-]+\.[a-z]{2,}`),
	regexp.MustCompile(`(?:\+?86[\s-]?)?1[3-9]\d[\s-]?\d{4}[\s-]?\d{4}|0\d{2,3}[-\s]?\d{7,8}|\+\d[\d ()-]{7,18}\d|\b\d{3}[\s-]\d{3}[\s-]\d{4}\b`),
	regexp.MustCompile(`(?i)(?:微信号?|wx|QQ号?|电话|手机号?|邮箱)\s*[:：]?\s*[\w.+@-]{5,}`),
}

func redactWritingField(normalized string) string {
	for _, rule := range writingRedactions {
		normalized = rule.ReplaceAllString(normalized, "")
	}
	return strings.Join(strings.Fields(normalized), " ")
}

func writingOriginalMatches(actual, expected, stored string) bool {
	normalized := strings.Join(strings.Fields(actual), " ")
	return normalized == expected || actual == stored && redactWritingField(normalized) == expected
}

// matchesPageVersion 核对采用后的标题、描述及未替换的原字段。
func (t *seoTask) matchesPageVersion(p *model.Page, fields []string, previous model.Page) bool {
	if p.PageType != writingPageType(t.in.Scene) || !writingOriginalMatches(p.Title, t.in.Subject, previous.Title) {
		return false
	}
	// 已采用的字段须逐字匹配，未采用的字段可保留锁定底稿中的原值。
	match := func(field, actual, suggested, preview, stored string) bool {
		if slices.Contains(fields, field) {
			return actual == suggested
		}
		return writingOriginalMatches(actual, preview, stored)
	}
	return match("title", p.MetaTitle, t.seo.Suggestion.Title, t.in.SEO.Title, previous.MetaTitle) &&
		match("description", p.MetaDescription, t.seo.Suggestion.Description, t.in.SEO.Description, previous.MetaDescription)
}

// SaveWritingPage 只处理携带凭证的请求，在同一事务中锁定底稿、保存页面并核对采用结果。
func (s *Service) SaveWritingPage(ctx context.Context, uid, id uint64, req dto.UpdatePageRequest) (*model.Page, error) {
	a := req.AIAdoption
	t, err := s.lockWriting(ctx, uid, a.TaskID)
	if err != nil {
		return nil, err
	}
	defer t.Unlock()
	// 仅完成的任务可签发凭证，摘要同时绑定复验通过的字段和页面版本。
	if t.in.Scene == "seo-category" || id != t.in.PageID || t.Saved ||
		snapshot.Digest(a) != t.AdoptionDigest || !s.deps.AdoptionTime().Before(t.VerifiedUntil) {
		return nil, ai.ErrConflict
	}
	if _, err := s.bindWritingRun(ctx, t); err != nil {
		return nil, err
	}
	var saved *model.Page
	err = s.deps.Transaction(ctx, func(pages Pages) error {
		var previous model.Page
		var err error
		if id == 0 {
			create := dto.CreatePageRequest(req)
			saved, err = pages.Create(&create)
		} else {
			// 版本以凭证为准。复用编辑事务的锁内原稿核对未采用字段。
			req.BaseRevision = a.BaseRevision
			saved, previous, err = pages.UpdateWithOriginal(id, req)
			if errors.Is(err, page.ErrPageConflict) || errors.Is(err, gorm.ErrRecordNotFound) {
				return ai.ErrConflict
			}
		}
		if err != nil {
			return err
		}
		if !t.matchesPageVersion(saved, a.Fields, previous) || !s.deps.AdoptionTime().Before(t.VerifiedUntil) {
			return ai.ErrConflict
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	t.Saved = true
	return saved, nil
}
