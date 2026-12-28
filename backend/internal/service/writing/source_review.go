//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  关联上轮待核问题，按当前正文批次重新定位
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

// 只快照上轮问题，不继承依据、通过状态、采用凭证或更早的任务链。
type reviewFeedback struct {
	requiresProjects bool
	issues           []string
	original         []dto.WritingBlock
	pending          []dto.WritingCheck
	rewritten        map[string]bool
	overview         []string
	// 下标 0 存放标题和无法精确定位的问题，其余按当前批次编号分组。
	byPart [][]feedbackGroup
}

type feedbackGroup struct {
	Status string   `json:"status"`
	Reason string   `json:"reason"`
	Refs   []string `json:"refs,omitempty"`
	// 候选稿和原稿的分句可能不同。旧位置只供追溯，不能当作现稿位置。
	Previous []string `json:"previous_refs,omitempty"`
}

func (s *Service) reviewSource(ctx context.Context, uid uint64, in dto.WritingInput) (*reviewFeedback, error) {
	ref := in.SourceReview
	t, err := s.lockWriting(ctx, uid, ref.TaskID)
	if err != nil {
		return nil, err
	}
	defer t.Unlock()
	w := &t.Work
	if t.Flow.State != "needs_review" || strconv.FormatUint(t.Flow.Revision, 10) != ref.Revision ||
		w.in.PageID != in.PageID || w.in.Scene != in.Scene || w.in.BaseRevision != in.BaseRevision ||
		w.in.Mode != "optimize" && w.in.Mode != "review" || len(w.original) == 0 ||
		in.Mode == "optimize" && strings.Join(strings.Fields(w.in.Subject), " ") != strings.Join(strings.Fields(in.Subject), " ") {
		return nil, ai.ErrConflict
	}
	f := &reviewFeedback{
		requiresProjects: len(w.in.ProjectIDs) != 0 || w.feedback != nil && w.feedback.requiresProjects,
		original:         slices.Concat(w.original...),
	}
	view := writingView(t)
	for _, issue := range view.Issues {
		f.issues = appendDistinct(f.issues, issue)
	}
	// 待核候选从未填入原稿。若上轮改写过该段，回到原稿只能定位到块。
	f.rewritten = make(map[string]bool)
	for i, batch := range w.candidate {
		for j, b := range batch {
			f.rewritten[b.ID] = b.Text != w.original[i][j].Text
		}
	}
	for _, c := range view.Checks {
		if c.Status != "unverified" && c.Status != "incomplete" {
			continue
		}
		c.EvidenceIDs, c.Quote = nil, ""
		f.pending = append(f.pending, c)
	}
	if len(f.issues) == 0 && len(f.pending) == 0 {
		if t.Reason == "" {
			return nil, ai.ErrConflict
		}
		f.issues = []string{t.Reason}
	}
	f.prepareOverview()
	return f, nil
}

// 策划仅需要短检索线索，正文修订与复审始终使用分批后的完整问题。
func (f *reviewFeedback) prepareOverview() {
	remaining := 2000
	hint := func(reason string) {
		if n := utf8.RuneCountInString(reason); n > 0 && n <= remaining && !slices.Contains(f.overview, reason) {
			f.overview = append(f.overview, reason)
			remaining -= n
		}
	}
	for _, issue := range f.issues {
		hint(issue)
	}
	for _, c := range f.pending {
		hint(c.Reason)
	}
}

type feedbackBlock struct {
	part       int
	id, text   string
	start, end int
}

// 排版空白可以变化，但不能把两个英文单词或两个数字拼成一个。
var feedbackToken = regexp.MustCompile(`[\p{Latin}\p{N}]+`)

// 前后两版编辑稿的编号、换行、分块和分批可以不同。拼接可见文字，
// 按区间对齐，避免重复段落或跨批拆段时用旧编号误改另一段。
func feedbackLayout(parts [][]dto.WritingBlock) (string, []feedbackBlock) {
	var text strings.Builder
	var layout []feedbackBlock
	for i, part := range parts {
		for _, b := range part {
			start := text.Len()
			text.WriteString(strings.Join(strings.Fields(b.Text), ""))
			layout = append(layout, feedbackBlock{i + 1, b.ID, b.Text, start, text.Len()})
		}
	}
	return text.String(), layout
}

