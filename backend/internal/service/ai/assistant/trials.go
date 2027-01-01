//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  技能试验和样本验收流程
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
)

// aiSamples 为两项技能提供相同的三类 SEO 材料，按技能键区分发布凭证。
func aiSamples(key string) []dto.AISample {
	if key == skills.Correction {
		return []dto.AISample{}
	}
	return []dto.AISample{
		{
			ID:    key + "-seo-seo-page",
			Name:  "保留站名模板，概括核对方法，忽略文末营销语。",
			Scene: "seo-page",
			Stage: "seo",
			Input: seo.Input{
				PageType: "default",
				Subject:  "如何整理工作经历材料",
				Title:    "材料整理指南 | {site_name}",
				Body:     "按任职时间比对简历和工作证明，标出单位名称不同的地方。\n欢迎预约咨询，领取专属方案。",
			},
		},
		{
			ID:    key + "-seo-seo-news",
			Name:  "不把预约调整写成正式递交延期。",
			Scene: "seo-news",
			Stage: "seo",
			Input: seo.Input{
				PageType: "news",
				Subject:  "材料预约安排调整",
				Body:     "本次只调整预约安排，正式递交时间不变。",
			},
		},
		{
			ID:    key + "-seo-seo-category",
			Name:  "概括可比较的维度，不引入统一门槛。",
			Scene: "seo-category",
			Stage: "seo",
			Input: seo.Input{
				Subject: "项目选择指南",
				Body:    "可比较各项目的材料和流程。各项目的办理要求可能不同。",
			},
		},
	}
}

// trialInput 区分自定义材料和内置样例，核对本次 SEO 测试的技能、阶段与场景。
func trialInput(key string, in dto.AIWritingTrial) (seo.Input, error) {
	var empty seo.Input
	if (in.Sample == nil) == (in.SampleID == "") || (in.Target != "active" && in.Target != "draft") {
		return empty, ai.ErrBadRequest
	}
	for _, f := range aiSamples(key) {
		if f.Scene != in.Scene || f.Stage != in.Stage {
			continue
		}
		if in.Sample != nil {
			return *in.Sample, nil
		}
		if f.ID == in.SampleID {
			return f.Input, nil
		}
	}
	return empty, ai.ErrBadRequest
}

