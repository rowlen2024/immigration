package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
)

var writingID = regexp.MustCompile(`^(?:W[1-9][0-9]{0,8}\.)?B?[1-9][0-9]{0,5}$`)
var writingDenied = &AIError{403, "当前账号无权执行此任务"}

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
	if _, err := uuid.Parse(in.ClientRequestID); err != nil || len(in.ClientRequestID) != 36 || in.PartCount < 1 || in.PartCount > 24 || len(in.ProjectIDs) > 12 ||
		(in.PageID == 0) != (in.BaseRevision == "") || (in.CategoryID == 0) != (in.ContextRevision == "") ||
		in.Scene == "seo-category" && (in.Mode != "seo" || in.PageID != 0 || len(in.ProjectIDs) > 0) || in.Scene != "seo-category" && in.CategoryID != 0 ||
		in.Mode != "optimize" && (len(in.Blocks) > 0 || in.PartCount != 1) || in.Mode == "create" && in.PageID != 0 ||
		in.Mode != "seo" && (strings.TrimSpace(in.Subject) == "" || in.SEO.Excerpt != "" || in.SEO.Partial) ||
		in.Mode == "seo" && (in.Reader != "" || in.Brief != "" || in.References != "" || len(in.ProjectIDs) > 0) {
		return aiBadRequest
	}
	if err := validateAIInput(writingInput(in), in.Scene); err != nil {
		return err
	}
	if !policyText(in.Reader, 255) || !policyText(in.Brief, 2000) || !policyText(in.References, 4000) || seo.Sensitive(in.Subject+in.Reader+in.Brief+in.References) {
		return aiBlocked
	}
	if in.Mode == "optimize" {
		return validateWritingBlocks(nil, in.Blocks)
	}
	return nil
}

func validateWritingBlocks(previous [][]dto.WritingBlock, blocks []dto.WritingBlock) error {
	if len(blocks) == 0 || len(blocks) > 24 {
		return aiBadRequest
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
			return aiBadRequest
		}
		if !policyText(b.Text, 4000) {
			return aiBlocked
		}
		seen[b.ID] = b
		if b.Kind == "table_row" && seen[b.TableHeader].Kind != "table_row" {
			return aiBadRequest
		}
	}
	return nil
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

