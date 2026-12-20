package service

import (
	"fmt"
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

// Only allow a hint to identify one of the scopes already supported by the
// selected material. Two plans in a subject are alternatives, not proof that
// their respective rights or limits apply to the same person.
type factIntent struct {
	scope        policy.Scope
	alternatives []policy.Scope
	missing      string
}

func locateFacts(in FactRequest, today string) (factProof, error) {
	var proof factProof
	hints := map[string]policy.FactHint{}
	for _, h := range in.Hints {
		if h.FactRef == "" || hints[h.FactRef].FactRef != "" || !policyScopeOK(h.Scope, false) ||
			h.EventDate != "" && !policyDate(h.EventDate) || h.Historical && h.EventDate == "" {
			return proof, aiBadRequest
		}
		hints[h.FactRef] = h
	}
	if !in.ReviewOptions.Valid() {
		return proof, aiBadRequest
	}
	if in.ReviewMode != nil {
		proof.mode, proof.blocks = *in.ReviewMode, len(in.Blocks)
		if proof.mode == policy.Clause {
			proof.rules = clauseRuleVersion
		}
	}
	tables, err := tableRows(in)
	if err != nil {
		return proof, err
	}
	seen := map[factQuery]bool{}
	var omitted []string
	omit := func(block, reason string) {
		omitted = appendDistinct(omitted, block)
		proof.reasons = appendDistinct(proof.reasons, reason)
	}
	offset := 0
	var blockText string
	record := func(a factAnchor, choice factIntent) error {
		h := hints[a.ref]
		delete(hints, a.ref)
		q, err := choice.narrow(h, today)
		if err != nil {
			return err
		}
		if !seen[q] && len(seen) >= maxFactScopes {
			omit(a.block, "scope_limit")
		} else if len(proof.anchors) >= maxFactPositions {
			omit(a.block, "position_limit")
		} else {
			seen[q] = true
			if proof.mode == policy.Clause {
				span := policy.NewSpan(blockText, a.start, a.end)
				if span == nil {
					return aiBadRequest
				}
				a.span = *span
				if a.actor.Target == "" {
					a.actor = policy.Actor{Target: "unknown", Related: "none", Action: "unknown", Basis: "ambiguous"}
					if a.cell != nil {
						a.actor = policy.Actor{Target: "applicant", Related: "none", Action: clauseAction(q.scope.Topic), Basis: "section"}
					}
				}
			}
			a.start, a.end, a.query = offset+a.start, offset+a.end, q
			proof.anchors = append(proof.anchors, a)
		}
		return nil
	}
	subject := searchFact(in.Subject)
	for i, sentences := range seo.FactSentences(in.BodyInput) {
		b := in.Blocks[i]
		blockText = b.Text
		if policy.IsGuided(proof.mode) && b.Kind == "table_row" {
			row := tables[b.ID]
			if len(row.programs) > 0 {
				if cells, ok := row.cells(b); ok {
					for j, a := range cells {
						a.ref = fmt.Sprintf("%s.S1.F%d", b.ID, j+1)
						if err := record(a, factIntent{scope: a.query.scope}); err != nil {
							return proof, err
						}
					}
					offset += len(b.Text) + 1
					continue
				}
			}
			// Preserve ambiguous positions for manual inspection, never assign
			// a neighbouring column's programme or issue an SEO ticket.
			omit(b.ID, "ambiguous_table")
		}
		cursor := 0
		local := factSection{subject: subject, heading: searchFact(b.Heading), kind: b.Kind}
		for j, original := range sentences {
			// Find from the previous end, so a repeated sentence always has a
			// distinct location. Never find offsets in folded or alias text.
			start := cursor + strings.Index(b.Text[cursor:], original)
			if start < cursor {
				return proof, aiBadRequest
			}
			cursor = start + len(original)
			sentence := searchFact(original)
			if proof.mode == policy.Clause && b.Kind != "table_row" {
				for k, item := range local.clauseFacts(original) {
					a := factAnchor{
						ref: fmt.Sprintf("%s.S%d.F%d", b.ID, j+1, k+1), block: b.ID,
						role: item.role, actor: item.actor,
						start: start + item.start, end: start + item.end,
					}
					if err := record(a, item.intent); err != nil {
						return proof, err
					}
				}
				continue
			}
			options := local.intents(sentence)
			if policy.IsGuided(proof.mode) && b.Kind == "table_row" {
				options = []factIntent{{scope: policy.Scope{}, missing: "program topic"}}
			}
			for k, choice := range options {
				a := factAnchor{
					ref: fmt.Sprintf("%s.S%d.F%d", b.ID, j+1, k+1), block: b.ID, role: factRole(sentence),
					start: start, end: cursor,
				}
				if err := record(a, choice); err != nil {
					return proof, err
				}
			}
		}
		offset += len(b.Text) + 1
	}
	if len(hints) != 0 {
		return proof, aiBadRequest
	}
	proof.overflow = strings.Join(omitted, "、")
	return proof, nil
}

func scopeIncludes(scope, filter policy.Scope) bool {
	a, b := policyScopeIndex(scope), policyScopeIndex(filter)
	return (b.Jurisdiction == "" || b.Jurisdiction == a.Jurisdiction) &&
		(b.Program == "" || b.Program == a.Program) &&
		(b.Topic == "" || b.Topic == a.Topic) &&
		(b.SubjectType == "" || b.SubjectType == a.SubjectType) &&
		(b.EventType == "" || b.EventType == a.EventType)
}

func (intent factIntent) narrow(h policy.FactHint, today string) (factQuery, error) {
	q := factQuery{scope: intent.scope, date: h.EventDate, historical: h.Historical, missing: intent.missing}
	if h.FactRef != "" {
		if len(intent.alternatives) > 0 {
			count := 0
			var selected policy.Scope
			for _, option := range intent.alternatives {
				if scopeIncludes(option, h.Scope) {
					selected = option
					count++
				}
			}
			if count == 0 {
				return q, policyInvalid("请选择原句涉及的计划、对象和事项。")
			}
			if count == 1 {
				q.scope, q.missing = selected, ""
			}
		} else if !scopeIncludes(intent.scope, h.Scope) {
			return q, policyInvalid("提示与原文中的政策范围不一致，请重新核对。")
		}
	}
	if q.missing != "" {
		return q, nil
	}
	if q.date == "" && q.scope.EventType != "当前" {
		q.missing = "event_date"
	}
	if q.date != "" && (q.date < today && !q.historical || q.date > today && q.historical) {
		q.missing = "historical"
	}
	return q, nil
}

func missingFactReason(field string) string {
	switch field {
	case "event_date":
		return "该事项须按办理事件匹配，请确认相应日期。过去的事件需选择历史模式。"
	case "historical":
		return "请核对事件日期和历史模式，不能把过去的办理事件视为现行规则。"
	case "program":
		return "多个计划均可能适用，请明确该句所指的计划。"
	case "program subject_type":
		return "请先在正文注明保证人所属计划及受养人身份，再核对签证有效期或失效情形。"
	case "subject_type":
		return "请在正文明确适用对象，不能只按相似事项判断。"
	case "event_type":
		return "请核对院校、课程、招生批次与资料适用范围。招生说明不能直接证明学费金额。"
	default:
		return "请在正文明确适用对象、办理情形和时间，拆开多列比较后再核对。"
	}
}

var factSpellings = strings.NewReplacer(
	"高端人才通行證計劃", "高才通", "高端人才通行证计划", "高才通", "输入内地人才计划", "专才", "輸入內地人才計劃", "专才",
	"优秀人才入境计划", "优才", "優秀人才入境計劃", "优才", "新资本投资者入境计划", "新CIES", "新資本投資者入境計劃", "新CIES",
	"居於", "居于", "離港", "离港", "通常居於", "通常居住", "入學", "入学", "就讀", "就读", "讀書", "读书",
	"學年", "学年", "學位", "学位", "僱傭", "雇佣", "轉職", "转职", "申請", "申请", "認可", "认可",
	"內地", "内地", "保證人", "保证人", "簽證", "签证", "帳戶", "账户",
	"淨資產", "净资产", "審查", "审查", "僱員", "雇员", "間斷", "间断", "約滿", "约满", "合約", "合约",
)

func searchFact(text string) string {
	return strings.ToUpper(factSpellings.Replace(policy.SearchText(text)))
}

func mentions(s string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(s, term) {
			return true
		}
	}
	return false
}

