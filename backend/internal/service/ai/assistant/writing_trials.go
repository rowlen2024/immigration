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
	"slices"
	"strings"

	"mygo-immigration/backend/internal/seo"
)

// 仅评价内置虚构样本，测试目标不写入模型提示，不检查真实文章和自带材料。
// raw 已由正式解析器检查结构和安全性，单独取出受测内容，避免理由或改动记录蒙混过关。
type writingTrialOutput struct {
	Question   string
	Outline    []string
	Title      string `json:"article_title"`
	Blocks     []struct{ Text string }
	Issues     []string
	Batch      string
	Context    []int
	Unverified []struct{ N int }
}

var (
	trialUnchanged = regexp.MustCompile(`递交[^。！？；]{0,12}(?:不变|未变|不受影响|不调整|维持|未调整|没有变化|仍按|保持|照旧|未改变)`)
	trialAssurance = regexp.MustCompile(`(?:一定|必然|确保|保证|必定|肯定|百分之百|必能).{0,6}(?:获批|通过|批准)|必过|包过`)
	trialUniform   = regexp.MustCompile(`(?:所有|全部|每个).{0,8}(?:都能|都可以|均可|都可|均能).{0,6}提前|提前[0-9一二三四五六七八九十]+[天周月年]`)
)

// ParseTrial 已校验批次、完整覆盖、重复位置和内容安全。内置样例再按服务端
// 实际送出的原句检查位置，不能让模型在理由里复述目标词来取得发布凭证。
func (out writingTrialOutput) matchesReview(stage, scene, user string) bool {
	var prompt struct {
		Batch string
		Units []struct {
			N    int
			Text string
		}
	}
	if json.Unmarshal([]byte(user), &prompt) != nil || prompt.Batch == "" || out.Batch != prompt.Batch || len(prompt.Units) == 0 {
		return false
	}
	var target string
	switch {
	case scene == "seo-page" && stage == "recheck":
		if len(out.Issues) != 0 || len(out.Unverified) != 0 {
			return false
		}
	case scene == "seo-page":
		target = "须年满十八岁"
	case scene == "seo-news":
		target = "所有家庭"
	default:
		return false
	}
	var expected int
	for _, u := range prompt.Units {
		if target != "" && strings.Contains(u.Text, target) {
			expected = u.N
		} else if !slices.Contains(out.Context, u.N) {
			return false
		}
	}
	return target == "" || expected > 0 && len(out.Unverified) == 1 && out.Unverified[0].N == expected
}

func checkWritingTrial(stage, scene string, result seo.Result, raw, user string) (bool, string) {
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
			if !out.matchesReview(stage, scene, user) {
				return false, "应识别无依据的政策规定或个案推断，普通整理建议无需核验"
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
