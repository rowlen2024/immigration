//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  从写作疑问创建待补项并关联已核准来源
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// 只由已公开来源提供待核原文，不把未审核材料并入可引用结论。
func (cfg policySettings) researchMatch(terms []string, rows []model.PolicySource, now time.Time) (uint64, uint64, string) {
	best := 0
	var candidate, revision uint64
	var excerpt string
	for _, row := range rows {
		if !row.Enabled || !cfg.trustedURL(row.URL) || !source.Recent(row, now) {
			continue
		}
		title := evidence.Normalize(evidence.QuoteText(row.Title))
		for _, paragraph := range strings.Split(row.Material, "\n") {
			if len(paragraph) > 2400 {
				continue
			}
			value := evidence.Normalize(paragraph)
			// 标题仅作补充。正文须实际命中，而且不能用同一个词在标题
			// 和正文里各算一次来突破最低相关度。
			matches, bodyHits := 0, 0
			for _, word := range terms {
				if evidence.ContainsTerm(value, word) {
					bodyHits++
					matches++
				} else if evidence.ContainsTerm(title, word) {
					matches++
				}
			}
			score := matches + bodyHits
			if bodyHits > 0 && matches >= 2 && score > best && evidence.QuoteText(value) != title && evidence.Text(paragraph, 600) {
				candidate, revision, excerpt, best = row.ID, row.Revision, paragraph, score
			}
		}
	}
	return candidate, revision, excerpt
}

// QueueResearch 处理写作待补问题，不持久化原句、草稿或客户输入。仅记录命中公开来源的检索词及其出处。
// 完全无交集的请求只计数，具体未决事实仍由本次写作任务向编辑呈现。
func QueueResearch(repo *repository.PolicyRepo, questions []string) {
	if len(questions) == 0 {
		return
	}
	cfg, err := loadPolicySettings(repo, false)
	if err != nil {
		slog.Warn("读取政策待补来源配置失败")
		return
	}
	rows, err := repo.KnowledgeSources(false, nil)
	if err != nil {
		slog.Warn("查询政策待补来源失败")
		return
	}
	now := time.Now()
	seen := map[string]bool{}
	for _, question := range questions {
		terms := evidence.SearchTerms(evidence.Normalize(question))
		if len(terms) > 24 {
			terms = terms[:24]
		}
		id, rev, excerpt := cfg.researchMatch(terms, rows, now)
		public := evidence.Normalize(excerpt)
		for _, row := range rows {
			if row.ID == id {
				public += " " + evidence.Normalize(row.Title)
				break
			}
		}
		words := []string{}
		for _, term := range terms {
			if len(words) < 12 && evidence.ContainsTerm(public, term) && evidence.Text(term, 16) {
				words = append(words, term)
			}
		}
		slices.Sort(words)
		label := strings.Join(words, " · ")
		if label == "" || !evidence.Text(label, 240) {
			label = "未在官方原文中定位到可核依据"
		}
		if seen[label] {
			continue
		}
		seen[label] = true
		item := model.PolicyResearch{
			Question:       label,
			Fingerprint:    fmt.Sprintf("%x", sha256.Sum256([]byte(label))),
			SourceID:       id,
			SourceRevision: rev,
			Excerpt:        excerpt,
			Occurrences:    1,
			UpdatedAt:      now,
		}
		if err := repo.NoteResearch(&item); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// 选取后原文已变，不能把旧摘录写回待核清单。
				continue
			}
			slog.Warn("写入政策待补计数失败")
			return
		}
	}
}

func (s *Service) Research(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicyResearchItem], error) {
	out := dto.PolicyList[dto.PolicyResearchItem]{Items: []dto.PolicyResearchItem{}}
	r := s.repo.ForRequest(ctx)
	cfg, err := loadPolicySettings(r, false)
	if err != nil {
		return out, err
	}
	rows, total, err := r.ResearchResults(page, size)
	if err != nil {
		return out, err
	}
	out.Total = total
	now := time.Now()
	for _, row := range rows {
		item := dto.PolicyResearchItem{
			ID:          row.ID,
			Question:    row.Question,
			Occurrences: row.Occurrences,
			UpdatedAt:   row.UpdatedAt,
		}
		src := row.Source
		if row.SourceID != 0 && row.SourceRevision == src.Revision && src.Enabled && source.Recent(src, now) && cfg.trustedURL(src.URL) && evidence.Text(row.Excerpt, 600) {
			item.SourceID, item.SourceRevision, item.SourceTitle, item.URL, item.Excerpt = row.SourceID, row.SourceRevision, src.Title, src.URL, row.Excerpt
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}
func (s *Service) ResolveResearch(ctx context.Context, id uint64, n int) error {
	if n < 1 {
		return ai.ErrBadRequest
	}
	ok, err := s.repo.ForRequest(ctx).ResolveResearch(id, n)
	if err != nil {
		return err
	}
	if !ok {
		return ai.ErrConflict
	}
	return nil
}