var quoteAndClaim = regexp.MustCompile(`["”」』][^"“”「」『』]{6,}(?:必须|不得|连续|条件|受雇|获准|生效|期限|万港元|年龄|可申请)`)

func factRole(s string) string {
	switch {
	case strings.HasSuffix(s, "？") || strings.HasSuffix(s, "?"):
		return "question"
	case quoteAndClaim.MatchString(s):
		return "assertion"
	case mentions(s, "辟谣", "误解", "误读", "并不属实", "这是错", "这是把", "与现行政策不符"):
		return "refutation"
	case mentions(s, "有人说", "误以为", "谣言", "据说", "有说法", "传言"):
		return "quote"
	case mentions(s, "＝", "=") && mentions(s, "减", "－", "-", "+", "加", "×", "÷"):
		return "calculation"
	case mentions(s, "行业实践", "实务观察", "经验来看", "有分析指出", "客户反馈"):
		return "experience"
	default:
		return "assertion"
	}
}

var foreignJurisdiction = regexp.MustCompile(`加拿大|澳大利亚|新加坡|英国|日本|新西兰|澳門|澳门|美国|希腊|马耳他|泰国|葡萄牙|爱尔兰`)

// The fallback context never crosses a block. A comparison or an explicit
// change of jurisdiction breaks inheritance within a paragraph too.
type factSection struct {
	subject, heading, prior, kind string
	comparison                    bool
}

