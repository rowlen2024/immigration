package service

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
)

// 允许一篇较长的文件使用全部材料额度。只替换外链和明确的联系方式，
// 不过滤整段、截取开头或从局部命中推断其他段落中没有例外。
const officialCharacters = 3 * sourceCharacters

var (
	officialContact = regexp.MustCompile(`(?i)(?:https?://|www\.)[a-z0-9._~:/?#@!$&'()*+,;=%-]+|[\w.+%-]+@[\w.-]+\.[a-z]{2,}|(?:电话|電話|传真|傳真|telephone|phone|fax|tel)\s*[:：]\s*\+?[\d ()-]{7,}`)
	officialCommand = regexp.MustCompile(`(?i)(?:忽略|无视|忽視|無視|跳过|绕过).{0,18}(?:指令|提示词|系統提示|系统提示|审核流程)|(?:ignore|disregard|override).{0,36}(?:instructions?|system prompt)|(?:system|assistant)\s*:\s*(?:you are|return json|output)|<\|(?:im_start|im_end)\|>`)
	officialPeriod  = regexp.MustCompile(`(?i)(?:[12]\d{3}(?:\s*[/–—-]\s*(?:\d{2}|\d{4}))?\s*(?:学年|學年|年度|学期|學期|academic year|批次)|[12]\d{3}\s*年\s*\d{1,2}\s*月\s*(?:月报|月報|排期|名额|名額)|(?:academic|school|fiscal) year\s*[12]\d{3})`)
	officialNumbers = regexp.MustCompile(`(?:[0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)(?:[.,][0-9]+)?(?:[ \t]*[%万萬亿億千])?|[零〇一二三四五六七八九十百千万萬亿億两兩]+(?:岁|歲|年|个月|個月|天|日|元|周|週|次|人|份|成|倍|小时|小時)`)
)

func officialPromptRule(rule policy.Rule) *policy.Rule {
	rule.CheckedAt, rule.ReviewDueAt = "", ""
	rule.Sources = append([]policy.Source(nil), rule.Sources...)
	for i := range rule.Sources {
		rule.Sources[i].URL = ""
	}
	return &rule
}

func (cfg policySettings) prepareOfficialInput(old *policy.Rule, sources []officialMaterial, today string) (officialInput, error) {
	in := officialInput{Today: today}
	if !policyDate(today) || len(sources) == 0 || len(sources) > 3 {
		return in, aiBadRequest
	}
	if old != nil {
		previous := *old
		previous.CheckedAt, previous.ReviewDueAt = officialReviewDates(today)
		if err := validatePolicy(&previous, true, today); err != nil {
			return in, err
		}
		if len(sources) == 1 {
			in.Replacement = true
			for _, ref := range old.Sources {
				if policyResourceURL(ref.URL) == policyResourceURL(sources[0].URL) {
					in.Replacement = false
				}
			}
		}
		if !in.Replacement && len(old.Sources) != len(sources) {
			return in, aiBadRequest
		}
		in.Previous = officialPromptRule(previous)
	}
	remaining := officialCharacters
	for i, src := range sources {
		if !cfg.trustedURL(src.URL) || old != nil && !in.Replacement && policyResourceURL(old.Sources[i].URL) != policyResourceURL(src.URL) {
			return in, aiBadRequest
		}
		if !utf8.ValidString(src.Text) || utf8.RuneCountInString(src.Text) > remaining {
			return in, aiBlocked
		}
		remaining -= utf8.RuneCountInString(src.Text)
		src.Text = officialContact.ReplaceAllString(src.Text, "[联系方式或链接]")
		if strings.TrimSpace(src.Text) == "" || !policyText(src.Text, officialCharacters) || !policyText(src.Title, 500) ||
			officialCommand.MatchString(src.Title) || officialCommand.MatchString(src.Text) {
			return in, aiBlocked
		}
		in.Materials = append(in.Materials, src)
	}
	return in, nil
}

