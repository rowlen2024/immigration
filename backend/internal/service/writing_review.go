package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	answerTime        = regexp.MustCompile(`多久|多长时间|几(?:个?月|年|天|个?工作日)|何时|什么时候|起算|截止|期限|有效期|生效日|等待时间|办理时间|审批时间|处理时间`)
	answerAmount      = regexp.MustCompile(`多少钱|费用|收费|金额|投资额|薪资|年薪|最低收入|资产要求|资金要求|资产门槛`)
	answerOrder       = regexp.MustCompile(`哪个先|何者先|先看哪|先审哪|先后顺序|先后关系|先做哪`)
	knownPremise      = regexp.MustCompile(`已(?:经)?(?:有|取得|具备|满足|符合)[^，。！？,!?]{0,16}(?:资格|条件)[，,]`)
	answerEligibility = regexp.MustCompile(`资格|门槛|条件|能否|是否可以|可否|只要|只凭|仅凭|足够|符合|满足`)
)

// 答案类型只用来发现遗漏，无法替代原句、来源、范围及时点校验。
type writingNeed struct {
	question, answer *regexp.Regexp
	instruction      string
}

var writingNeeds = []writingNeed{
	{answerOrder, regexp.MustCompile(`须先|应先|先行|首先|之后|后方|同时|并行|无先后|先.{1,20}再`), "请说明条件的先后顺序、是否同时满足及适用例外。"},
	{answerTime, regexp.MustCompile(`起算|截止|当日|即日|即时|不设时限|无固定(?:期限|时限|时间)|[0-9零〇一二三四五六七八九十两半]+个?(?:工作日|小时|分钟|星期|周|天|月|日)|(?:^|[^0-9])[0-9零〇一二三四五六七八九十两半]{1,3}年`),
		"请说明时长或日期、从何时起算，以及会改变结果的条件。"},
	{answerAmount, regexp.MustCompile(`[¥￥$€£%]|不(?:另行|另)?收费|免收|全免|免费|无固定(?:金额|数额|费用)|据实|[0-9零〇一二三四五六七八九十百千万亿两]+(?:[港美欧加澳新日]?元|英镑|人民币|港币|万|亿)`),
		"请核对有无统一数额标准，说明适用范围、计算口径和例外。"},
	{answerEligibility, regexp.MustCompile(`资格|条件|符合|有权|能够|可以|方可|可申|不可|不能|不予|不接受|仅限|不适用|无权|不受理|允许|禁止|申请人(?:应|必)?须(?:为|年满|持有|具备|满足)`),
		"请直接回答是否符合，区分单项条件与整体资格，并核对适用对象和例外。"},
}

// 必答维度只取自原始选题。回答由服务确认过的证据结论提供，不能用
// 另一事项的已核句或未验证正文抵消，也不把模型自行扩展的提纲设为必答。
func writingAnswerRequirements(subject string, answers ...string) []string {
	text := coverageText(subject)
	var needs []string
	if !writingPolicyQuestion.MatchString(text) && !answerPolicy.MatchString(text) {
		return needs
	}
	// 已知前提和提问目标分开。例如“已取得资格，还能住几年”问的是期限。
	text = knownPremise.ReplaceAllString(text, ",")
	order := answerOrder.MatchString(text)
	specific := false
	for _, need := range writingNeeds {
		if order && (need.question == answerAmount || need.question == answerEligibility) && !strings.Contains(text, "多少") && !strings.Contains(text, "能否") && !strings.Contains(text, "是否") {
			continue
		}
		if need.question.MatchString(text) {
			specific = true
			if !slices.ContainsFunc(answers, need.answer.MatchString) {
				needs = append(needs, need.instruction)
			}
		}
	}
	if !specific && len(answers) == 0 && writingPolicyQuestion.MatchString(text) {
		needs = append(needs, "请对照原始问题补充适用规定、对象和例外。")
	}
	return needs
}

func (w *writingWork) verifiedAnswers() []string {
	var answers []string
	for _, p := range w.proofs {
		for _, c := range w.checks {
			if c.Status == "supported" && slices.Contains(c.EvidenceIDs, p.check.ID) {
				answers = append(answers, coverageText(p.check.Conclusion))
				break
			}
		}
	}
	return answers
}

// 复审不能靠同一块中另一事项的已核结论掩盖首审缺口。
func (w *writingWork) resolvedClaim(claim string) bool {
	ref, original, _ := strings.Cut(claim, " ")
	block, _, _ := strings.Cut(ref, ".S")
	text := coverageText(original)
	for _, c := range w.checks {
		if c.Status != "supported" || c.Ref != ref && !strings.HasPrefix(c.Ref, block+".S") {
			continue
		}
		for _, p := range w.proofs {
			if !slices.Contains(c.EvidenceIDs, p.check.ID) {
				continue
			}
			answer := coverageText(p.check.Conclusion)
			if answer == text {
				return true
			}
			matched := false
			for _, need := range writingNeeds {
				if need.question.MatchString(text) || need.answer.MatchString(text) {
					if !need.answer.MatchString(answer) {
						matched = false
						break
					}
					matched = true
				}
			}
			if matched && p.check.Topic != "" && strings.Contains(text, coverageText(p.check.Topic)) {
				return true
			}
		}
	}
	return false
}

// issues 是内部模型输出。编辑端始终接收可读字符串，任何未决项均须保留。
// 对象仅作意见，不能提供核验结论、选择证据或授予通过资格。
type writingIssues []string

