package seo

import (
	"regexp"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

const maxGuidedFindings = 48

const guidedReviewInstructions = `
本批按位置审校。context_kind 仅供判断，不能豁免核查。以下例子只示意判法，不能拿来证明政策。
1. 读者已具备的背景（如已有雇主但不符合另一计划）、孩子当前年龄和拟就读年数不等于法定门槛。没有断言的假设、开放提问、中性催办或核对清单用 context。同一问句涉及多个事项时分别回答，后面的答案独立核查。
2. “一定能随行吗”“及时递件就一定锁龄”隐含政策断言，不得用 context。引述后明确反驳才可判为 context。作者认可的旧理解、引号不完整、多重转折时要核实作者的主张。
3. table_cell.column 从 1 开始，核对当前行的事项和 header_block_id 对应列，不合并不同计划。不要用保证人的身份代替受养人的权利，也不要把项目编号当作金额或期限。
4. assessments 对每个位置只给一项。verdict 为 context 或 unverified 时省略 evidence_id。findings 只报未在 assessments 中说明的实质风险，同一句合并成一条，只用本批 ref、kind="conflict" 和 reason，不要附其他字段。若只剩背景或证据已支持所有事项，status 用 keep。`

func (in BodyInput) guided() bool {
	return in.Review != nil && policy.IsGuided(in.Review.ReviewMode)
}

func (in BodyInput) clauseMode() bool {
	return in.Review != nil && in.Review.ReviewMode == policy.Clause
}

// The match service has verified the layout and the digest. Require the cell
// to point to the original quoted value too, never just a matching row.
func validCellAnchor(f policy.Fact, blocks map[string]BodyBlock) bool {
	row, header := blocks[f.BlockID], blocks[f.TableCell.HeaderBlockID]
	col := f.TableCell.Column
	if row.Kind != "table_row" || header.Kind != "table_row" || row.ID == header.ID || col < 2 || col > 12 {
		return false
	}
	cells := strings.Split(row.Text, " / ")
	return col <= len(cells) && len(cells) == len(strings.Split(header.Text, " / ")) && f.Quote != "" && strings.TrimSpace(cells[col-1]) == f.Quote
}

func addOnce(list []string, s string) []string {
	if !slices.Contains(list, s) {
		list = append(list, s)
	}
	return list
}

func (r *BodyResult) startGuidedReview(in BodyInput, vs map[string]verdict) {
	n := len(vs)
	c := &policy.Coverage{BlockCount: len(in.Blocks), FactCount: len(in.Review.Facts), AssessedCount: &n, Reasons: []string{}, OmittedBlockIDs: []string{}}
	if preview := in.Review.Coverage; preview != nil {
		c.Reasons = append(c.Reasons, preview.Reasons...)
		c.OmittedBlockIDs = append(c.OmittedBlockIDs, preview.OmittedBlockIDs...)
	}
	for _, f := range in.Review.Facts {
		if _, ok := vs[f.FactRef]; !ok {
			c.Reasons = addOnce(c.Reasons, "missing_assessment")
			c.OmittedBlockIDs = addOnce(c.OmittedBlockIDs, f.BlockID)
		}
	}
	r.ReviewMode, r.Coverage = in.Review.ReviewMode, c
	r.Complete = r.Complete && len(c.Reasons) == 0 && len(c.OmittedBlockIDs) == 0
}

var (
	negativePosition  = regexp.MustCompile(`禁止|不(?:能|可|允许|符合|具备|得|予|享有|接受|承认)|无法|一律不|无权|无需|无须|不必`)
	exceptionTerm     = regexp.MustCompile(`除非|例外|除.{1,15}之外|但若|特殊情况|另有规定|获特批`)
	guaranteedOutcome = regexp.MustCompile(`(?:一定|必然|肯定|必定|自动|无条件)(?:就|能|会|可|可以|取得|符合|获得|能取得|能获得){0,3}(?:随行|锁龄|资格|入学|续签|获批|通过|居留|永居)`)
)

// A common rule alone does not establish that two authors' statements make
// the same claim. Keep opposite directions, special cases and columns apart.
func conflictQualifier(f policy.Fact) string {
	if f.TableCell != nil || exceptionTerm.MatchString(f.Quote) || FactContextKind(f.Quote, f.Role) != "claim" {
		return f.FactRef
	}
	if negativePosition.MatchString(f.Quote) {
		return "negative"
	}
	return "affirmative"
}

// A fixed rule may duplicate an independently verified policy conflict. Only
// merge a unique occurrence and the specific topic the check dealt with.
func sameGuidedRisk(in BodyInput, found []Finding, block BodyBlock, issue Issue) bool {
	if strings.Count(block.Text, issue.Quote) != 1 {
		return false
	}
	for _, f := range found {
		if f.BlockID != block.ID {
			continue
		}
		if !strings.Contains(f.Before, issue.Quote) && !(in.clauseMode() && sameEmploymentRisk(f, issue, block)) {
			continue
		}
		if f.IssueCode == issue.Code && f.Before == issue.Quote {
			return true
		}
		if len(f.EvidenceIDs) != 1 || (f.IssueCode != "policy_conflict" && f.IssueCode != "missing_condition") {
			continue
		}
		for _, p := range in.Review.Facts {
			if p.FactRef != f.FactRef {
				continue
			}
			switch issue.Code {
			case "study_employment":
				return p.Scope.Topic == "就业"
			case "parent_scope":
				return p.Scope.Topic == "父母"
			case "job_change":
				return policy.ChangeJob(p.Scope.Topic)
			case "tuition":
				return p.Scope.Topic == "学费"
			}
		}
	}
	return false
}

// A short phrase can occur in multiple subjects or in two columns of a
// table. A generic extra warning cannot be used to select just the first one.
func (r *BodyResult) linkGuidedRisk(f *Finding, facts []policy.Fact) {
	match := -1
	for i, p := range facts {
		if f.BlockID != p.BlockID || !strings.Contains(p.Quote, f.Before) {
			continue
		}
		if match != -1 {
			return
		}
		match = i
	}
	if match < 0 {
		return
	}
	row := &r.FactResults[match]
	f.FactRef = row.FactRef
	if row.Severity != "blocking" {
		row.Severity, row.IssueCode, row.Reason = "blocking", f.IssueCode, f.Reason
	}
}

func guidedRisks(scope string, b BodyBlock) []Issue {
	issues := append(auditText(scope, "block", b.ID, b.Text), additionalRisks(b.Text)...)
	for _, pos := range guaranteedOutcome.FindAllStringIndex(b.Text, -1) {
		m := b.Text[pos[0]:pos[1]]
		if strings.HasSuffix(b.Text[:pos[0]], "不") || promise.MatchString(m) {
			continue
		}
		issues = append(issues, Issue{Code: "unsupported_claim", Quote: m, Reason: "请核查原句预设的资格或确定性结果。", Blocking: true})
	}
	return issues
}

// A denial of a reported view can be advisory, but only for the unique
// phrase the model also identified as context. A new assertion elsewhere
// inside the same paragraph still has to be checked independently.
func (r *BodyResult) deniedClaim(b BodyBlock, issue Issue) bool {
	if issue.Code != "unsupported_claim" || strings.Count(b.Text, issue.Quote) != 1 {
		return false
	}
	for _, row := range r.FactResults {
		if row.BlockID == b.ID && row.ContextKind == "refutation" && row.IssueCode == "context_only" && strings.Contains(row.Quote, issue.Quote) {
			return true
		}
	}
	return false
}

// Arithmetic edits replace only the result, so the result's own text cannot
// tell us whether it is inside a quotation. Check the enclosing sentence.
func editableArithmetic(b BodyBlock, before string, sentences []string) bool {
	if !b.editable(before) {
		return false
	}
	for _, sentence := range sentences {
		if prefix, _, ok := strings.Cut(sentence, before); ok {
			return closedReviewText(compact(prefix)) && FactContextKind(sentence, "calculation") == "claim"
		}
	}
	return false
}

// A complete policy sentence must not overwrite a separate unresolved
// assertion in the same span, even when that other position is read-only.
func (r *BodyResult) protectGuidedEdits() {
	for i := range r.Findings {
		f := &r.Findings[i]
		if f.Kind != "policy" || !f.Replaceable {
			continue
		}
		for j, other := range r.Findings {
			if i == j || f.BlockID != other.BlockID || other.Severity != "blocking" {
				continue
			}
			if strings.Contains(f.Before, other.Before) || strings.Contains(other.Before, f.Before) {
				f.Replaceable, f.After = false, ""
				f.Reason = "原句还有其他待核实的问题，请分别核对后手动修改。"
				break
			}
		}
	}
}

func (r *BodyResult) finishGuidedReview(in BodyInput, blocks map[string]BodyBlock, generated []Finding) {
	scope := in.MatchText()
	sentences := FactSentences(in)
	for i, b := range in.Blocks {
		for _, c := range arithmetic(b.Text) {
			f := Finding{BlockID: b.ID, Kind: "arithmetic", IssueCode: "arithmetic_error", Severity: "blocking", Before: c.before, Reason: c.reason, Basis: []BodyBasis{{b.ID, shortQuote(c.quote)}}}
			if editableArithmetic(b, f.Before, sentences[i]) {
				f.Replaceable, f.After = true, c.after
			}
			r.Findings = append(r.Findings, f)
		}
		for _, issue := range guidedRisks(scope, b) {
			if issue.Code == "arithmetic" || sameGuidedRisk(in, generated, b, issue) || r.deniedClaim(b, issue) {
				continue
			}
			f := Finding{BlockID: b.ID, Kind: "policy", IssueCode: issue.Code, Severity: "blocking", Before: issue.Quote, Reason: issue.Reason, Basis: []BodyBasis{{b.ID, shortQuote(issue.Quote)}}}
			r.linkGuidedRisk(&f, in.Review.Facts)
			r.Findings = append(r.Findings, f)
		}
	}
	for _, issue := range guidedRisks(scope, BodyBlock{Text: in.Subject}) {
		r.Warnings = append(r.Warnings, "页面标题需手动核对："+issue.Reason)
		if len(r.Warnings) > 3 {
			r.Warnings = r.Warnings[len(r.Warnings)-3:]
		}
		r.Status, r.Reason = "needs_review", "请先手动核对页面标题，避免与正文冲突。"
	}
	for _, f := range generated {
		if f.FactRef == "" {
			r.linkGuidedRisk(&f, in.Review.Facts)
		}
		r.Findings = append(r.Findings, f)
	}

	// Every location goes through safety checks, even when the output limit
	// will hide a later location. Partial always refers to the input selection.
	if in.clauseMode() {
		r.orderClauseFindings(in, blocks)
	} else {
		r.protectGuidedEdits()
		r.finalize(blocks)
	}
	count := len(r.Findings)
	if count > maxGuidedFindings {
		r.Complete = false
		r.Coverage.Reasons = addOnce(r.Coverage.Reasons, "finding_limit")
		for _, f := range r.Findings[maxGuidedFindings:] {
			r.Coverage.OmittedBlockIDs = addOnce(r.Coverage.OmittedBlockIDs, f.BlockID)
		}
		r.Findings = r.Findings[:maxGuidedFindings]
	}
	if !r.Complete {
		for i := range r.Findings {
			r.Findings[i].Replaceable = false
			r.Findings[i].After = ""
		}
	}
	returned := len(r.Findings)
	r.Coverage.FindingCount, r.Coverage.ReturnedCount = &count, &returned
	r.group(in)
	if in.clauseMode() {
		r.planClauseEdits(in, blocks)
		r.finalize(blocks)
	}
}
