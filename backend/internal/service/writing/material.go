//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作权限、材料读取和政策依据复核
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/snapshot"
)

var writingID = regexp.MustCompile(`^(?:W[1-9][0-9]{0,8}\.)?B?[1-9][0-9]{0,5}$`)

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
	return seo.Input{PageType: writingPageType(in.Scene), Subject: in.Subject, Title: in.SEO.Title, Description: in.SEO.Description, Excerpt: in.SEO.Excerpt, Extra: &seo.Materials{Partial: in.SEO.Partial}}
}

func validateWritingInput(in dto.WritingInput) error {
	// 全文优化与手动修订后的复审均须提交完整的正文块。
	usesBody := in.Mode == "optimize" || in.Mode == "review"
	if ref := in.SourceReview; ref != nil {
		rev, err := strconv.ParseUint(ref.Revision, 10, 64)
		id, idErr := uuid.Parse(ref.TaskID)
		if !usesBody || in.PageID == 0 || err != nil || rev == 0 || strconv.FormatUint(rev, 10) != ref.Revision ||
			idErr != nil || id.String() != ref.TaskID {
			return ai.ErrBadRequest
		}
	}
	if _, err := uuid.Parse(in.ClientRequestID); err != nil || len(in.ClientRequestID) != 36 || in.PartCount < 1 || in.PartCount > 24 || len(in.ProjectIDs) > 12 ||
		(in.PageID == 0) != (in.BaseRevision == "") || (in.CategoryID == 0) != (in.ContextRevision == "") ||
		in.Scene == "seo-category" && (in.Mode != "seo" || in.PageID != 0 || len(in.ProjectIDs) > 0) || in.Scene != "seo-category" && in.CategoryID != 0 ||
		!usesBody && (len(in.Blocks) > 0 || in.PartCount != 1) || in.Mode == "create" && in.PageID != 0 ||
		in.Mode != "seo" && (strings.TrimSpace(in.Subject) == "" || in.SEO.Excerpt != "" || in.SEO.Partial) ||
		in.Mode == "seo" && (in.Reader != "" || in.Brief != "" || in.References != "" || len(in.ProjectIDs) > 0) {
		return ai.ErrBadRequest
	}
	if err := ai.ValidateInput(writingInput(in), in.Scene); err != nil {
		return err
	}
	if !evidence.Text(in.Reader, 255) || !evidence.Text(in.Brief, 2000) || !evidence.Text(in.References, 4000) || !safeWritingText(strings.Join([]string{in.Subject, in.Reader, in.Brief, in.References}, "\n")) {
		return ai.ErrBlocked
	}
	if usesBody {
		return validateWritingBlocks(nil, in.Blocks)
	}
	return nil
}

func validateWritingBlocks(previous [][]dto.WritingBlock, blocks []dto.WritingBlock) error {
	if len(blocks) == 0 || len(blocks) > 24 {
		return ai.ErrBadRequest
	}
	seen := map[string]dto.WritingBlock{}
	for _, part := range previous {
		for _, b := range part {
			seen[b.ID] = b
		}
	}
	n := len(blocks) - 1
	for _, b := range blocks {
		n += utf8.RuneCountInString(b.Text)
		if !writingID.MatchString(b.ID) || seen[b.ID].ID != "" || strings.TrimSpace(b.Text) == "" || n > 4000 ||
			!slices.Contains([]string{"heading", "paragraph", "list_item", "faq", "table_row"}, b.Kind) ||
			(b.Kind == "table_row" || b.Kind == "faq") && !b.ReadOnly || b.Kind != "table_row" && b.TableHeader != "" {
			return ai.ErrBadRequest
		}
		if !safeWritingText(b.Text) {
			return ai.ErrBlocked
		}
		seen[b.ID] = b
		if b.Kind == "table_row" && seen[b.TableHeader].Kind != "table_row" {
			return ai.ErrBadRequest
		}
	}
	return nil
}

func safeWritingText(text string) bool {
	check := func(value string) bool {
		return ai.SafeText(value) && redactWritingField(value) == strings.Join(strings.Fields(value), " ")
	}
	if strings.Contains(text, originalDamageMask) {
		// 只在本地安全检查中重扫去掉分隔符和常见连字符的情形，覆盖跨段、跨批和跨字段拼接。
		// 展示和发送的一直是显式的损坏标记，不把两边的数字合成一个新数值。
		for _, separator := range []string{"", "-"} {
			if !check(strings.ReplaceAll(text, originalDamageMask, separator)) {
				return false
			}
		}
	}
	return check(text)
}

func safeWritingSEO(in dto.WritingInput, body string) bool {
	return safeWritingText(strings.Join([]string{in.Subject, in.SEO.Title, in.SEO.Description, in.SEO.Excerpt, body}, "\n"))
}