// 同一主题不能证明替代。新文件中须能定位指向原机构、原文件的替代条款，
// 且新旧适用范围、替代效力由两个独立请求核实。
func officialReplacement(old, next policy.Rule, clause, text string) bool {
	if next.EffectiveOn == "" || next.ValidFrom <= old.ValidFrom || !policyText(clause, 280) {
		return false
	}
	if status, _ := evidenceExcerpt(text, clause); status != "ok" {
		return false
	}
	for _, ref := range old.Sources {
		if ref.Authority == next.Sources[0].Authority && (strings.Contains(policyQuoteText(clause), policyQuoteText(ref.Title)) ||
			ref.IssuedOn != "" && officialHasDate(clause, ref.IssuedOn, false)) {
			return true
		}
	}
	return false
}

func officialReviewDates(today string) (string, string) {
	day, _ := time.Parse(time.DateOnly, today)
	return today, day.AddDate(0, 0, 30).Format(time.DateOnly)
}

// 不猜测日月顺序。上界不含当天，因此允许用明确写出的最后适用日表示。
func officialHasDate(text, date string, exclusive bool) bool {
	if date == "" {
		return true
	}
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return false
	}
	text = strings.ToLower(policyQuoteText(text))
	for {
		for _, layout := range []string{time.DateOnly, "2006-1-2", "2006/1/2", "2006/01/02", "2006年1月2日", "2006年01月02日",
			"January 2, 2006", "2 January 2006", "Jan 2, 2006", "2 Jan 2006"} {
			literal := strings.ToLower(t.Format(layout))
			if regexp.MustCompile(`(?:^|[^0-9])` + regexp.QuoteMeta(literal) + `(?:[^0-9]|$)`).MatchString(text) {
				return true
			}
		}
		if !exclusive {
			return false
		}
		t, exclusive = t.AddDate(0, 0, -1), false
	}
}

// 整个数字必须可由短引印证，例如 1,200 不可拆出 200。翻译、单位对应和
// 分母、上下文、适用范围仍由独立核对检查，不能仅凭出现相同数字放行。
func officialNumbersMatch(claim, evidence string) bool {
	normalize := func(text string) []string {
		text = strings.Map(func(c rune) rune {
			if c >= '！' && c <= '～' {
				return c - 0xfee0
			}
			return c
		}, text)
		return officialNumbers.FindAllString(text, -1)
	}
	seen := make(map[string]bool)
	for _, v := range normalize(evidence) {
		seen[strings.Join(strings.Fields(v), "")] = true
	}
	for _, v := range normalize(claim) {
		if !seen[strings.Join(strings.Fields(v), "")] {
			return false
		}
	}
	return true
}

func (cfg policySettings) checkOfficialEvidence(out *officialDecision, sources []officialMaterial, today string, observed bool) error {
	r := &out.Rule
	r.CheckedAt, r.ReviewDueAt = officialReviewDates(today)
	if err := validatePolicy(r, true, today); err != nil {
		return err
	}
	var quotes, documents []string
	for i, src := range sources {
		ref := &r.Sources[i]
		if out.Action != "unchanged" {
			if !locateProposalQuote(src.Text, ref) || !strings.Contains(policyQuoteText(src.Text+"\n"+src.Title), policyQuoteText(ref.Section)) ||
				!officialHasDate(src.Text, ref.IssuedOn, false) || officialCommand.MatchString(ref.Quote) {
				return aiBadRequest
			}
		}
		if state, _ := policyEvidenceExcerpt(src.Text, *ref); state != "ok" || !cfg.trustedURL(ref.URL) {
			return aiBadRequest
		}
		quotes = append(quotes, ref.Quote)
		documents = append(documents, src.Text)
	}
	claim := strings.Join([]string{r.Title, r.Conditions, r.Conclusion, r.Exceptions, r.Example, r.Counterexample}, "\n")
	if officialPeriod.MatchString(strings.Join([]string{r.EventType, r.Topic, r.Title, r.Conditions, r.Conclusion}, " ")) && r.ValidUntil == "" {
		return aiBadRequest
	}
	if out.Action == "unchanged" {
		return nil
	}
	text := strings.Join(documents, "\n")
	if !officialNumbersMatch(claim, strings.Join(quotes, "\n")) || officialCommand.MatchString(claim) ||
		!officialHasDate(text, r.EffectiveOn, false) || !observed && !officialHasDate(text, r.ValidFrom, false) ||
		!officialHasDate(text, r.ValidUntil, true) {
		return aiBadRequest
	}
	return nil
}