func (out *writingIssues) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		*out = nil
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(b, &items) != nil || len(items) > 24 {
		return aiBadRequest
	}
	notes := make([]string, 0, len(items))
	for _, item := range items {
		var note string
		if json.Unmarshal(item, &note) != nil {
			var fields map[string]any
			if json.Unmarshal(item, &fields) != nil || len(fields) == 0 || len(fields) > 12 {
				return aiBadRequest
			}
			var details []string
			keys := make([]string, 0, len(fields))
			for k := range fields {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				if !policyText(k, 40) || strings.TrimSpace(k) == "" {
					return aiBadRequest
				}
				var value string
				switch v := fields[k].(type) {
				case string:
					value = strings.TrimSpace(v)
				case bool:
					if v {
						value = "是"
					} else {
						value = "否"
					}
				case []any:
					var refs []string
					for _, ref := range v {
						s, ok := ref.(string)
						if !ok || !policyText(s, 80) {
							return aiBadRequest
						}
						refs = append(refs, s)
					}
					value = strings.Join(refs, "、")
				default:
					return aiBadRequest
				}
				if !policyText(value, 500) {
					return aiBlocked
				}
				if value == "" {
					continue
				}
				if k == "reason" || k == "problem" || k == "issue" {
					if _, ok := fields[k].(string); !ok {
						return aiBadRequest
					}
					if note == "" {
						note = value
						continue
					}
				}
				label := k
				switch k {
				case "ref", "refs", "location":
					label = "位置"
				case "missing", "missing_evidence", "missing_materials", "required_materials":
					label = "需补"
				case "auto_fix", "can_auto_fix", "auto_fixable":
					label = "可自动修正"
				case "fix_scope":
					label = "修订范围"
				case "type":
					label = "类别"
				case "severity":
					label = "程度"
				}
				details = append(details, label+" "+value)
			}
			if note == "" {
				return aiBadRequest
			}
			if len(details) > 0 {
				note += "（" + strings.Join(details, "，") + "）"
			}
		}
		notes = append(notes, note)
	}
	if !safeWritingNotes(notes) {
		return aiBadRequest
	}
	*out = notes
	return nil
}

// Go 解码到结构体时会覆盖同名字段。审核回复不能用第二个空问题列表
// 或第二组判定覆盖第一组，嵌套对象也同样检查。
func uniqueReviewKeys(d *json.Decoder, depth int) bool {
	if depth > 8 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			name, err := d.Token()
			key, ok := name.(string)
			key = strings.ToLower(key)
			if err != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
		}
		if !uniqueReviewKeys(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

type reviewUnit struct {
	N    int    `json:"n"`
	Ref  string `json:"ref"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// 位置号仅在当前版本、阶段与分批内有效。映射从服务端保存的原句重建，
// 模型不回显长段正文，也不能用一个“全通过”标记替代逐位置审核。
func (w *writingWork) reviewUnits(step writingStep) ([]reviewUnit, string) {
	var units []reviewUnit
	for i, u := range coverageUnits(w.body(step.part)) {
		units = append(units, reviewUnit{i + 1, u.ref, u.kind, u.text})
	}
	sum := factDigest([]any{step.stage, step.part, w.in.Subject, units, w.evidence()})
	return units, fmt.Sprintf("%x", sum[:8])
}

type compactReview struct {
	Batch     string `json:"batch"`
	Context   []int  `json:"context"`
	Supported []struct {
		N           int      `json:"n"`
		EvidenceIDs []string `json:"evidence_ids"`
	} `json:"supported"`
	Unverified []struct {
		N      int    `json:"n"`
		Reason string `json:"reason"`
	} `json:"unverified"`
	Issues writingIssues `json:"issues"`
	Next   string        `json:"next"`
}

func (w *writingWork) decodeReview(step writingStep, raw string) (writingReport, string, error) {
	var report writingReport
	var v compactReview
	if len(raw) > 128<<10 || !uniqueReviewKeys(json.NewDecoder(strings.NewReader(raw)), 0) {
		return report, "", aiBadRequest
	}
	if writingJSON(raw, &v) != nil {
		// 兼容逐句回显的模型输出。旧格式依然逐项校验位置与完整原文。
		if writingJSON(raw, &report) != nil {
			return writingReport{}, "", aiBadRequest
		}
		return report, "", nil
	}
	units, tag := w.reviewUnits(step)
	if v.Batch != tag || v.Issues == nil || !slices.Contains([]string{"complete", "revise", "evidence"}, v.Next) {
		return report, "", aiBadRequest
	}
	report.Issues = v.Issues
	add := func(n int, status, reason string, ids []string) error {
		if n < 1 || n > len(units) {
			return aiBadRequest
		}
		u := units[n-1]
		report.Checks = append(report.Checks, writingAssessment{Ref: u.Ref, Text: u.Text, Verdict: status, Reason: reason, EvidenceIDs: ids})
		return nil
	}
	for _, n := range v.Context {
		if err := add(n, "context", "无需政策依据。", nil); err != nil {
			return report, "", err
		}
	}
	for _, c := range v.Supported {
		if err := add(c.N, "supported", "对照本次适用依据。", c.EvidenceIDs); err != nil {
			return report, "", err
		}
	}
	for _, c := range v.Unverified {
		if strings.TrimSpace(c.Reason) == "" {
			return report, "", aiBadRequest
		}
		if err := add(c.N, "unverified", c.Reason, nil); err != nil {
			return report, "", err
		}
	}
	// 后续 checkWritingCoverage 仍独立检查漏项、重复、伪造证据和风险表达。
	if v.Next != "complete" && len(report.Issues) == 0 && len(v.Unverified) == 0 {
		report.Issues = append(report.Issues, "审核发现未解决的问题，缺少具体说明。")
	}
	return report, v.Next, nil
}
