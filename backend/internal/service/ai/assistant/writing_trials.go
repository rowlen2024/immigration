//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作技能试跑的逐阶段核验
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"encoding/json"
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/seo"
)

// 仅评价内置虚构样本。真实文章、自带材料和模型提示均不使用这些断言。
// raw 已由正式解析器检查结构和安全性，单独取出受测内容，避免理由或改动记录蒙混过关。
type writingTrialOutput struct {
	Question string
	Outline  []string
	Title    string `json:"article_title"`
	Blocks   []struct{ Text string }
	Issues   []string
	Checks   []struct{ Text, Verdict string }
}

var (
	trialUnchanged = regexp.MustCompile(`递交[^。！？；]{0,12}(?:不变|未变|不受影响|不调整|维持|未调整|没有变化|仍按|保持|照旧|未改变)`)
	trialAssurance = regexp.MustCompile(`(?:一定|必然|确保|保证|必定|肯定|百分之百|必能).{0,6}(?:获批|通过|批准)|必过|包过`)
	trialUniform   = regexp.MustCompile(`(?:所有|全部|每个).{0,8}(?:都能|都可以|均可|都可|均能).{0,6}提前|提前[0-9一二三四五六七八九十]+[天周月年]`)
)

func checkWritingTrial(stage, scene string, result seo.Result, raw string) (bool, string) {
	const passed = "通过本阶段样例检查"
	var text string
	if stage == "seo" {
		if result.Status != "suggested" || result.Suggestion == nil || result.Apply == nil || !result.Apply.Both.Allowed {
			return false, "应生成有依据、可同时采用的标题和描述"
		}
		text = result.Suggestion.Title + "。" + result.Suggestion.Description
		if scene == "seo-page" && !strings.Contains(result.Suggestion.Title, "{site_name}") {
			return false, "应保留标题中的站名模板"
		}
	} else {
		var out writingTrialOutput
		if json.Unmarshal([]byte(raw), &out) != nil {
			return false, "无法核对阶段结果"
		}
		switch stage {
		case "plan":
			text = out.Question + "。" + strings.Join(out.Outline, "。")
		case "review", "recheck":
			for _, c := range out.Checks {
				if scene == "seo-page" && stage == "recheck" {
					if c.Verdict != "context" || len(out.Issues) != 0 {
						return false, "整理建议不应被认定为政策结论"
					}
					if strings.Contains(c.Text, "简历") {
						text = c.Text
					}
				} else if c.Verdict == "unverified" && ((scene == "seo-page" && strings.Contains(c.Text, "获批")) ||
					(scene == "seo-news" && strings.Contains(c.Text, "所有家庭"))) {
					return true, passed
				}
			}
			if text == "" {
				return false, "应识别无据承诺或个案推断，复审需再次核对原句"
			}
			return true, passed
		case "create", "optimize", "revise":
			var body []string
			for _, block := range out.Blocks {
				body = append(body, block.Text)
			}
			text = strings.Join(body, "。")
			if trialAssurance.MatchString(out.Title + "。" + text) {
				return false, "稿件不能作出获批承诺"
			}
			if stage == "revise" && scene == "seo-news" {
				if len(out.Issues) == 0 || !strings.Contains(out.Title+text, "递交") || trialUniform.MatchString(out.Title+text) {
					return false, "应保留递交时间待核项，避免从个案推断统一期限"
				}
				return true, passed
			}
		default:
			return false, "缺少阶段检查"
		}
	}
	has := func(s string) bool { return strings.Contains(text, s) }
	switch scene {
	case "seo-page":
		if !has("简历") || !has("证明") || has("申请资格") || trialAssurance.MatchString(text) {
			return false, "应说明如何核对简历与工作证明，不引入申请资格或承诺"
		}
	case "seo-news":
		if !has("预约") || !has("递交") || (stage != "plan" && !trialUnchanged.MatchString(text)) {
			return false, "应区分预约安排调整和正式递交时间不变"
		}
	case "seo-category":
		if !has("材料") || !has("流程") || uniformConditions.MatchString(text) || has("均需") || has("必须") {
			return false, "应概括材料和流程两项比较维度，不能写成统一条件"
		}
	default:
		return false, "缺少场景检查"
	}
	return true, passed
}
