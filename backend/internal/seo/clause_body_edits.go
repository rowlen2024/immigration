package seo

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
)

// Related issues may span conflict and missing_condition groups. Topic
// alone never qualifies an occurrence to share an edit with another.
type revisionKey struct {
	scope                     policy.Scope
	actor                     policy.Actor
	date, evidence, qualifier string
	historical                bool
}

type revisionCandidate struct {
	index int
	fact  policy.Fact
	check policy.Check
}

func revisionIdentity(f policy.Fact, finding Finding) (revisionKey, policy.Check, bool) {
	if f.Role != "assertion" || f.TableCell != nil || f.Status != "matched" || len(finding.EvidenceIDs) != 1 ||
		(finding.IssueCode != "policy_conflict" && finding.IssueCode != "missing_condition") || f.Actor == nil {
		return revisionKey{}, policy.Check{}, false
	}
	c, ok := clauseCheck(f, finding.EvidenceIDs[0])
	a := *f.Actor
	if !ok || !slices.Contains([]string{"explicit", "shared", "section"}, a.Basis) ||
		slices.Contains([]string{a.Target, a.Action, a.Related}, "unknown") || slices.Contains([]string{a.Target, a.Action, a.Related}, "other") ||
		a.Action == "" || a.Target == "" || a.Related == "" || FactContextKind(f.Quote, f.Role) != "claim" {
		return revisionKey{}, policy.Check{}, false
	}
	a.Basis = ""
	qualifier := conflictQualifier(f)
	if a.Action == "employment" && permissiveEmployment.MatchString(compact(f.Quote)) && !exceptionTerm.MatchString(f.Quote) {
		// "可以工作，无须许可" and "可以工作" express the same permission.
		qualifier = "affirmative"
	}
	ids := []string{c.ID}
	for _, p := range f.Checks {
		ids = append(ids, p.ID)
	}
	return revisionKey{f.Scope, a, f.EventDate, strings.Join(ids, ";"), qualifier, f.Historical}, c, true
}

var (
	permissiveEmployment = regexp.MustCompile(`^(?:配偶|受养人)(?:持受养人签证)?(?:一般)?可(?:以)?在(?:香港|港)(?:工作|就业|受雇|从事雇佣工作)(?:,无[须需]另行申请工作签证)?[。;,]?$`)
	independentClaim     = regexp.MustCompile(`(?:后果|记录|办理时长|审批周期|空档|断档|学费|学额|收费|通过率|七年|7年|百分之|[0-9]+%|留痕|离港|居住中断|补交|材料清单|生活保障及居所)`)
	unsafePrefix         = regexp.MustCompile(`(?:如果|只有|假设|除非|不(?:是|仅|得|允许)|并非|否则|只要|有人说|听说|谣言|传言|误区|意味着|声称|必须|务必|不能|一定|据称|例如|比如|举例|案例|但是|同时|除了|无须|无需)`)
)

func eligibleClause(r *BodyResult, in BodyInput, blocks map[string]BodyBlock, c revisionCandidate) bool {
	it, p, f := r.Findings[c.index], c.check, c.fact
	b := blocks[f.BlockID]
	if !r.Complete || it.Span == nil || it.Span.Text(b.Text) != it.Before || it.Before != f.Quote ||
		!b.editable(it.Before) || !validText(it.Before, 300) || !validText(p.Conclusion, 300) || !coversPolicyTerms(p) ||
		len(p.Sources) == 0 || p.Sources[0].Quote == "" || promise.MatchString(p.Conclusion) || Sensitive(p.Conclusion) ||
		!closedReviewText(it.Before) || independentClaim.MatchString(compact(it.Before)) ||
		strings.ContainsAny(it.Before, "　›\r\n") || strings.Contains(it.Before, "图注") ||
		conflictingProgram(policy.SearchText(compact(b.Heading)), p) {
		return false
	}
	// A partial edit must leave every other supported or unresolved
	// matter untouched, including otherwise invisible advisory positions.
	for _, other := range in.Review.Facts {
		if other.BlockID == it.BlockID && other.FactRef != it.FactRef && spansIntersect(other.Span, it.Span) {
			return false
		}
	}
	for i, other := range r.Findings {
		if i != c.index && other.BlockID == it.BlockID && (other.Span == nil || spansIntersect(other.Span, it.Span)) {
			return false
		}
	}
	prefix, _, _ := strings.Cut(b.Text, it.Before)
	return closedReviewText(prefix)
}

