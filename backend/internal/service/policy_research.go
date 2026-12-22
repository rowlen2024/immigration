package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/source"
)

// 监测可读取整页；只有白名单校验通过的完整段落能送入模型。
// 有定位词时以其所在段落为中心，找不到时禁止静默替换成其他章节。
func policyModelExcerpt(raw, anchor string, scope policy.Scope) string {
	anchor = policyQuoteText(anchor)
	// 先检查全文。短文、同段重复或另一处在被过滤的段落里也不能跳过歧义检查。
	if anchor != "" {
		text := policyQuoteText(raw)
		if first := strings.Index(text, anchor); first < 0 || first != strings.LastIndex(text, anchor) {
			return ""
		}
	}
	if policyText(raw, sourceCharacters) {
		return raw
	}
	segments := strings.FieldsFunc(raw, func(c rune) bool { return c == '\n' || c == '\r' })
	terms := writingSearchTerms(writingNormalize(strings.Join([]string{scope.Jurisdiction, scope.Program, scope.Topic, scope.SubjectType}, " ")))
	// 无定位词时至少要命中适用范围，不能仅因为它是第一个安全段落就入模。
	pivot, best := -1, 0
	for i, s := range segments {
		if !policyText(s, sourceCharacters) {
			continue
		}
		if anchor != "" {
			if strings.Contains(policyQuoteText(s), anchor) {
				pivot = i
			}
			continue
		}
		value := writingNormalize(s)
		n := 0
		for _, term := range terms {
			if writingTerm(value, term) {
				n++
			}
		}
		if n > best {
			pivot, best = i, n
		}
	}
	if pivot < 0 {
		return ""
	}
	lo, hi := pivot, pivot+1
	used := utf8.RuneCountInString(segments[pivot])
	for distance := 1; distance < len(segments); distance++ {
		before, after := lo, hi
		for _, i := range []int{pivot - distance, pivot + distance} {
			if i < 0 || i >= len(segments) || i != lo-1 && i != hi {
				continue
			}
			segment := segments[i]
			cost := utf8.RuneCountInString(segment) + 1
			if used+cost > sourceCharacters || !policyText(segment, sourceCharacters) {
				continue
			}
			used += cost
			lo = min(lo, i)
			hi = max(hi, i+1)
		}
		if before == lo && after == hi {
			break
		}
	}
	material := strings.Join(segments[lo:hi], "\n")
	if !policyText(material, sourceCharacters) {
		return ""
	}
	return material
}

// 只由已公开来源提供待核原文，不把未审核材料并入可引用结论。
func (cfg policySettings) researchMatch(terms []string, rows []model.PolicySource, now time.Time) (uint64, uint64, string) {
	best := 0
	var candidate, revision uint64
	var excerpt string
	for _, row := range rows {
		if !row.Enabled || !cfg.trustedURL(row.URL) || !source.Recent(row, now) {
			continue
		}
		title := writingNormalize(policyQuoteText(row.Title))
		for _, paragraph := range strings.Split(row.Material, "\n") {
			if len(paragraph) > 2400 {
				continue
			}
			value := writingNormalize(paragraph)
			// 标题仅作补充。正文须实际命中，而且不能用同一个词在标题
			// 和正文里各算一次来突破最低相关度。
			matches, bodyHits := 0, 0
			for _, word := range terms {
				if writingTerm(value, word) {
					bodyHits++
					matches++
				} else if writingTerm(title, word) {
					matches++
				}
			}
			score := matches + bodyHits
			if bodyHits > 0 && matches >= 2 && score > best && policyQuoteText(value) != title && policyText(paragraph, 600) {
				candidate, revision, excerpt, best = row.ID, row.Revision, paragraph, score
			}
		}
	}
	return candidate, revision, excerpt
}

// 写作问题不持久化原句、草稿或客户输入。仅记录命中公开来源的检索词及其出处。
// 完全无交集的请求只计数，具体未决事实仍由本次写作任务向编辑呈现。
func (w *writingWork) queuePolicyResearch(repo *repository.PolicyRepo) {
	questions := w.researchQuestions()
	if len(questions) == 0 || repo == nil {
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
		terms := writingSearchTerms(writingNormalize(question))
		if len(terms) > 24 {
			terms = terms[:24]
		}
		id, rev, excerpt := cfg.researchMatch(terms, rows, now)
		public := writingNormalize(excerpt)
		for _, row := range rows {
			if row.ID == id {
				public += " " + writingNormalize(row.Title)
				break
			}
		}
		words := []string{}
		for _, term := range terms {
			if len(words) < 12 && writingTerm(public, term) && policyText(term, 16) {
				words = append(words, term)
			}
		}
		slices.Sort(words)
		label := strings.Join(words, " · ")
		if label == "" || !policyText(label, 240) {
			label = "未在官方原文中定位到可核依据"
		}
		if seen[label] {
			continue
		}
		seen[label] = true
		item := model.PolicyResearch{Question: label, Fingerprint: fmt.Sprintf("%x", sha256.Sum256([]byte(label))), SourceID: id, SourceRevision: rev, Excerpt: excerpt, Occurrences: 1, UpdatedAt: now}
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

func (s *PolicyService) Research(ctx context.Context, page, size int) (dto.PolicyList[dto.PolicyResearchItem], error) {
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
		item := dto.PolicyResearchItem{ID: row.ID, Question: row.Question, Occurrences: row.Occurrences, UpdatedAt: row.UpdatedAt}
		src := row.Source
		if row.SourceID != 0 && row.SourceRevision == src.Revision && src.Enabled && source.Recent(src, now) && cfg.trustedURL(src.URL) && policyText(row.Excerpt, 600) {
			item.SourceID, item.SourceRevision, item.SourceTitle, item.URL, item.Excerpt = row.SourceID, row.SourceRevision, src.Title, src.URL, row.Excerpt
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}
func (s *PolicyService) ResolveResearch(ctx context.Context, id uint64, n int) error {
	if n < 1 {
		return aiBadRequest
	}
	ok, err := s.repo.ForRequest(ctx).ResolveResearch(id, n)
	if err != nil {
		return err
	}
	if !ok {
		return aiConflict
	}
	return nil
}
