package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
)

// Receipts are short lived and do not retain the submitted article.
type policyReceipt struct {
	user    uint64
	query   policy.MatchRequest
	digest  [32]byte
	ids     []string
	expires time.Time
	facts   *factProof
}

var policyAliases = [][]string{
	{"香港", "中国香港", "香港特别行政区"},
	{"高才通", "高端人才通行证计划", "TTPS"},
	{"专才", "输入内地人才计划", "ASMTP"},
	{"优才", "优秀人才入境计划", "QMAS"},
	{"新CIES", "新资本投资者入境计划", "新 CIES"},
	{"进修", "来港就读", "在港就读"},
	{"续签", "延长逗留期限", "延期逗留"},
	{"就业", "受雇", "就业权限", "工作权", "在港工作", "香港工作", "可以工作"},
	{"美国", "美利坚合众国"},
	{"EB-5", "EB5"},
}

// Index exact aliases identically while preserving each reviewed term in the
// snapshot. Otherwise two spellings could evade the overlap check.
func policyScopeIndex(scope policy.Scope) policy.Scope {
	for _, field := range []*string{&scope.Jurisdiction, &scope.Program, &scope.Topic, &scope.SubjectType} {
		for _, group := range policyAliases {
			if slices.ContainsFunc(group, func(alias string) bool { return strings.EqualFold(alias, *field) }) {
				*field = group[0]
				break
			}
		}
	}
	return scope
}

func policyTerms(text string) string {
	normalized := policy.SearchText(text)
	terms := []string{text}
	if normalized != text {
		terms = append(terms, normalized)
	}
	// Add search-only synonyms without changing canonical keys or treating
	// a spouse as a dependant, or an employer as the applicant.
	if policy.ChangeJob(normalized) {
		terms = append(terms, "换工作")
	}
	for _, group := range [][]string{
		{"子女", "孩子"}, {"父母", "双亲"}, {"进修", "保证人持学生签证", "保证人以学生签证", "持学生签证来港", "学生签证的受养人"},
		{"就业", "从事雇佣", "在港受聘"}, {"续签", "延长逗留", "续期申请"},
	} {
		if slices.ContainsFunc(group, func(word string) bool { return strings.Contains(normalized, word) }) {
			terms = append(terms, group[0])
		}
	}
	for _, group := range policyAliases {
		for _, word := range group {
			if policy.ContainsTerm(normalized, word) {
				terms = append(terms, group...)
				break
			}
		}
	}
	return strings.Join(terms, "\n")
}

func unavailable(status, reason string) policy.MatchResult {
	return policy.MatchResult{Status: status, Reason: reason, Checks: []policy.Check{}}
}

func policyApproved(v model.PolicyVersion) bool {
	return !v.Blocked && (v.ReviewerID != 0 || v.EditorID == 0 && v.SystemVerified)
}

func policyArchived(v model.PolicyVersion, today string) bool {
	return v.Replaced || v.ValidUntil != "" && v.ValidUntil <= today
}

func policyChecks(rows []model.PolicyVersion, in policy.MatchRequest, today string) policy.MatchResult {
	if len(rows) == 0 {
		return unavailable("unavailable", "未找到适用的已审核资料，请核对地区、计划、事项、对象与时间。")
	}
	if len(rows) > 4 {
		return unavailable("needs_input", "匹配内容较多，请进一步限定事项与适用对象。")
	}
	out := policy.MatchResult{Status: "matched", Reason: "请逐条确认适用对象、时间和例外。", Checks: []policy.Check{}}
	first := policyScopeIndex(rows[0].Snapshot.Scope)
	for _, row := range rows {
		rule := row.Snapshot
		scope := policyScopeIndex(rule.Scope)
		if !writingPolicyIndexed(row, today) {
			return unavailable("unavailable", "官方依据尚未核实或正在重新核对，暂不能用于事实改写。")
		}
		reviewDay := today
		if in.Historical && policyDate(in.EventDate) && in.EventDate < today && policyArchived(row, today) &&
			in.EventDate >= row.ValidFrom && (row.ValidUntil == "" || in.EventDate < row.ValidUntil) {
			reviewDay = in.EventDate
		}
		if validatePolicyAt(&rule, true, today, reviewDay) != nil {
			return unavailable("unavailable", "依据已到复核期限或核验资料不完整，暂不能用于事实改写。")
		}
		if rule.EventType != "当前" && (in.EventDate == "" || in.EventType == "") {
			return unavailable("needs_input", "请明确办理事件与发生日期，不能直接按今天推定。")
		}
		if first.Jurisdiction != scope.Jurisdiction || first.Program != scope.Program || first.SubjectType != scope.SubjectType {
			return unavailable("needs_input", "涉及不同地区、计划或适用对象，请补充限定。")
		}
		for _, prev := range out.Checks {
			if strings.EqualFold(policyScopeIndex(policy.Scope{Topic: prev.Topic}).Topic, scope.Topic) {
				return unavailable("conflict", "同一事项有多份适用依据，请联系政策审核人员核对。")
			}
		}
		out.Checks = append(out.Checks, policy.Check{
			ID: fmt.Sprintf("K%dV%d", row.PolicyID, row.Version), Version: row.Version, Title: rule.Title,
			Jurisdiction: rule.Jurisdiction, Program: rule.Program, Topic: rule.Topic, SubjectType: rule.SubjectType,
			EventType: rule.EventType, ValidFrom: rule.ValidFrom, ValidUntil: rule.ValidUntil,
			Conditions: rule.Conditions, Exceptions: rule.Exceptions, Conclusion: rule.Conclusion,
			CheckedAt: rule.CheckedAt, Sources: rule.Sources,
		})
	}
	return out
}

