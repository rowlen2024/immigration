package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

type FactRequest struct {
	seo.BodyInput
	Hints        []policy.FactHint `json:"hints"`
	FactRevision string            `json:"fact_revision"`
}

const (
	maxFactScopes    = 12
	maxFactPositions = 24
)

// Each position is a byte range in the approved excerpt. Neither the excerpt,
// headings, raw hints nor source quotations are retained in the cache.
type factAnchor struct {
	ref, block, role string
	start, end       int
	query            factQuery
	cell             *policy.TableCell
	span             policy.Span
	actor            policy.Actor
}

type factQuery struct {
	scope      policy.Scope
	date       string
	historical bool
	missing    string
}

type factProof struct {
	review        bool
	anchors       []factAnchor
	overflow      string
	mode          string
	rules         int
	blocks        int
	reasons       []string
	hints, result [32]byte
}

func factDigest(v any) [32]byte {
	// Only fixed value types (strings, booleans and slices thereof) reach here.
	data, _ := json.Marshal(v)
	return sha256.Sum256(data)
}

// 续核只改变展示用的核验日。签发与复验仍重新筛选可用版本，
// 按正文位置、时点、证据编号、结论和来源全文绑定凭证。
func policyEvidence(c policy.Check) policy.Check {
	c.CheckedAt = ""
	return c
}

func factProofDigest(out policy.FactMatch) [32]byte {
	out.Facts = slices.Clone(out.Facts)
	for i := range out.Facts {
		f := &out.Facts[i]
		f.Checks = slices.Clone(f.Checks)
		for j, c := range f.Checks {
			f.Checks[j] = policyEvidence(c)
		}
	}
	return factDigest(out)
}

func factExcerpt(in seo.BodyInput) string {
	parts := make([]string, len(in.Blocks))
	for i, b := range in.Blocks {
		parts[i] = b.Text
	}
	return strings.Join(parts, "\n")
}

func reviewDigest(pageType, subject, excerpt string, partial bool) [32]byte {
	return factDigest(struct {
		PageType, Subject, Excerpt string
		Partial                    bool
	}{pageType, subject, excerpt, partial})
}

func (s *PolicyService) factTicket(uid uint64, key string, digest [32]byte, review bool) (policyReceipt, error) {
	s.mu.Lock()
	t, ok := s.matches[key]
	s.mu.Unlock()
	if !ok || uid == 0 || t.user != uid || !t.expires.After(time.Now()) || t.facts == nil || t.facts.review != review || t.digest != digest {
		return policyReceipt{}, policyChanged
	}
	return t, nil
}

func (s *PolicyService) MatchFacts(ctx context.Context, uid uint64, in FactRequest) (policy.FactMatch, error) {
	var empty policy.FactMatch
	if uid == 0 || len(in.Hints) > maxFactPositions || !in.ReviewOptions.Valid() {
		return empty, aiBadRequest
	}
	if msg, _ := in.BodyInput.Validate(); msg != "" {
		return empty, policyInvalid(msg)
	}
	if len(in.Hints) == 0 {
		in.Hints = nil
	}
	digest := factDigest(in.BodyInput)
	excerpt := factExcerpt(in.BodyInput)
	if in.FactRevision != "" {
		t, err := s.factTicket(uid, in.FactRevision, digest, false)
		if err != nil || t.facts.hints != factDigest(in.Hints) {
			return empty, policyChanged
		}
		return s.recheckFacts(ctx, t, in.FactRevision, excerpt)
	}
	now := time.Now()
	proof, err := locateFacts(in, policyDay(now))
	if err != nil {
		return empty, err
	}
	proof.hints = factDigest(in.Hints)
	out, err := s.readFacts(ctx, proof, excerpt, policyDay(now))
	if err != nil {
		return empty, err
	}
	proof.result = factProofDigest(out)
	t := policyReceipt{user: uid, digest: digest, facts: &proof, expires: now.Add(5 * time.Minute)}
	key, err := s.remember(t, now)
	if err != nil {
		return empty, err
	}
	out.FactRevision, out.ExpiresAt = key, &t.expires
	return out, nil
}