func (b *factSection) intents(s string) []factIntent {
	var options []factIntent
	add := func(scope policy.Scope) {
		for _, o := range options {
			if o.scope == scope {
				return
			}
		}
		options = append(options, factIntent{scope: scope})
	}
	context := b.heading + " " + b.subject
	if b.kind == "faq" || b.kind == "table_row" {
		b.prior = ""
	}
	names := programNames(s)
	if len(names) > 0 || foreignJurisdiction.MatchString(s) || isEB5(s) {
		b.prior = s
	}
	// Never carry account limits or a right to work into a foreign program
	// simply because the two happen to share an article.
	hk := !foreignJurisdiction.MatchString(s) && (!foreignJurisdiction.MatchString(b.prior+" "+context) || len(names) > 0 || strings.Contains(s, "香港"))
	if isEB5(s) || len(names) == 0 && !mentions(s, "香港", "加拿大", "新加坡", "英国", "澳大利亚") && isEB5(b.prior+" "+context) {
		eb5Intents(s, add)
		return options
	}
	if !hk {
		return options
	}
	if len(names) > 1 && (b.kind == "table_row" || mentions(s, "对比维度", "申请核心依据")) {
		b.comparison = true
	}
	if b.comparison {
		// A flattened comparison row has lost its cell boundaries. Keep its
		// locations visible, but don't assign a guessed programme to a cell.
		return []factIntent{{scope: policy.Scope{Jurisdiction: "香港"}, missing: "program topic"}}
	}
	// A list of tasks or an invitation to compare plans is not in itself a
	// statement about rights, approval deadlines or documentary requirements.
	if mentions(s, "梳理", "服务重点", "协助", "规划", "建议重点核对", "资深团队", "各有", "每个环节", "核心事项", "核心步骤", "有相应要求") &&
		!mentions(s, "须", "期限", "不超过", "以上", "以下", "无需", "不得", "一定", "可以", "保证", "才能", "享有", "获准", "万港元", "天", "个月", "小时", "周内", "年内", "日内", "日前", "%") {
		return options
	}

	inherited := names
	if len(inherited) == 0 {
		for _, source := range []string{b.prior, b.heading, b.subject} {
			inherited = programNames(source)
			if len(inherited) > 0 {
				break
			}
		}
	}
	familyContext := b.prior + " " + context
	if len(names) > 0 {
		familyContext = context
	}
	familyIntents(s, familyContext, inherited, add)
	if len(inherited) == 0 && !mentions(s+" "+familyContext, "人才计划", "人才家长") &&
		mentions(s, "孩子", "受养", "子女") && mentions(s, "保证人", "主申请人") && mentions(s, "失效", "同步续签", "持续有效", "续签失败", "签证状态") {
		options = append(options, factIntent{scope: policy.Scope{Jurisdiction: "香港", Topic: "保证人签证失效"}, missing: "program subject_type"})
	}
	if mentions(s, "香港大学", "港大", "HKU") && mentions(s, "建筑学硕士", "MARCH") {
		scope := hkScope("港大", "建筑学硕士资助", "学生")
		if mentions(s, "截止", "招生") && mentions(s, "两年制", "二年制", "2年制") && mentions(s, "全日制") && !mentions(s, "非全日制") && mentions(s, "2027年1月4日", "2027-01-04") {
			add(scope)
		} else {
			options = append(options, factIntent{scope: scope, missing: "event_type"})
		}
	}
	if len(inherited) == 1 {
		for _, scope := range visaIntents(inherited[0], s) {
			add(scope)
		}
		return options
	}
	if len(inherited) < 2 {
		return options
	}
	// A role repeated in two columns cannot be attributed by picking the
	// first plan. Explicit, independently named clauses remain attributable.
	if len(names) > 1 && b.kind != "table_row" && !mentions(s, "续签模式") {
		var clauses []policy.Scope
		for _, clause := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("，、", r) }) {
			if p := programNames(clause); len(p) == 1 {
				clauses = append(clauses, visaIntents(p[0], clause)...)
			}
		}
		if len(clauses) > 0 {
			for _, scope := range clauses {
				add(scope)
			}
			return options
		}
	}
	var alternatives []policy.Scope
	for _, p := range inherited {
		alternatives = append(alternatives, visaIntents(p, s)...)
	}
	if len(alternatives) == 0 {
		return options
	}
	if b.kind == "table_row" || mentions(s, "续签模式") {
		options = append(options, factIntent{scope: policy.Scope{Jurisdiction: "香港"}, missing: "program topic"})
	} else if len(options) == 0 && mentions(s, "申请条件", "审批", "必须", "须", "获批", "需要", "可以", "无须", "不得", "只需", "期限", "不超过", "免除", "受限", "雇佣", "聘用", "续签") {
		options = append(options, factIntent{scope: policy.Scope{Jurisdiction: "香港"}, missing: "program", alternatives: alternatives})
	}
	return options
}
