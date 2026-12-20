package seo

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

// A matching string in another sentence or another cell is not a valid
// anchor. Resolve offsets only on the source block, never normalised text.
func validClauseAnchors(in BodyInput, blocks map[string]BodyBlock) bool {
	ranges := make(map[string]*policy.Span)
	for _, b := range reviewBlocks(in) {
		cursor, text := 0, blocks[b.ID].Text
		for _, s := range b.Sentences {
			at := strings.Index(text[cursor:], s.Text)
			if at < 0 {
				return false
			}
			start := cursor + at
			cursor = start + len(s.Text)
			ranges[s.Ref] = policy.NewSpan(text, start, cursor)
		}
	}
	counts := map[string]int{}
	last := map[string]int{}
	for _, f := range in.Review.Facts {
		b, ok := blocks[f.BlockID]
		if !ok || f.Actor == nil || f.Quote == "" || f.Span.Text(b.Text) != f.Quote {
			return false
		}
		sentence, _, _ := strings.Cut(f.FactRef, ".F")
		counts[sentence]++
		if f.FactRef != fmt.Sprintf("%s.F%d", sentence, counts[sentence]) || !strings.HasPrefix(sentence, f.BlockID+".S") || f.Span.StartUTF16 < last[sentence] {
			return false
		}
		last[sentence] = f.Span.StartUTF16
		if f.TableCell != nil {
			if sentence != f.BlockID+".S1" || !validCellAnchor(f, blocks) {
				return false
			}
			parts := strings.Split(b.Text, " / ")
			offset := len(strings.Join(parts[:f.TableCell.Column-1], " / ")) + len(" / ")
			offset += strings.Index(parts[f.TableCell.Column-1], f.Quote)
			pos := policy.NewSpan(b.Text, offset, offset+len(f.Quote))
			if pos == nil || *pos != *f.Span {
				return false
			}
		} else if span := ranges[sentence]; span == nil || f.Span.StartUTF16 < span.StartUTF16 || f.Span.EndUTF16 > span.EndUTF16 {
			return false
		}
	}
	return true
}

var clauseRefutation = regexp.MustCompile(`^[,、]?(?:这是|这一说法是|此说法是|这种说法是)(?:最典型也最危险的|典型的|常见的|错误的)?(?:误读|误解|谣言|错误说法|错误的)[。!]?$`)
var clauseReminder = regexp.MustCompile(`^(?:配偶|受养人)受雇前应核对许可要求[。;,]?$`)
var employmentLead = regexp.MustCompile(`^(?:持有?|获发|已有)?受养人签证(?:在身|的持有人)?,+$`)

// The existing whole-sentence risk rule may start at the name of the
// visa, before the actual employment claim. It can be covered only
// when that prefix itself contains no additional qualification.
func sameEmploymentRisk(f Finding, issue Issue, b BodyBlock) bool {
	if issue.Code != "study_employment" || strings.Count(b.Text, f.Before) != 1 {
		return false
	}
	prefix, ok := strings.CutSuffix(issue.Quote, strings.TrimRight(f.Before, "。；;，,"))
	return ok && employmentLead.MatchString(compact(prefix)) && permissiveEmployment.MatchString(compact(f.Before))
}

func clauseContext(f policy.Fact, refs map[string]BodyBasis) string {
	kind := reviewedContext(f, refs)
	q := compact(f.Quote)
	// A denial must attach directly to the reported view. Neither a claim
	// in the introduction nor a second assertion before the denial is waived.
	start, end := strings.IndexAny(q, "“「『\""), strings.LastIndexAny(q, "”」』\"")
	if start >= 0 && end > start && (kind == "quotation" || kind == "refutation") {
		after := strings.TrimLeft(q[end:], "”」』\"")
		if claimInContext(q[:start]) || endorsement.MatchString(q) ||
			strings.ContainsAny(strings.TrimLeft(q[start:end], "“「『\""), "“「『\"”」』") {
			return "mixed"
		}
		if clauseRefutation.MatchString(after) {
			return "refutation"
		}
		if kind == "refutation" {
			tail := strings.TrimLeft(after, ",、")
			if off := explicitRejection.FindStringIndex(tail); tail != "" && (off == nil || off[0] != 0) {
				return "mixed"
			}
		}
	}
	if kind == "claim" && clauseReminder.MatchString(q) && f.Actor.Action == "employment" {
		return "guide"
	}
	return kind
}