// VerifyFacts accepts exactly the ordered evidence shown for every matched
// position. Unmatched facts cannot disappear when a client omits a binding.
func (s *PolicyService) VerifyFacts(ctx context.Context, uid uint64, in seo.BodyInput, fc *policy.FactContext) (policy.FactMatch, error) {
	var empty policy.FactMatch
	if !in.ReviewOptions.Valid() || fc == nil || fc.FactRevision == "" || fc.Bindings == nil || len(fc.Bindings) > maxFactPositions {
		return empty, aiBadRequest
	}
	t, err := s.factTicket(uid, fc.FactRevision, factDigest(in), false)
	if err != nil {
		return empty, err
	}
	out, err := s.recheckFacts(ctx, t, fc.FactRevision, factExcerpt(in))
	if err != nil {
		return empty, err
	}
	bindings := fc.Bindings
	for _, f := range out.Facts {
		if f.Status != "matched" {
			continue
		}
		if len(bindings) == 0 || bindings[0].FactRef != f.FactRef || !slices.Equal(bindings[0].EvidenceIDs, checkIDs(f.Checks)) {
			return empty, policyChanged
		}
		bindings = bindings[1:]
	}
	if len(bindings) != 0 {
		return empty, policyChanged
	}
	return out, nil
}

// IssueReview is called only after the body validator approves all positions.
// A review has a separate purpose and can only be used with the exact excerpt.
func (s *PolicyService) IssueReview(ctx context.Context, uid uint64, in seo.BodyInput, fc *policy.FactContext) (string, *time.Time, error) {
	out, err := s.VerifyFacts(ctx, uid, in, fc)
	if err != nil {
		return "", nil, err
	}
	if !out.Complete {
		return "", nil, policyInvalid("正文核对范围不完整，请缩小选段后复审")
	}
	excerpt := factExcerpt(in)
	if utf8.RuneCountInString(excerpt) > 4000 || seo.Sensitive(excerpt) {
		return "", nil, policyInvalid("请重新选择合规的 SEO 摘录")
	}
	t, err := s.factTicket(uid, fc.FactRevision, factDigest(in), false)
	if err != nil {
		return "", nil, err
	}
	proof := *t.facts
	proof.review = true
	t.facts = &proof
	t.digest = reviewDigest(in.PageType, in.Subject, excerpt, in.Partial)
	now := time.Now()
	t.expires = now.Add(5 * time.Minute)
	key, err := s.remember(t, now)
	if err != nil {
		return "", nil, err
	}
	return key, &t.expires, nil
}

func (s *PolicyService) VerifyReview(ctx context.Context, uid uint64, revision, pageType, subject, excerpt string, partial bool) ([]policy.Fact, error) {
	return s.VerifyReviewMode(ctx, uid, revision, pageType, subject, excerpt, partial, "")
}

// A review ticket vouches for one exact excerpt, its approved layout and one
// validation mode. Rebuilding the same text in another mode needs a new review.
func (s *PolicyService) VerifyReviewMode(ctx context.Context, uid uint64, revision, pageType, subject, excerpt string, partial bool, mode string) ([]policy.Fact, error) {
	t, err := s.factTicket(uid, revision, reviewDigest(pageType, subject, excerpt, partial), true)
	if err != nil || t.facts.mode != mode {
		return nil, policyChanged
	}
	out, err := s.recheckFacts(ctx, t, revision, excerpt)
	if err != nil {
		return nil, err
	}
	return out.Facts, nil
}

func (s *PolicyService) recheckFacts(ctx context.Context, t policyReceipt, key, excerpt string) (policy.FactMatch, error) {
	out, err := s.readFacts(ctx, *t.facts, excerpt, policyDay(time.Now()))
	if err != nil {
		return policy.FactMatch{}, err
	}
	if t.facts.result != factProofDigest(out) || !t.expires.After(time.Now()) {
		return policy.FactMatch{}, policyChanged
	}
	out.ExpiresAt, out.FactRevision = &t.expires, key
	return out, nil
}