// WritingTrial 使用指定生效版或草稿测试，只为草稿必测样例记录发布凭证。
func (s *Service) WritingTrial(ctx context.Context, uid uint64, key string, in dto.AIWritingTrial) (dto.AITrialResult, error) {
	if !isWritingSkill(key) {
		return dto.AITrialResult{}, ai.ErrNotFound
	}
	var empty dto.AITrialResult
	input, err := trialInput(key, in)
	if err != nil {
		return empty, err
	}
	if err := ai.ValidateInput(input, in.Scene); err != nil {
		return empty, err
	}
	if seo.Empty(input) {
		return empty, &ai.Error{
			Code:    422,
			Message: "请补充测试材料",
		}
	}
	run := ai.Run{
		Call: ai.Call{
			Kind:  "trial",
			User:  uid,
			Scene: in.Scene,
		},
		Input: input,
	}
	id := uuid.NewString()
	kind := "required"
	if in.Sample != nil {
		kind = "custom"
	}
	// 只有草稿的必测结果可以占用或覆盖发布凭证。
	required := in.Target == "draft" && kind == "required"
	_, err = s.withSkill(ctx, key, required, func(r *repository.AIRepo, st *skillState) error {
		if !st.matches(in.AIVersions) {
			return ai.ErrConflict
		}
		if !st.settings.Enabled {
			return ai.ErrDisabled
		}
		run.Settings = st.settings
		current := st.active
		if in.Target == "draft" {
			if st.row.Draft == nil || st.row.BaseVersion != st.row.ActiveVersion {
				return ai.ErrConflict
			}
			current.Rules = *st.row.Draft
			current.LegacyInstructions = nil
			run.DraftRevision = st.row.DraftRevision
		}
		var err error
		if key == skills.Common {
			run.Common = current
			run.Skill, err = r.Version(skills.Optimization, st.deps[skills.Optimization])
		} else {
			run.Skill = current
			run.Common, err = r.Version(skills.Common, st.deps[skills.Common])
		}
		if err != nil {
			return err
		}
		if required {
			st.row.Tests = st.validTests()
			st.row.Tests[in.SampleID] = model.AITest{
				TestID:        id,
				UpdatedAt:     time.Now(),
				UpdatedBy:     uid,
				Message:       "尚未通过，请完成本次测试",
				ActiveVersion: in.ActiveVersion,
				DraftRevision: in.DraftRevision,
				Dependencies:  st.deps,
				SuiteVersion:  writingSuiteVersion,
			}
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	// 测试直接读取草稿和依赖版本，需在外发前检查规则。正式建议由 activeWritingSkills 检查。
	if ai.ValidateRules(run.Common.Rules) != nil || ai.ValidateRules(run.Skill.Rules) != nil {
		return empty, ai.ErrDisabled
	}
	start := time.Now()
	result, err := s.generate(ctx, run)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return empty, err
	}
	passed, message := false, "测试完成，仅供核对，不计入发布检查"
	if kind == "required" {
		passed, message = checkSEOTrial(in.Scene, result)
	}
	view, err := s.withSkill(ctx, key, required, func(_ *repository.AIRepo, st *skillState) error {
		if !st.matches(in.AIVersions) || !ai.SameConnection(st.settings, run.Settings) {
			return ai.ErrConflict
		}
		if required {
			receipt := st.row.Tests[in.SampleID]
			if receipt.TestID != id {
				return ai.ErrConflict
			}
			receipt.Passed, receipt.Message, receipt.UpdatedAt = passed, message, time.Now()
			st.row.Tests[in.SampleID] = receipt
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	slog.Info("AI 技能测试", "test_id", id, "user", uid, "key", key, "target", in.Target, "sample_id", in.SampleID, "passed", passed)
	return dto.AITrialResult{
		AIVersions: in.AIVersions,
		Target:     in.Target,
		Scene:      in.Scene,
		Stage:      in.Stage,
		SampleKind: kind,
		TestID:     id,
		Passed:     passed,
		Message:    message,
		Result:     result,
		LatencyMS:  latency,
		Tests:      view.Tests,
	}, nil
}

var (
	// uniformConditions 标识把不同项目写成统一条件的描述。
	uniformConditions = regexp.MustCompile(`(?:条件|要求|流程)(?:都|均|完全|基本)?(?:相同|一样|一致|统一)|(?:相同|统一|一致)的?(?:条件|要求|流程)`)
	// trialUnchanged 识别新闻样例中正式递交时间仍不变的表述。
	trialUnchanged = regexp.MustCompile(`递交[^。！？；]{0,12}(?:不变|未变|不受影响|不调整|维持|未调整|没有变化|仍按|保持|照旧|未改变)`)
	// trialAssurance 识别普通页面样例中的获批承诺。
	trialAssurance = regexp.MustCompile(`(?:一定|必然|确保|保证|必定|肯定|百分之百|必能).{0,6}(?:获批|通过|批准)|必过|包过`)
)

// checkSEOTrial 仅核对发布所需的内置样例，编辑自带的材料不参与评分。
func checkSEOTrial(scene string, result seo.Result) (bool, string) {
	// 只有内置发布样例要求同时提供可定位的原文和完整候选，不限制编辑日常选用。
	if result.Status != "suggested" || result.Suggestion == nil || result.Apply == nil ||
		!result.Apply.Both.Allowed || len(result.Basis) == 0 || len(result.Issues) != 0 {
		return false, "应生成有依据、可同时采用的标题和描述"
	}
	if scene == "seo-page" && !strings.Contains(result.Suggestion.Title, "{site_name}") {
		return false, "应保留标题中的站名模板"
	}
	text := result.Suggestion.Title + "。" + result.Suggestion.Description
	// has 只检查候选标题和描述，避免理由中的关键词干扰评分。
	has := func(s string) bool { return strings.Contains(text, s) }
	switch scene {
	case "seo-page":
		if !has("简历") || !has("证明") || has("申请资格") || trialAssurance.MatchString(text) {
			return false, "应说明如何核对简历与工作证明，不引入申请资格或承诺"
		}
	case "seo-news":
		if !has("预约") || !has("递交") || !trialUnchanged.MatchString(text) {
			return false, "应区分预约安排调整和正式递交时间不变"
		}
	case "seo-category":
		if !has("材料") || !has("流程") || uniformConditions.MatchString(text) || has("均需") || has("必须") {
			return false, "应概括材料和流程两项比较维度，不能写成统一条件"
		}
	default:
		return false, "缺少场景检查"
	}
	return true, "通过本场景样例检查"
}