// 除了逐项校验，还要看跨字段、跨批次组装后的文字。各路径共用同一检查，
// 不在这里修改检索语料、送审块或只读内容。
func (w *writingWork) safeMaterials() bool {
	in := w.in
	body := writingText(w.original)
	candidate := w.title + "\n" + writingText(w.candidate)
	if containsOriginalMask(strings.Join([]string{in.Subject, in.Reader, in.Brief, in.References,
		in.SEO.Title, in.SEO.Description, in.SEO.Excerpt, body, candidate}, "\n")) {
		return false
	}
	if !safeWritingText(strings.Join([]string{in.Subject, in.Brief, in.References, body}, "\n")) {
		return false
	}
	// 正文阶段会发送读者与写作材料，不会夹入 SEO 字段。SEO 阶段不含写作要求。
	if in.Reader != "" && !safeWritingText(strings.Join([]string{in.Subject, in.Reader, in.Brief, in.References, body}, "\n")) {
		return false
	}
	if (in.SEO.Title != "" || in.SEO.Description != "" || in.SEO.Excerpt != "") && !safeWritingSEO(in, body) {
		return false
	}
	return safeWritingText(candidate)
}

func writingText(parts [][]dto.WritingBlock) string {
	var out strings.Builder
	for _, batch := range parts {
		for _, b := range batch {
			out.WriteString(b.Text)
			out.WriteByte('\n')
		}
	}
	return strings.TrimSpace(out.String())
}