// Only the active, exact scoped check is eligible. An action applying to
// someone else (e.g. an old employer) is not interchangeable with this one.
func clauseCheck(f policy.Fact, id string) (policy.Check, bool) {
	if id == "" || f.Actor == nil || f.Actor.Basis == "ambiguous" {
		return policy.Check{}, false
	}
	for _, c := range f.Checks {
		if c.ID != id || c.Jurisdiction != f.Scope.Jurisdiction || c.Program != f.Scope.Program || c.Topic != f.Scope.Topic || c.SubjectType != f.Scope.SubjectType || c.EventType != f.Scope.EventType {
			continue
		}
		a := *f.Actor
		switch {
		case c.Topic == "就业" && c.SubjectType == "受养人":
			if a.Action != "employment" || a.Related != "sponsor" || a.Target != "spouse" && a.Target != "dependant" && a.Target != "child" {
				continue
			}
		case c.Topic == "父母" && c.SubjectType == "父母":
			if a.Action != "sponsorship" || a.Target != "parent" || a.Related != "sponsor" {
				continue
			}
		case c.Topic == "暂时离港":
			if a.Action != "absence" {
				continue
			}
		case policy.ChangeJob(c.Topic):
			if a.Action != "job_change" || a.Target != "applicant" || a.Related != "new_employer" {
				continue
			}
		case c.Topic == "文件豁免":
			if a.Target == "former_employer" {
				continue
			}
		case c.Topic == "CSPA":
			if a.Action != "age_calculation" {
				continue
			}
		}
		return c, true
	}
	return policy.Check{}, false
}

func clausePositions(in BodyInput) map[string]policy.Fact {
	out := map[string]policy.Fact{}
	for _, f := range in.Review.Facts {
		out[f.FactRef] = f
	}
	return out
}

func uniqueSpan(text, quote string) *policy.Span {
	if quote == "" || strings.Index(text, quote) != strings.LastIndex(text, quote) {
		return nil
	}
	i := strings.Index(text, quote)
	return policy.NewSpan(text, i, i+len(quote))
}

func spansIntersect(a, b *policy.Span) bool {
	return a != nil && b != nil && a.StartUTF16 < b.EndUTF16 && b.StartUTF16 < a.EndUTF16
}

// Preserve separate findings when two matters have exactly the same text.
// For repeated text without a verified offset no edit may depend upon it.
func (r *BodyResult) orderClauseFindings(in BodyInput, blocks map[string]BodyBlock) {
	positions := clausePositions(in)
	order := map[string]int{}
	for i, b := range in.Blocks {
		order[b.ID] = i
	}
	type key struct {
		block, ref, code string
		span             policy.Span
	}
	index := map[key]int{}
	out := make([]Finding, 0, len(r.Findings))
	for _, f := range r.Findings {
		if f.Span == nil {
			if p, ok := positions[f.FactRef]; ok && p.Quote == f.Before {
				f.Span = p.Span
			} else {
				f.Span = uniqueSpan(blocks[f.BlockID].Text, f.Before)
			}
		}
		if f.Span != nil {
			k := key{f.BlockID, f.FactRef, f.IssueCode, *f.Span}
			if n, ok := index[k]; ok {
				p := &out[n]
				if p.Reason != f.Reason && !strings.Contains(p.Reason, f.Reason) {
					p.Reason += " " + f.Reason
				}
				if f.Severity == "blocking" {
					p.Severity = "blocking"
				}
				if len(p.EvidenceIDs) == 0 {
					p.EvidenceIDs = f.EvidenceIDs
				}
				continue
			}
			index[k] = len(out)
		}
		out = append(out, f)
	}
	slices.SortStableFunc(out, func(a, b Finding) int {
		if a.BlockID != b.BlockID {
			return order[a.BlockID] - order[b.BlockID]
		}
		if a.Span == nil && b.Span == nil {
			return 0
		}
		if a.Span == nil {
			return 1
		}
		if b.Span == nil {
			return -1
		}
		return a.Span.StartUTF16 - b.Span.StartUTF16
	})
	r.Findings = out
}