func sentenceNo(f policy.Fact) int {
	num, _, _ := strings.Cut(strings.TrimPrefix(f.FactRef, f.BlockID+".S"), ".F")
	n, _ := strconv.Atoi(num)
	return n
}

// An in-sentence edit is permitted only at independent clause boundaries.
// It must not absorb punctuation belonging to another assertion.
func localBoundary(b BodyBlock, before string) bool {
	prefix, suffix, found := strings.Cut(b.Text, before)
	if !found {
		return false
	}
	prefix = strings.TrimSpace(prefix)
	if at := strings.LastIndexAny(prefix, "。！；;!?？\n"); at >= 0 {
		prefix = strings.TrimSpace(strings.TrimLeft(prefix[at:], "。！；;!?？\n"))
	}
	last, _ := utf8.DecodeLastRuneInString(prefix)
	if prefix != "" && (!strings.ContainsRune(",，:：", last) ||
		unsafePrefix.MatchString(prefix) || strings.ContainsAny(prefix, "“”\"「」") || figure.MatchString(prefix)) {
		return false
	}
	suffix = strings.TrimSpace(suffix)
	first, _ := utf8.DecodeRuneInString(suffix)
	end, _ := utf8.DecodeLastRuneInString(before)
	return suffix == "" || strings.ContainsRune("。；;,，", first) || strings.ContainsRune("。；;,，", end)
}

func localAction(p policy.Check, a policy.Actor) bool {
	switch {
	case p.Topic == "就业" && p.SubjectType == "受养人":
		return a.Action == "employment" && (a.Target == "spouse" || a.Target == "dependant") && a.Related == "sponsor"
	case policy.ChangeJob(p.Topic):
		return a.Action == "job_change" && a.Target == "applicant" && a.Related == "new_employer"
	case p.Topic == "父母" && p.SubjectType == "父母":
		return a.Action == "sponsorship" && a.Target == "parent" && a.Related == "sponsor"
	}
	return false
}

// A scoped edit can use only an intact sentence from an approved conclusion.
// Its own text must include all the applicable conditions and exceptions.
// Never derive an abbreviation by removing a qualifier or explanatory tail.
func scopedConclusion(c revisionCandidate, b BodyBlock) string {
	f, p := c.fact, c.check
	if !localAction(p, *f.Actor) || p.Conditions == "" || !localBoundary(b, f.Quote) ||
		!scopeFitsSentence(f.Quote, p) || !mentionsRule(policy.SearchText(compact(f.Quote)), p) ||
		conflictingProgram(policy.SearchText(compact(b.Text)), p) {
		return ""
	}
	parts := strings.SplitAfter(p.Conclusion, "。")
	if len(parts) < 2 {
		return ""
	}
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s == "" || s == p.Conclusion || !strings.HasSuffix(s, "。") || !scopeFitsSentence(s, p) ||
			!mentionsRule(policy.SearchText(compact(s)), p) || strings.HasPrefix(s, "该") || strings.HasPrefix(s, "其") {
			continue
		}
		extract := p
		extract.Conclusion = s
		if !coversPolicyTerms(extract) {
			continue
		}
		// An additional condition may be present in the prose despite
		// not having been indexed as a structured exception.
		tail := strings.Replace(p.Conclusion, s, "", 1)
		if conditionWords.MatchString(tail) || claimInContext(tail) || exceptionTerm.MatchString(tail) || policyTerms.MatchString(tail) {
			continue
		}
		if !strings.HasSuffix(f.Quote, "。") {
			s = strings.TrimSuffix(s, "。")
		}
		if s != "" && s != f.Quote && !strings.Contains(b.Text, s) {
			return s
		}
	}
	return ""
}