func (s *Service) writingAccess(ctx context.Context, uid uint64, in dto.WritingInput) error {
	if uid == 0 || !s.AI.ActiveUser(ctx, uid) {
		return writingDenied
	}
	codes, err := s.RBAC.EffectivePermissions(uid)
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
	if in.CategoryID != 0 || len(in.ProjectIDs) > 0 {
		needs = append(needs, "projects:read")
	}
	for _, code := range needs {
		if !slices.Contains(codes, code) {
			return writingDenied
		}
	}
	return nil
}
func (s *Service) WritingPageRevision(ctx context.Context, uid, id uint64) (map[string]any, error) {
	if err := s.writingAccess(ctx, uid, dto.WritingInput{Mode: "seo", PageID: id}); err != nil {
		return nil, err
	}
	page, err := s.repo.Page.WritingPage(ctx, id, false)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, aiNotFound
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"base_revision": writingRevision(page), "updated_at": page.UpdatedAt}, nil
}
func (s *Service) writingProjects(ctx context.Context, uid uint64, in dto.WritingInput) (CategoryPreview, error) {
	var out CategoryPreview
	if in.CategoryID != 0 {
		p, err := s.AI.CategoryPreview(ctx, uid, in.CategoryID)
		if err != nil {
			return out, err
		}
		if p.Revision != in.ContextRevision {
			return out, aiConflict
		}
		return p, nil
	}
	if len(in.ProjectIDs) == 0 {
		return out, nil
	}
	rows, err := s.repo.AI.ForRequest(ctx).WritingProjects(in.ProjectIDs)
	if err != nil {
		return out, err
	}
	if len(rows) != len(in.ProjectIDs) {
		return out, aiConflict
	}
	n := 0
	for i, id := range in.ProjectIDs {
		j := slices.IndexFunc(rows, func(p repository.AIProjectMaterial) bool { return p.ID == id })
		if j < 0 {
			return out, aiConflict
		}
		p := rows[j]
		item := seo.ProjectMaterial{Ref: fmt.Sprintf("P%d", i+1), Name: p.Name, Country: p.Country, Tagline: p.Tagline, TargetCrowd: p.TargetCrowd}
		n += utf8.RuneCountInString(item.Text())
		if !item.Safe() || n > 2400 {
			return out, aiBlocked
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
func (w *writingWork) supplementProofs(repo *repository.PolicyRepo) error {
	if err := w.loadWritingHints(repo); err != nil {
		return err
	}
	defer func() { w.searchHints = nil }()
	original := w.searchWritingScopes(w.scopes, false)
	for _, proof := range w.proofs {
		if !slices.ContainsFunc(original.allowed[proof.ref], func(row repository.WritingScope) bool {
			return row.PolicyID == proof.ref.Key && row.Version == proof.check.Version && row.Scope == policyScopeIndex(proof.scope)
		}) {
			return aiConflict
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
		eligible = append(eligible, row)
	}
	return refs, eligible
}

func resolveWritingProofs(repo *repository.PolicyRepo, refs []writingReference, scopes []repository.WritingScope, text string) ([]writingProof, []string, error) {
	if len(refs) == 0 {
		return nil, nil, nil
	}
	var ids []uint64
	for _, r := range refs {
		if !slices.ContainsFunc(scopes, func(s repository.WritingScope) bool { return s.PolicyID == r.Key }) || r.EventDate != "" && (!policyDate(r.EventDate) || !strings.Contains(text, r.EventDate)) || r.Historical && r.EventDate == "" {
			return nil, nil, aiConflict
		}
		ids = append(ids, r.Key)
	}
	versions, err := repo.ImpactVersions(ids)
	if err != nil {
		return nil, nil, err
	}
	today := policyDay(time.Now())
	var proofs []writingProof
	var gaps []string
	for _, r := range refs {
		var selected *writingProof
		reason := "无法确认适用政策。"
		for _, scope := range scopes {
			if scope.PolicyID != r.Key {
				continue
			}
			match := policy.MatchRequest{Scope: scope.Scope, Text: text, Historical: r.Historical, EventDate: r.EventDate}
			v, result := writingPolicyMatch(writingPolicySet{versions, true}, match, today)
			if v == nil || v.PolicyID != r.Key || scope.Version != 0 && v.Version != scope.Version {
				reason = result.Reason
				if v != nil {
					reason = "所选政策键或版本与候选不一致，请重新检索。"
				}
				continue
			}
			if selected != nil {
				return nil, nil, aiConflict
			}
			selected = &writingProof{r, v.Snapshot.Scope, result.Checks[0]}
		}
		if selected == nil {
			gaps = appendDistinct(gaps, reason)
		} else {
			proofs = append(proofs, *selected)
		}
	}
	return proofs, gaps, nil
}
func (w *writingWork) revalidate(repo *repository.PolicyRepo) error {
	for _, p := range w.proofs {
		cur, _, err := resolveWritingProofs(repo, []writingReference{p.ref}, []repository.WritingScope{{PolicyID: p.ref.Key, Scope: p.scope}}, w.article())
		if err != nil {
			return err
		}
		if len(cur) != 1 || factDigest(policyEvidence(cur[0].check)) != factDigest(policyEvidence(p.check)) {
			return aiConflict
		}
	}
	return nil
}

func (s *Service) writingRun(ctx context.Context, uid uint64, w *writingWork, stage string) (aiRun, error) {
	var run aiRun
	if err := s.writingAccess(ctx, uid, w.in); err != nil {
		return run, err
	}
	if w.in.PageID != 0 {
		p, err := s.repo.Page.WritingPage(ctx, w.in.PageID, false)
		if err != nil || writingRevision(p) != w.in.BaseRevision {
			return run, aiConflict
		}
	}
	projects, err := s.writingProjects(ctx, uid, w.in)
	if err != nil {
		return run, err
	}
	settings, err := s.AI.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return run, err
	}
	if !settings.Enabled {
		return run, aiDisabled
	}
	skills, err := s.AI.activeWritingSkills(ctx)
	if err != nil {
		return run, err
	}
	stamp := factDigest([]any{settings.Version, skills, projects})
	if w.stamp != [32]byte{} && stamp != w.stamp {
		return run, aiConflict
	}
	w.stamp, w.projects = stamp, projects
	if err := w.revalidate(s.repo.Policies.ForRequest(ctx)); err != nil {
		return run, err
	}
	role := stage
	if role == "plan" {
		role = w.in.Mode
	}
	if role == "recheck" {
		role = "review"
	}
	kind := "body"
	if stage == "seo" {
		kind = "suggest"
	}
	return aiRun{user: uid, kind: kind, scene: w.in.Scene, settings: settings, common: skills[writingCommonSkill], skill: skills["writing-"+role]}, nil
}

func (s *AIService) ExtractPolicy(ctx context.Context, uid uint64, system, user string, parse func(string) (string, error)) (string, error) {
	cfg, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return "", err
	}
	skills, err := s.activeWritingSkills(ctx)
	if err != nil {
		return "", err
	}
	return s.complete(ctx, aiRun{user: uid, kind: "body", scene: "policy-extract", settings: cfg, common: skills[writingCommonSkill], skill: skills["writing-review"]}, system, user, parse)
}
