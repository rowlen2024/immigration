// 独立原文先提取未覆盖事项，再按事项独立核验。已有关联的范围由版本维护处理。
package maintenance

import (
	"encoding/json"
	"slices"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

const maxDiscoveryItems = 8

// 只提供同一份原文已经覆盖的范围和短引，禁止把草稿、旧模型回答或其他来源正文送入提取请求。
type discoveryScope struct {
	policy.Scope
	ValidFrom  string `json:"valid_from"`
	ValidUntil string `json:"valid_until"`
	Quote      string `json:"quote,omitempty"`
}

type discoveryWork struct {
	Existing []discoveryScope `json:"existing"`
	pending  []policy.Rule
}

// discoveryQueue 跨额度窗口只保留通过本地校验的结构化候选。下次仍从独立核验开始。
type discoveryQueue struct {
	Settings uint64        `json:"settings"`
	Items    []policy.Rule `json:"items"`
}

func (w *discoveryWork) restore(raw *string, revision uint64) {
	if raw == nil {
		return
	}
	var q discoveryQueue
	if json.Unmarshal([]byte(*raw), &q) == nil && q.Settings == revision && len(q.Items) <= maxDiscoveryItems {
		w.pending = q.Items
	}
}

func (w *discoveryWork) checkpoint(revision uint64) (*string, error) {
	if len(w.pending) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(discoveryQueue{Settings: revision, Items: w.pending})
	if err != nil {
		return nil, err
	}
	encoded := string(data)
	return &encoded, nil
}

func (w *discoveryWork) link(rows []repository.KnowledgePolicy, url string) error {
	w.Existing = make([]discoveryScope, 0, len(rows))
	for _, row := range rows {
		d := row.Snapshot
		if !evidence.ScopeOK(d.Scope, true) || !evidence.Date(d.ValidFrom) || d.ValidUntil != "" && !evidence.Date(d.ValidUntil) {
			return ai.ErrBlocked
		}
		entry := discoveryScope{Scope: d.Scope, ValidFrom: d.ValidFrom, ValidUntil: d.ValidUntil}
		for _, s := range d.Sources {
			if policyfetch.ResourceURL(s.URL) == url && evidence.Text(s.Quote, 280) && !officialCommand.MatchString(s.Quote) {
				entry.Quote = s.Quote
				break
			}
		}
		w.Existing = append(w.Existing, entry)
	}
	return nil
}

func overlaps(a, b policy.Rule) bool {
	return (a.ValidUntil == "" || a.ValidUntil > b.ValidFrom) && (b.ValidUntil == "" || b.ValidUntil > a.ValidFrom)
}

func sameMatter(a, b policy.Rule) bool {
	return evidence.ScopeIndex(a.Scope) == evidence.ScopeIndex(b.Scope) && overlaps(a, b)
}

// 同一事项的日期、结论、条件与例外都一致时，另一官方文件重申该规则无需建立替代版本。
func sameStatement(a, b policy.Rule) bool {
	return sameMatter(a, b) && a.ValidFrom == b.ValidFrom && a.ValidUntil == b.ValidUntil && a.EffectiveOn == b.EffectiveOn &&
		a.Conclusion == b.Conclusion && a.Conditions == b.Conditions && a.Exceptions == b.Exceptions
}

// 本地校验重新绑定原件，不能把暂存的来源或页码当作授权。
func (cfg Authorization) checkCandidate(candidate policy.Rule, src []Material, today string) (Decision, error) {
	if len(src) != 1 || len(candidate.Sources) != 1 || policyfetch.ResourceURL(candidate.Sources[0].URL) != policyfetch.ResourceURL(src[0].URL) {
		return Decision{}, errEvidence
	}
	candidate.Sources = slices.Clone(candidate.Sources)
	candidate.Sources[0].URL = policyfetch.ResourceURL(src[0].URL)
	observed := candidate.ValidFrom == ""
	if observed {
		candidate.ValidFrom = today
	}
	out := Decision{Action: "create", Rule: candidate}
	if err := cfg.checkOfficialEvidence(&out, src, today, observed); err != nil {
		return Decision{}, errEvidence
	}
	return out, nil
}

func (cfg Authorization) parseDiscovery(raw string, src []Material, today string) ([]policy.Rule, error) {
	data := officialReply(raw)
	var list []json.RawMessage
	if !officialFields(data, map[string]any{"items": &list}) {
		var d Decision
		if !parseOfficialDecision(raw, nil, src, false, &d) || d.Action != "irrelevant" {
			return nil, errExtract
		}
		return nil, nil
	}
	if len(list) == 0 || len(list) > maxDiscoveryItems {
		return nil, errExtract
	}
	var items []policy.Rule
	for _, item := range list {
		var d Decision
		if !parseOfficialDecision(string(item), nil, src, false, &d) || d.Action != "create" {
			return nil, errExtract
		}
		if _, err := cfg.checkCandidate(d.Rule, src, today); err != nil {
			return nil, err
		}
		duplicate := false
		for _, prior := range items {
			if !sameMatter(prior, d.Rule) {
				continue
			}
			if !sameOfficialFacts(prior, d.Rule) {
				return nil, ai.ErrConflict
			}
			duplicate = true
			break
		}
		if !duplicate {
			items = append(items, d.Rule)
		}
	}
	return items, nil
}

// discover 每次返回一条独立核准的决定。领取方在同一租约内继续处理剩余候选。
func (cfg Authorization) discover(src []Material, today string, call officialCall) (Decision, error) {
	in, err := cfg.prepareOfficialInput(nil, src, today)
	if err != nil {
		return Decision{}, err
	}
	work := cfg.discovery
	request := struct {
		officialInput
		Discovery *discoveryWork `json:"discovery"`
	}{in, work}
	if len(work.pending) == 0 {
		buf, err := json.Marshal(request)
		if err != nil {
			return Decision{}, err
		}
		var items []policy.Rule
		err = call(ExtractInstruction, string(buf), func(raw string) (string, error) {
			var parseErr error
			items, parseErr = cfg.parseDiscovery(raw, src, today)
			if parseErr != nil {
				return "", parseErr
			}
			if len(items) == 0 {
				return "irrelevant", nil
			}
			return "create", nil
		})
		if err != nil {
			return Decision{}, err
		}
		work.pending = items
	}
	out := Decision{Action: "irrelevant"}
	observed := false
	if len(work.pending) > 0 {
		observed = work.pending[0].ValidFrom == ""
		out, err = cfg.checkCandidate(work.pending[0], src, today)
		if err != nil {
			return Decision{}, err
		}
		request.Candidate = officialPromptRule(out.Rule)
	}
	buf, err := json.Marshal(request)
	if err != nil {
		return Decision{}, err
	}
	err = call(VerifyInstruction, string(buf), func(raw string) (string, error) {
		if !verifyOfficialDecision(raw, out, observed, false) {
			return "", errVerify
		}
		return out.Action, nil
	})
	if err != nil {
		return Decision{}, err
	}
	return out, nil
}
