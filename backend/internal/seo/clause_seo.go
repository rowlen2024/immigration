package seo

import (
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

// 文案里可能同时出现两个对象。仅在受控的“对象 + 动作”范围核对关系，
// 不用整页同时出现的两个名词证明关系，更不能从上一句补一个人。
var (
	seoActor        = regexp.MustCompile(`保证人|担保人|配偶|子女|孩子|受养人|父母|旧雇主|原雇主|新雇主`)
	seoAction       = regexp.MustCompile(`受雇|就业|工作许可|在港工作|在香港工作|读书|就读|入学|入读|学费|递交材料|提交材料|豁免|获批记录|批准记录|证明文件`)
	seoReassignment = regexp.MustCompile(`(?:辞职|离职)(?:前|之前|时).{0,8}(?:批准|审批|许可)|(?:获批|批准|审批)(?:后|之后).{0,4}(?:辞职|离职)`)
	seoLegalClaim   = regexp.MustCompile(`享有|享受|获享|获准|应提交|应提供|全免|终身|等同于|有资格|自动失效|不受影响|适用豁免|(?:可|能|准许|允许|不得)(?:受雇|就读|读书|入学)`)
	seoActorJoin    = regexp.MustCompile(`^(?:、|和|及|与|以及|或|或者|还有|/)$`)
)

func seoRelation(person, verb string) (string, string) {
	var target string
	switch person {
	case "配偶":
		target = "spouse"
	case "子女", "孩子":
		target = "child"
	case "保证人", "担保人":
		target = "sponsor"
	case "受养人":
		target = "dependant"
	case "父母":
		target = "parent"
	case "旧雇主", "原雇主":
		target = "former_employer"
	case "新雇主":
		target = "new_employer"
	}
	switch verb {
	case "读书", "就读":
		return target, "study"
	case "入学", "入读":
		return target, "admission"
	case "学费":
		return target, "tuition"
	case "受雇", "就业", "工作许可", "在港工作", "在香港工作":
		return target, "employment"
	default:
		if target == "former_employer" || target == "new_employer" {
			return target, "document"
		}
		return "", ""
	}
}

// 未知对象和背景提示不能作为政策结论的依据。
func clauseSource(f policy.Fact) bool {
	return f.Actor != nil && f.Span != nil && f.Actor.Basis != "ambiguous" && f.Actor.Target != "unknown" &&
		f.Actor.Action != "unknown" && f.Role == "assertion" && f.ContextKind == "claim" && f.TableCell == nil && f.Status == "matched" &&
		!clauseReminder.MatchString(compact(f.Quote))
}

func validFieldActors(in Input, field string, basis []Basis) bool {
	if in.Extra == nil || in.Extra.ReviewMode != policy.Clause {
		return true
	}
	supports := func(target, action string) bool {
		for _, f := range in.Extra.Facts {
			if !clauseSource(f) || f.Actor.Target != target || f.Actor.Action != action {
				continue
			}
			if basis == nil || locatedFact(in.Excerpt, basis, f.Quote) {
				return true
			}
		}
		return false
	}
	value := compact(field)
	if seoReassignment.MatchString(value) && !supports("applicant", "resignation") {
		return false
	}
	for _, part := range strings.FieldsFunc(value, func(c rune) bool { return strings.ContainsRune("。!?;,:", c) }) {
		people := seoActor.FindAllStringIndex(part, -1)
		first := 0
		for i, who := range people {
			// “子女及配偶受雇”共用谓语。“配偶就业、子女入学”分开核对。
			if i > 0 && !seoActorJoin.MatchString(part[people[i-1][1]:who[0]]) {
				first = i
			}
			end := len(part)
			if i+1 < len(people) {
				end = people[i+1][0]
			}
			for _, verb := range seoAction.FindAllString(part[who[1]:end], -1) {
				for _, person := range people[first : i+1] {
					target, action := seoRelation(part[person[0]:person[1]], verb)
					if target != "" && !supports(target, action) {
						return false
					}
				}
			}
		}
	}
	return true
}