func (s *PolicyService) readFacts(ctx context.Context, proof factProof, excerpt, today string) (policy.FactMatch, error) {
	if proof.mode == policy.Clause && proof.rules != clauseRuleVersion {
		return policy.FactMatch{}, policyChanged
	}
	out := policy.FactMatch{Facts: []policy.Fact{}, Complete: proof.overflow == ""}
	if policy.IsGuided(proof.mode) {
		out.ReviewMode = proof.mode
		out.Coverage = &policy.Coverage{
			BlockCount: proof.blocks, FactCount: len(proof.anchors),
			OmittedBlockIDs: []string{}, Reasons: append([]string{}, proof.reasons...),
		}
		if proof.overflow != "" {
			out.Coverage.OmittedBlockIDs = strings.Split(proof.overflow, "、")
		}
	}
	cache := map[factQuery]policy.MatchResult{}
	versions := map[string]bool{}
	for _, a := range proof.anchors {
		if a.start < 0 || a.end > len(excerpt) || a.start >= a.end {
			return policy.FactMatch{}, policyChanged
		}
		q := a.query
		f := policy.Fact{FactRef: a.ref, BlockID: a.block, Quote: excerpt[a.start:a.end], Role: a.role, Scope: q.scope, EventDate: q.date, Historical: q.historical, Missing: []string{}, Checks: []policy.Check{}}
		if out.Coverage != nil {
			f.ContextKind = seo.FactContextKind(f.Quote, f.Role)
			if proof.mode == policy.Clause {
				// Do not expose pointers into the cached proof. Rechecking
				// includes the actor and original span in the result digest.
				span, actor := a.span, a.actor
				f.Span, f.Actor = &span, &actor
			}
			if a.cell != nil {
				cell := *a.cell
				f.TableCell = &cell
			}
		}
		if q.missing != "" {
			f.Status, f.Reason = "needs_input", missingFactReason(q.missing)
			f.Missing = strings.Fields(q.missing)
		} else {
			result, ok := cache[q]
			if !ok {
				var err error
				result, err = s.factChecks(ctx, q, today)
				if err != nil {
					return policy.FactMatch{}, err
				}
				cache[q] = result
			}
			for _, c := range result.Checks {
				versions[c.ID] = true
			}
			if len(versions) > maxFactScopes {
				out.Complete = false
				if out.Coverage != nil {
					out.Coverage.Reasons = appendDistinct(out.Coverage.Reasons, "evidence_limit")
					out.Coverage.OmittedBlockIDs = appendDistinct(out.Coverage.OmittedBlockIDs, a.block)
				}
				f.Status, f.Reason = "needs_input", "本批依据超过 12 个版本，请缩小选段后核对。"
			} else {
				f.Status, f.Reason, f.Checks = result.Status, result.Reason, result.Checks
			}
		}
		out.Facts = append(out.Facts, f)
	}
	if proof.overflow != "" && len(out.Facts) > 0 {
		out.Facts[len(out.Facts)-1].Reason += " 以下块有事项未覆盖，请分批核对：" + proof.overflow + "。"
	}
	return out, nil
}

func (s *PolicyService) factChecks(ctx context.Context, q factQuery, today string) (policy.MatchResult, error) {
	day := q.date
	if day == "" {
		day = today
	}
	if q.historical && day > today || !q.historical && day < today {
		return unavailable("needs_input", "请核对办理日期和历史模式。"), nil
	}
	if !policyScopeOK(q.scope, true) {
		return unavailable("needs_input", "请在材料中明确计划、事项和对象。"), nil
	}
	rows, err := s.repo.ForRequest(ctx).Candidates(day, policyScopeIndex(q.scope), "")
	if err != nil {
		return policy.MatchResult{}, err
	}
	out := policyChecks(rows, policy.MatchRequest{Scope: q.scope, EventDate: q.date, Historical: q.historical}, today)
	for i := range out.Checks {
		out.Checks[i].EffectiveOn = rows[i].Snapshot.EffectiveOn
	}
	if out.Status == "matched" && day > today {
		out.Reason = "仅适用于指定的未来事件，不能作为当前规定。"
	}
	return out, nil
}
