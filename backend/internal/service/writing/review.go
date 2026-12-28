//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作审校
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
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

type reviewUnit struct {
	N    int    `json:"n"`
	Ref  string `json:"ref"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// 位置号仅在当前版本、阶段与分批内有效。映射从服务端保存的原句重建，
// 模型不回显长段正文，也不能用一个“全通过”标记替代逐位置审核。
func (w *writingWork) reviewUnits(step Step) ([]reviewUnit, string) {
	var units []reviewUnit
	for i, u := range coverageUnits(w.body(step.Part)) {
		units = append(units, reviewUnit{i + 1, u.ref, u.kind, u.text})
	}
	sum := snapshot.Digest([]any{step.Stage, step.Part, w.in.Subject, units, w.evidence()})
	return units, fmt.Sprintf("%x", sum[:8])
}

type compactReview struct {
	Batch     string `json:"batch"`
	Context   []int  `json:"context"`
	Supported []struct {
		Claims      []claimLink `json:"claims"`
		N           int         `json:"n"`
		EvidenceIDs []string    `json:"evidence_ids"`
	} `json:"supported"`
	Unverified []struct {
		Kind   string `json:"kind"`
		N      int    `json:"n"`
		Reason string `json:"reason"`
	} `json:"unverified"`
	Issues      json.RawMessage `json:"issues"`
	Suggestions []string        `json:"suggestions,omitempty"`
	Next        string          `json:"next"`
}

// decodeReview 解码独立审核或复审结果，核对覆盖范围与未决意见。
func (w *writingWork) decodeReview(step Step, raw string) (writingReport, string, error) {
	var report writingReport
	var v compactReview
	if len(raw) > 128<<10 {
		return report, "", ai.ReviewSize
	}
	if !json.Valid([]byte(raw)) {
		return report, "", ai.ReviewJSON
	}
	if !ai.UniqueReviewKeys(raw) {
		return report, "", ai.ReviewKeys
	}
	if writingJSON(raw, &v) != nil {
		return writingReport{}, "", ai.ReviewSchema
	}
	units, tag := w.reviewUnits(step)
	if v.Batch != tag {
		return report, "", ai.ReviewBatch
	}
	if !slices.Contains([]string{"complete", "revise", "evidence"}, v.Next) {
		return report, "", ai.ReviewNext
	}
	source := w.title + "\n" + writingText(w.candidate[step.Part-1:step.Part])
	report.Suggestions = v.Suggestions
	if err := json.Unmarshal(v.Issues, &report.Issues); err != nil || report.Issues == nil {
		var notes []string
		if err == ai.ErrBlocked {
			return report, "", ai.ReviewIssueRisk
		}
		if json.Unmarshal(v.Issues, &notes) != nil || len(notes) > 24 || slices.ContainsFunc(notes, func(note string) bool {
			return strings.TrimSpace(note) == "" || utf8.RuneCountInString(note) > 500
		}) || !slices.ContainsFunc(notes, seo.Sensitive) {
			return report, "", ai.ReviewIssues
		}
		// 只在字符串意见未通过安全检查时尝试替换。仍通过原有解码器校验整组，
		// 不从非法对象、空值或不完整的数组中抢救部分结果。
		if !redactReviewNotes(notes, source) {
			return report, "", ai.ReviewIssueRisk
		}
		safe, _ := json.Marshal(notes)
		if json.Unmarshal(safe, &report.Issues) != nil {
			return report, "", ai.ReviewIssues
		}
		slog.Info("审核说明已隐去原文公文号", "stage", step.Stage, "part", step.Part, "field", "issues", "cause", "review_issue_risk")
	}
	add := func(n int, status, reason string, ids []string) error {
		if n < 1 || n > len(units) {
			return ai.ReviewPosition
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
		if len(c.Claims) > 12 || (len(c.Claims) > 0 && len(c.EvidenceIDs) > 0) {
			return report, "", ai.ReviewEvidence
		}
		ids := c.EvidenceIDs
		for _, link := range c.Claims {
			if link.ID == "" || link.Text == "" || link.Anchor == "" {
				return report, "", ai.ReviewEvidence
			}
			ids = appendDistinct(ids, link.ID)
		}
		if err := add(c.N, "supported", "对照本次适用依据。", ids); err != nil {
			return report, "", err
		}
		report.Checks[len(report.Checks)-1].Claims = c.Claims
	}
	replaced := false
	for _, c := range v.Unverified {
		if strings.TrimSpace(c.Reason) == "" {
			return report, "", ai.ReviewReason
		}
		reason := seo.RedactDocumentNote(c.Reason, source)
		replaced = replaced || reason != c.Reason
		switch c.Kind {
		case "conflict":
			reason = "依据冲突 · " + reason
		case "missing_condition":
			reason = "缺少条件 · " + reason
		case "", "missing":
		default:
			return report, "", ai.ReviewSchema
		}
		if err := add(c.N, "unverified", reason, nil); err != nil {
			return report, "", err
		}
	}
	if replaced {
		slog.Info("审核说明已隐去原文公文号", "stage", step.Stage, "part", step.Part, "field", "unverified.reason", "cause", "review_reason_risk")
	}
	// 后续 checkWritingCoverage 仍独立检查漏项、重复、伪造证据和风险表达。
	if v.Next != "complete" && len(report.Issues) == 0 && len(v.Unverified) == 0 {
		report.Issues = append(report.Issues, "审核发现未解决的问题，缺少具体说明。")
	}
	return report, v.Next, nil
}