// writingAccess 按当前场景复查账号和内容操作权限。
func (s *Service) writingAccess(ctx context.Context, uid uint64, in dto.WritingInput, feedback *reviewFeedback) error {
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
	if in.Mode != "seo" {
		needs = append(needs, "ai:body")
	}
	if in.PageID != 0 {
		needs = append(needs, "pages:read")
	}
	if in.CategoryID != 0 || len(in.ProjectIDs) > 0 || feedback != nil && feedback.requiresProjects {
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
	if err := s.writingAccess(ctx, uid, dto.WritingInput{Mode: "seo", PageID: id}, nil); err != nil {
		return nil, err
	}
	page, err := s.deps.Page(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ai.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"base_revision": snapshot.Page(page), "updated_at": page.UpdatedAt}, nil
}

// writingProjects 按类目或指定项目获取本轮写作可用的材料。
func (s *Service) writingProjects(ctx context.Context, uid uint64, in dto.WritingInput) (ai.CategoryPreview, error) {
	var out ai.CategoryPreview
	if in.CategoryID != 0 {
		p, err := s.deps.Category(ctx, uid, in.CategoryID)
		if err != nil {
			return out, err
		}
		if p.Revision != in.ContextRevision {
			return out, ai.ErrConflict
		}
		return p, nil
	}
	if len(in.ProjectIDs) == 0 {
		return out, nil
	}
	rows, err := s.deps.Projects(ctx, in.ProjectIDs)
	if err != nil {
		return out, err
	}
	if len(rows) != len(in.ProjectIDs) {
		return out, ai.ErrConflict
	}
	n := 0
	for i, id := range in.ProjectIDs {
		j := slices.IndexFunc(rows, func(p repository.AIProjectMaterial) bool { return p.ID == id })
		if j < 0 {
			return out, ai.ErrConflict
		}
		p := rows[j]
		item := seo.ProjectMaterial{Ref: fmt.Sprintf("P%d", i+1), Name: p.Name, Country: p.Country, Tagline: p.Tagline, TargetCrowd: p.TargetCrowd}
		n += utf8.RuneCountInString(item.Text())
		if !item.Safe() || n > 2400 {
			return out, ai.ErrBlocked
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

type writingReference struct {
	Key        uint64 `json:"key"`
	EventDate  string `json:"event_date"`
	Historical bool   `json:"historical"`
}
type writingProof struct {
	ref   writingReference
	scope policy.Scope
	check policy.Check
}

func (w *writingWork) article() string {
	return strings.Join([]string{w.in.Subject, w.in.Brief, w.in.References, writingText(w.original)}, "\n")
}

// 起稿或修订产生的新事项需再查一次库。仅补充材料中明确出现、对象与
// 事项均能消歧的当前范围。不能用模型自行发明的计划或历史日期扩大引用。
func (w *writingWork) supplementProofs(repo Policies) error {
	if err := w.loadWritingHints(repo); err != nil {
		return err
	}
	defer func() { w.searchHints = nil }()
	original := w.searchWritingScopes(w.scopes, false)
	for _, proof := range w.proofs {
		if !slices.ContainsFunc(original.allowed[proof.ref], func(row repository.WritingScope) bool {
			return row.PolicyID == proof.ref.Key && row.Version == proof.check.Version && row.Scope == evidence.ScopeIndex(proof.scope)
		}) {
			return ai.ErrConflict
		}
	}
	w.questions = original.questions
	w.overLimit = original.overLimit
	draft := w.searchWritingScopes(w.scopes, true)
	refs, eligible := original.addAutomatic(append(original.automatic, draft.automatic...), nil, nil, w.proofs)
	additional, gaps, err := resolveWritingProofs(repo, refs, eligible, w.article())
	if err != nil {
		return err
	}
	w.proofs = append(slices.Clone(w.proofs), additional...)
	w.gaps = slices.Clone(w.gaps)
	for _, gap := range gaps {
		w.gaps = appendDistinct(w.gaps, gap)
	}
	return nil
}

func (s writingSearch) addAutomatic(rows []repository.WritingScope, refs []writingReference, eligible []repository.WritingScope, proofs []writingProof) ([]writingReference, []repository.WritingScope) {
	for _, row := range rows {
		if len(proofs)+len(refs) >= 8 {
			break
		}
		ref := writingReference{Key: row.PolicyID}
		if !slices.Contains(s.allowed[ref], row) || slices.ContainsFunc(proofs, func(p writingProof) bool { return p.ref == ref }) || slices.Contains(refs, ref) {
			continue
		}
		refs = append(refs, ref)
		if !slices.Contains(eligible, row) {
			eligible = append(eligible, row)
		}
	}
	return refs, eligible
}

func resolveWritingProofs(repo Versions, refs []writingReference, scopes []repository.WritingScope, text string) ([]writingProof, []string, error) {
	if len(refs) == 0 {
		return nil, nil, nil
	}
	var ids []uint64
	for _, r := range refs {
		if !slices.ContainsFunc(scopes, func(s repository.WritingScope) bool { return s.PolicyID == r.Key }) || r.EventDate != "" && (!evidence.Date(r.EventDate) || !strings.Contains(text, r.EventDate)) || r.Historical && r.EventDate == "" {
			return nil, nil, ai.ErrConflict
		}
		ids = append(ids, r.Key)
	}
	versions, err := repo.ImpactVersions(ids)
	if err != nil {
		return nil, nil, err
	}
	today := evidence.Day(time.Now())
	var proofs []writingProof
	var gaps []string
	for _, r := range refs {
		var selected *writingProof
		reason := "无法确认适用政策。"
		for _, scope := range scopes {
			if scope.PolicyID != r.Key {
				continue
			}
			match := evidence.Query{
				Scope:      scope.Scope,
				Text:       text,
				Historical: r.Historical,
				EventDate:  r.EventDate,
			}
			v, result := evidence.Match(evidence.Set{
				Versions: versions,
				Complete: true,
			}, match, today)
			if v == nil || v.PolicyID != r.Key || scope.Version != 0 && v.Version != scope.Version {
				reason = result.Reason
				if v != nil {
					reason = "所选政策键或版本与候选不一致，请重新检索。"
				}
				continue
			}
			if selected != nil {
				return nil, nil, ai.ErrConflict
			}
			selected = &writingProof{
				ref:   r,
				scope: v.Snapshot.Scope,
				check: result.Check,
			}
		}
		if selected == nil {
			gaps = appendDistinct(gaps, reason)
		} else {
			proofs = append(proofs, *selected)
		}
	}
	return proofs, gaps, nil
}
func (w *writingWork) revalidate(repo Versions) error {
	for _, p := range w.proofs {
		cur, _, err := resolveWritingProofs(repo, []writingReference{p.ref}, []repository.WritingScope{{PolicyID: p.ref.Key, Scope: p.scope}}, w.article())
		if err != nil {
			return err
		}
		if len(cur) != 1 || snapshot.Digest(evidence.Comparable(cur[0].check)) != snapshot.Digest(evidence.Comparable(p.check)) {
			return ai.ErrConflict
		}
	}
	return nil
}

// writingRun 绑定模型、场景技能与材料，在每次执行和采用前复核依赖。
func (s *Service) writingRun(ctx context.Context, uid uint64, w *writingWork, stage string) (ai.Run, error) {
	var run ai.Run
	if err := s.writingAccess(ctx, uid, w.in, w.feedback); err != nil {
		return run, err
	}
	if w.in.PageID != 0 {
		p, err := s.deps.Page(ctx, w.in.PageID)
		if err != nil || snapshot.Page(p) != w.in.BaseRevision {
			return run, ai.ErrConflict
		}
	}
	projects, err := s.writingProjects(ctx, uid, w.in)
	if err != nil {
		return run, err
	}
	settings, err := s.deps.Models.Settings(ctx)
	if err != nil {
		return run, err
	}
	if !settings.Enabled {
		return run, ai.ErrDisabled
	}
	versions, err := s.deps.Models.Skills(ctx, skills.Writing(w.in.Mode))
	if err != nil {
		return run, err
	}
	stamp := snapshot.Digest([]any{settings.Version, versions, projects})
	if w.stamp != [32]byte{} && stamp != w.stamp {
		return run, ai.ErrConflict
	}
	w.stamp, w.projects = stamp, projects
	if err := w.revalidate(s.deps.Policies(ctx)); err != nil {
		return run, err
	}
	role := stage
	if role == "plan" {
		role = w.in.Mode
		// 复审沿用旧稿策划技能检索依据，后续直接使用审核技能。
		if role == "review" {
			role = "optimize"
		}
	}
	if role == "recheck" {
		role = "review"
	}
	kind := "body"
	if stage == "seo" {
		kind = "suggest"
	}
	return ai.Run{
		User:     uid,
		Kind:     kind,
		Scene:    w.in.Scene,
		Settings: settings,
		Common:   versions[skills.Common],
		Skill:    versions["writing-"+role],
	}, nil
}