// 手改后只沿用前后均唯一、文字完全相同的段落，其余作为全篇待核线索。
func uniqueFeedbackBlocks(rows []feedbackBlock) map[string]feedbackBlock {
	unique := make(map[string]feedbackBlock)
	for _, b := range rows {
		if _, exists := unique[b.text]; exists {
			unique[b.text] = feedbackBlock{}
		} else {
			unique[b.text] = b
		}
	}
	return unique
}

// 一个长段可能被编辑器拆到不同批次。按原来每句的区间只分发给相交的块。
func feedbackTargets(old, current []feedbackBlock, edited bool, rewritten map[string]bool) map[string][]feedbackBlock {
	targets := make(map[string][]feedbackBlock)
	if edited {
		before, after := uniqueFeedbackBlocks(old), uniqueFeedbackBlocks(current)
		for text, b := range before {
			if next := after[text]; b.id != "" && next.id != "" {
				targets[b.id] = []feedbackBlock{next}
			}
		}
		return targets
	}
	for _, b := range old {
		for _, next := range current {
			if next.start < b.end && next.end > b.start {
				targets[b.id] = append(targets[b.id], next)
			}
		}
		if len(targets[b.id]) <= 1 || rewritten[b.id] {
			continue
		}
		start := b.start
		for i, sentence := range splitWritingText(b.text, true) {
			end := start + len(strings.Join(strings.Fields(sentence), ""))
			ref := b.id + ".S" + strconv.Itoa(i+1)
			for _, next := range targets[b.id] {
				if next.start < end && next.end > start {
					targets[ref] = append(targets[ref], next)
				}
			}
			start = end
		}
	}
	return targets
}

func (w *writingWork) alignFeedback() error {
	if w.feedback == nil || len(w.original) != w.in.PartCount {
		return nil
	}
	// 分批上传在工作副本校验。校验失败时不修改在用的任务快照。
	f := *w.feedback
	before := [][]dto.WritingBlock{f.original}
	oldText, old := feedbackLayout(before)
	text, current := feedbackLayout(w.original)
	edited := oldText != text || !slices.Equal(
		feedbackToken.FindAllString(writingText(before), -1),
		feedbackToken.FindAllString(writingText(w.original), -1),
	)
	if edited && w.in.Mode == "optimize" {
		return ai.ErrConflict
	}
	targets := feedbackTargets(old, current, edited, f.rewritten)
	exact := make(map[string]bool)
	for _, b := range old {
		matches := targets[b.id]
		exact[b.id] = len(matches) == 1 && matches[0].text == b.text && !f.rewritten[b.id]
	}
	f.byPart = make([][]feedbackGroup, len(w.original)+1)
	f.groupChecks(targets, exact)
	f.original, f.pending, f.rewritten = nil, nil, nil
	w.feedback = &f
	return nil
}

func (f *reviewFeedback) groupChecks(targets map[string][]feedbackBlock, exact map[string]bool) {
	type key struct {
		part           int
		status, reason string
	}
	index := map[key]int{}
	add := func(part int, check dto.WritingCheck, ref, previous string) {
		k := key{part, check.Status, check.Reason}
		i, ok := index[k]
		if !ok {
			i = len(f.byPart[part])
			index[k] = i
			f.byPart[part] = append(f.byPart[part], feedbackGroup{Status: check.Status, Reason: check.Reason})
		}
		g := &f.byPart[part][i]
		if ref != "" {
			g.Refs = appendDistinct(g.Refs, ref)
		}
		if previous != "" {
			g.Previous = appendDistinct(g.Previous, previous)
		}
	}
	for _, check := range f.pending {
		id, suffix, _ := strings.Cut(check.Ref, ".S")
		if id == "H1" {
			add(0, check, "H1", "")
			continue
		}
		matches := targets[check.Ref]
		if len(matches) == 0 {
			matches = targets[id]
		}
		if len(matches) == 0 {
			add(0, check, "", check.Ref)
			continue
		}
		for _, target := range matches {
			if suffix != "" && exact[id] {
				add(target.part, check, target.id+".S"+suffix, "")
			} else {
				add(target.part, check, target.id, check.Ref)
			}
		}
	}
}
