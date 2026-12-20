package seo

import (
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

type FieldFacts struct {
	Title       []string `json:"title"`
	Description []string `json:"description"`
}

// The extractor assigns a full sentence to each reference, but a published
// conclusion can include a following exception or limitation. Only extend an
// unambiguous first sentence, never a later occurrence or another block.
func factContainsConclusion(excerpt string, f policy.Fact, c policy.Check) bool {
	if f.Status != "matched" || f.Role != "assertion" || f.Quote == "" || c.Conclusion == "" {
		return false
	}
	// Older receipts have no context classification. A guided preview can
	// classify a sentence as a hypothetical even when its role is assertion.
	if f.TableCell != nil || f.ContextKind != "" && f.ContextKind != "claim" || f.Actor != nil && !clauseSource(f) {
		return false
	}
	first, rule := policyStatements(f.Quote), policyStatements(c.Conclusion)
	if first == "。" || strings.ContainsAny(f.Quote, "\r\n") {
		return false
	}
	if first == rule {
		return true
	}
	if !strings.HasPrefix(rule, first) || strings.Count(excerpt, f.Quote) != 1 {
		return false
	}
	// The review receipt is bound to block texts joined with a newline.
	// Treat even a line break within a block as an uncertain boundary.
	start := strings.Index(excerpt, f.Quote)
	line := excerpt[start:]
	if end := strings.IndexAny(line, "\r\n"); end >= 0 {
		line = line[:end]
	}
	return strings.HasPrefix(policyStatements(line), rule)
}

func boundChecks(excerpt string, facts []policy.Fact) []policy.Check {
	var out []policy.Check
	for _, f := range facts {
		for _, c := range f.Checks {
			if factContainsConclusion(excerpt, f, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func fieldFacts(r Result, excerpt string, facts []policy.Fact) *FieldFacts {
	refs := func(text string) []string {
		ids := []string{}
		for _, f := range facts {
			if f.Status != "matched" {
				continue
			}
			for _, c := range f.Checks {
				if factContainsConclusion(excerpt, f, c) && strings.Contains(policyStatements(text), policyStatements(c.Conclusion)) ||
					mentionsRule(text, c) && quotedFact(r.Basis, f.Quote) {
					ids = append(ids, f.FactRef)
					break
				}
			}
		}
		return ids
	}
	return &FieldFacts{Title: refs(r.Suggestion.Title), Description: refs(r.Suggestion.Description)}
}

var eb5Label = regexp.MustCompile(`(?i)EB[-‑－]?5`)

func eb5Digits(text string) []int {
	word := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
	}
	var digits []int
	for _, m := range eb5Label.FindAllStringIndex(text, -1) {
		if m[0] > 0 && word(text[m[0]-1]) || m[1] < len(text) && word(text[m[1]]) {
			continue
		}
		// Do not hide part of a number, a currency amount or a duration.
		suffix := strings.TrimSpace(text[m[1]:])
		if !strings.HasPrefix(suffix, "年龄") && len(figure.FindString("5"+suffix)) > 1 {
			continue
		}
		digits = append(digits, m[1]-1)
	}
	return digits
}

// Apply only to the validation copy of a linked rewrite. The source must
// already name this programme. Other figures in the same sentence still
// pass through the usual claim, citation and number checks.
func reviewedCodes(in Input, field string) string {
	if in.Extra == nil || in.Extra.ReviewRevision == "" {
		return field
	}
	digits := eb5Digits(field)
	if len(digits) == 0 || len(eb5Digits(in.Excerpt)) == 0 {
		return field
	}
	var s strings.Builder
	start := 0
	for _, digit := range digits {
		s.WriteString(field[start:digit])
		s.WriteString("号")
		start = digit + 1
	}
	s.WriteString(field[start:])
	return s.String()
}

func quotedFact(basis []Basis, quote string) bool {
	for _, b := range basis {
		if b.Source == "excerpt" && strings.TrimSpace(b.Quote) != "" && (strings.Contains(quote, b.Quote) || strings.Contains(b.Quote, quote)) {
			return true
		}
	}
	return false
}
