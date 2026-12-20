package seo

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
)

// Sentence references belong to a single model call. The editor still receives
// the exact text and the original block ID, never offsets supplied by a model.
type reviewBlock struct {
	ID        string           `json:"id"`
	Kind      string           `json:"kind"`
	Heading   string           `json:"heading,omitempty"`
	Sentences []reviewSentence `json:"sentences"`
}

type reviewSentence struct {
	Ref  string `json:"ref"`
	Text string `json:"text"`
}

var reviewPairs = map[rune]rune{'“': '”', '‘': '’', '（': '）', '(': ')', '「': '」', '『': '』', '"': '"'}

func reviewBlocks(in BodyInput) []reviewBlock {
	out := make([]reviewBlock, 0, len(in.Blocks))
	for _, b := range in.Blocks {
		block := reviewBlock{ID: b.ID, Kind: b.Kind, Heading: b.Heading}
		start := 0
		add := func(end int) {
			if text := strings.TrimSpace(b.Text[start:end]); text != "" {
				ref := fmt.Sprintf("%s.S%d", b.ID, len(block.Sentences)+1)
				block.Sentences = append(block.Sentences, reviewSentence{ref, text})
			}
			start = end
		}
		// Keep quoted misconceptions and decimals intact. A delimiter within
		// parenthetical exceptions is not a safe replacement boundary.
		var closing []rune
		for i, r := range b.Text {
			if n := len(closing); n > 0 && r == closing[n-1] {
				closing = closing[:n-1]
			} else if end, ok := reviewPairs[r]; ok {
				closing = append(closing, end)
			} else if len(closing) == 0 && strings.ContainsRune("。！？!?；;\n", r) {
				add(i + utf8.RuneLen(r))
			}
		}
		add(len(b.Text))
		out = append(out, block)
	}
	return out
}

// FactSentences keeps policy matches and reviewer references on the same boundaries.
func FactSentences(in BodyInput) [][]string {
	out := make([][]string, len(in.Blocks))
	for i, b := range reviewBlocks(in) {
		for _, s := range b.Sentences {
			out[i] = append(out[i], s.Text)
		}
	}
	return out
}

func reviewReferences(in BodyInput) map[string]BodyBasis {
	out := make(map[string]BodyBasis)
	for _, b := range reviewBlocks(in) {
		for _, s := range b.Sentences {
			out[s.Ref] = BodyBasis{b.ID, s.Text}
		}
	}
	return out
}

func referencedFinding(raw json.RawMessage, refs map[string]BodyBasis, checks []policy.Check) (Finding, error) {
	var ref, id string
	f := Finding{Severity: "blocking"}
	if decodeObject(raw, map[string]any{"ref": &ref, "kind": &f.Kind, "reason": &f.Reason, "after": &f.After, "evidence_id": &id}) != nil || !validText(f.Reason, 200) ||
		!plain(f.After, 300) || Sensitive(f.After) || (id != "" && f.Kind != "policy") {
		return Finding{}, errFormat
	}
	source, ok := refs[ref]
	if !ok {
		return Finding{}, errFormat
	}
	f.Before, f.BlockID = source.Quote, source.BlockID
	f.Basis = []BodyBasis{{f.BlockID, shortQuote(f.Before)}}
	switch f.Kind {
	case "policy":
		// A model can only select an existing checked record, not write a new fact.
		if f.After != "" {
			return Finding{}, errFormat
		}
		for _, p := range checks {
			if id != "" && p.ID == id && validText(p.Conclusion, 300) {
				f.EvidenceIDs = []string{id}
				f.After = p.Conclusion
				break
			}
		}
	case "wording", "duplicate":
		f.Severity = "advisory"
	case "conflict", "arithmetic":
		if f.After != "" {
			return Finding{}, errFormat
		}
	default:
		return Finding{}, errFormat
	}
	if !validText(f.Before, 300) {
		f.Before = shortQuote(f.Before)
		f.After = ""
		f.Reason = "原句较长，请结合整段手动核对。" + shortQuote(f.Reason)
	}
	return f, nil
}