func (s *PolicyService) resolve(ctx context.Context, in policy.MatchRequest, now time.Time) (policy.MatchResult, error) {
	today := policyDay(now)
	if (in.Historical || in.EventType != "" && in.EventType != "当前") && in.EventDate == "" {
		return unavailable("needs_input", "请指定政策对应的办理日期。"), nil
	}
	if in.EventDate != "" && (in.EventDate < today && !in.Historical || in.EventDate > today && in.Historical) {
		return unavailable("needs_input", "请核对事件日期与历史模式，过去的事件需按历史时点解释。"), nil
	}
	date := in.EventDate
	if date == "" {
		date = today
	}
	text := policyTerms(in.Text)
	scope := policyScopeIndex(in.Scope)
	repo := s.repo.ForRequest(ctx)
	rows, err := repo.Candidates(date, scope, text)
	// Prefer an exact filter. Only use a known spelling as a fallback,
	// keeping explicit event, program and role restrictions intact.
	if err == nil && len(rows) == 0 {
		alternate := scope
		alternate.Program = policy.SearchText(scope.Program)
		alternate.Topic = policy.SearchText(scope.Topic)
		alternate.SubjectType = policy.SearchText(scope.SubjectType)
		switch alternate.Topic {
		case "换雇主", "转换雇主", "更换雇主", "变更雇主", "转换工作", "更换工作":
			alternate.Topic = "换工作"
		}
		switch alternate.SubjectType {
		case "孩子":
			alternate.SubjectType = "子女"
		case "双亲":
			alternate.SubjectType = "父母"
		}
		if alternate != scope {
			rows, err = repo.Candidates(date, policyScopeIndex(alternate), text)
		}
	}
	if err != nil {
		return policy.MatchResult{}, err
	}
	// An explicit filter can disambiguate an article, but cannot serve as a
	// browse-by-key API for unrelated records.
	for _, row := range rows {
		if !policy.ContainsTerm(text, row.Program) {
			return unavailable("needs_input", "请在所选材料中明确要核对的计划，不能只凭相同事项套用其他计划的规则。"), nil
		}
	}
	return policyChecks(rows, in, today), nil
}

func checkIDs(items []policy.Check) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}
func (s *PolicyService) Match(ctx context.Context, uid uint64, in policy.MatchRequest) (policy.MatchResult, error) {
	var empty policy.MatchResult
	if uid == 0 || !slices.Contains([]string{"seo-page", "seo-news", "seo-category", "body"}, in.Scene) || !policyScopeOK(in.Scope, false) || strings.TrimSpace(in.Text) == "" || in.EventDate != "" && !policyDate(in.EventDate) {
		return empty, aiBadRequest
	}
	if !policyText(in.Text, 5000) {
		return empty, aiBlocked
	}
	if in.MatchRevision != "" {
		return s.verifyReceipt(ctx, uid, in, policy.Context{MatchRevision: in.MatchRevision}, true)
	}
	now := time.Now()
	out, err := s.resolve(ctx, in, now)
	if err != nil || out.Status != "matched" {
		return out, err
	}
	t := policyReceipt{user: uid, digest: sha256.Sum256([]byte(in.Text)), ids: checkIDs(out.Checks), expires: now.Add(5 * time.Minute)}
	in.Text = ""
	t.query = in
	key, err := s.remember(t, now)
	if err != nil {
		return empty, err
	}
	out.MatchRevision, out.ExpiresAt = key, &t.expires
	return out, nil
}

// Single-scope previews, fact previews and linked reviews share a capacity
// limit. A request cannot turn a recheck into a renewal or switch uses.
func (s *PolicyService) remember(t policyReceipt, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for k, item := range s.matches {
		if !item.expires.After(now) {
			delete(s.matches, k)
		} else if item.user == t.user {
			count++
		}
	}
	if count >= 64 || len(s.matches) >= 4096 {
		return "", aiRateLimited
	}
	key := uuid.NewString()
	s.matches[key] = t
	return key, nil
}

var policyChanged = &AIError{409, "政策依据、材料或权限已变化，请重新匹配核对"}

func (s *PolicyService) verifyReceipt(ctx context.Context, uid uint64, in policy.MatchRequest, p policy.Context, recheck bool) (policy.MatchResult, error) {
	var empty policy.MatchResult
	s.mu.Lock()
	t, ok := s.matches[p.MatchRevision]
	s.mu.Unlock()
	if !ok || t.facts != nil || uid != t.user || t.query.Scene != in.Scene || !t.expires.After(time.Now()) || t.digest != sha256.Sum256([]byte(in.Text)) {
		return empty, policyChanged
	}
	query := t.query
	query.Text = in.Text
	if recheck {
		in.MatchRevision = ""
		if in != query {
			return empty, policyChanged
		}
	} else if !slices.Equal(t.ids, p.EvidenceIDs) {
		return empty, policyChanged
	}
	out, err := s.resolve(ctx, query, time.Now())
	if err != nil {
		return empty, err
	}
	if out.Status != "matched" || !slices.Equal(t.ids, checkIDs(out.Checks)) || !t.expires.After(time.Now()) {
		return empty, policyChanged
	}
	out.MatchRevision, out.ExpiresAt = p.MatchRevision, &t.expires
	return out, nil
}

// Verify is called before and after a model request. Never trust claims
// supplied by the caller, including the meaning of an evidence reference.
func (s *PolicyService) Verify(ctx context.Context, uid uint64, scene, text string, p *policy.Context) ([]policy.Check, error) {
	if p == nil {
		return nil, nil
	}
	out, err := s.verifyReceipt(ctx, uid, policy.MatchRequest{Text: text, Scene: scene}, *p, false)
	return out.Checks, err
}