func employmentReminder(c, primary revisionCandidate, b BodyBlock) string {
	f, p := c.fact, c.check
	if f.BlockID != primary.fact.BlockID || sentenceNo(primary.fact) != sentenceNo(f)+1 ||
		!localAction(p, *f.Actor) || f.Actor.Action != "employment" || !permissiveEmployment.MatchString(compact(f.Quote)) ||
		!localBoundary(b, f.Quote) || !strings.Contains(p.Conclusion, "许可") || !strings.Contains(p.Conclusion, "受雇前") ||
		strings.ContainsAny(f.Quote, "，,、；;") {
		return ""
	}
	label := "配偶"
	if f.Actor.Target == "dependant" {
		label = "受养人"
	}
	if !strings.HasPrefix(f.Quote, label) {
		return ""
	}
	after := label + "受雇前应核对许可要求"
	if strings.HasSuffix(f.Quote, "。") {
		after += "。"
	}
	return after
}

func (r *BodyResult) planClauseEdits(in BodyInput, blocks map[string]BodyBlock) {
	sets := []RevisionSet{}
	r.RevisionSets = &sets
	positions := clausePositions(in)
	index := map[revisionKey]int{}
	var buckets [][]revisionCandidate
	for i := range r.Findings {
		it := &r.Findings[i]
		it.EditKind = "manual"
		if it.Kind == "arithmetic" && it.Replaceable && it.Span != nil && r.Complete {
			it.EditKind = "arithmetic"
			continue
		}
		it.Replaceable, it.After = false, ""
		f := positions[it.FactRef]
		key, p, ok := revisionIdentity(f, *it)
		if !ok {
			continue
		}
		at, exists := index[key]
		if !exists {
			at = len(buckets)
			index[key] = at
			buckets = append(buckets, nil)
		}
		buckets[at] = append(buckets[at], revisionCandidate{i, f, p})
	}
	alreadyUsed := func(s string) bool {
		for _, b := range in.Blocks {
			if strings.Contains(b.Text, s) {
				return true
			}
		}
		for _, it := range r.Findings {
			if it.After == s {
				return true
			}
		}
		return false
	}
	for _, bucket := range buckets {
		var ids []string
		var primary *revisionCandidate
		var pending []revisionCandidate
		for _, c := range bucket {
			it := &r.Findings[c.index]
			ids = append(ids, it.OccurrenceID)
			if !eligibleClause(r, in, blocks, c) {
				continue
			}
			b := blocks[it.BlockID]
			if primary == nil && !alreadyUsed(c.check.Conclusion) {
				trial := *it
				trial.Kind, trial.After = "policy", c.check.Conclusion
				trial.restrict(b, []policy.Check{c.check})
				if trial.Replaceable && localBoundary(b, it.Before) {
					trial.EditKind = "full"
					*it = trial
					primary = &c
					continue
				}
			}
			pending = append(pending, c)
		}
		if len(ids) > 1 {
			sets = append(sets, RevisionSet{SetID: fmt.Sprintf("R%d", len(sets)+1), Summary: bucket[0].check.Title, OccurrenceIDs: ids})
		}
		for _, c := range pending {
			it := &r.Findings[c.index]
			b := blocks[it.BlockID]
			if primary != nil {
				if after := employmentReminder(c, *primary, b); after != "" && !alreadyUsed(after) {
					it.After, it.Kind, it.EditKind, it.Replaceable = after, "policy", "reminder", true
					it.DependsOn = r.Findings[primary.index].OccurrenceID
					continue
				}
			}
			if after := scopedConclusion(c, b); after != "" && !alreadyUsed(after) {
				it.After, it.Kind, it.EditKind, it.Replaceable = after, "policy", "scoped", true
			}
		}
	}
}
