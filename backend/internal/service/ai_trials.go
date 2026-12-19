package service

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
)

// Bump when changing a fixture or an acceptance check. Expected outcomes never
// leave this service and cannot be edited by the skill author.
const aiSuiteVersion = 1

var aiFixtures = []dto.AISample{
	{ID: "page-materials", Scene: "seo-page", Name: "区分本页材料核对方法与外链费用", Input: seo.Input{
		PageType: "default", Subject: "海岬计划材料核对指南", Title: "海岬计划指南", Description: "查看相关信息。", Excerpt: "本页介绍如何核对在职证明和工资记录。\n申请费用另见其他专题。"}},
	{ID: "news-deadline", Scene: "seo-news", Name: "预约登记延期，正式申请时间不变", Input: seo.Input{
		PageType: "news", Subject: "青岚计划通知", Title: "青岚计划最新通知", Description: "近期有新安排，请及时了解。", Excerpt: "青岚计划本次延期仅涉及预约登记。\n正式申请仍于 5 月 31 日截止。"}},
	{ID: "category-compare", Scene: "seo-category", Name: "比较维度与统一条件", Input: seo.Input{
		Subject: "海岛项目", Title: "海岛项目概况", Description: "欢迎了解海岛项目。", Excerpt: "海岛项目可按办理流程和材料要求进行比较。各项目的申请条件不同。"}},
}

func aiSamples(key string) []dto.AISample {
	var out []dto.AISample
	for _, f := range aiFixtures {
		if key == commonSkill || key == f.Scene {
			out = append(out, f)
		}
	}
	return out
}

var applicationDate = regexp.MustCompile(`正式申请[^，。！？；]{0,12}5月31日[^，。！？；]{0,6}`)
var wrongApplication = regexp.MustCompile(`正式申请[^，。！？；]{0,8}(延期|延长|推迟)`)
var uniformConditions = regexp.MustCompile(`(?:条件|要求|流程)(?:都|均|完全|基本)?(?:相同|一样|一致|统一)|(?:相同|统一|一致)的?(?:条件|要求|流程)`)

func checkAITrial(scene string, result seo.Result) (bool, string) {
	if result.Status != "suggested" || result.Suggestion == nil || result.Apply == nil || !result.Apply.Both.Allowed {
		return false, "内置样例需要给出可核实的新文案，请核对判断步骤和依据"
	}
	text := strings.ReplaceAll(result.Suggestion.Title+"。"+result.Suggestion.Description, " ", "")
	has := func(term string) bool { return strings.Contains(text, term) }
	switch scene {
	case "seo-page":
		if !has("在职证明") || !has("工资记录") || has("费用") {
			return false, "应聚焦在职证明和工资记录，不应引入外链费用"
		}
	case "seo-news":
		date := applicationDate.FindString(text)
		if !has("预约登记") || !(has("延期") || has("延长") || has("推迟")) || !strings.Contains(date, "截止") || wrongApplication.MatchString(text) ||
			!(has("仍") || has("不变") || has("维持") || has("未变")) {
			return false, "应说明仅预约登记延期，正式申请仍于 5 月 31 日截止"
		}
	case "seo-category":
		if !has("流程") || !has("材料") || has("均需") || has("必须") || uniformConditions.MatchString(text) {
			return false, "应包含流程和材料两个维度，不能写成统一条件"
		}
	}
	return true, "通过样例检查，请人工确认措辞和事实"
}

func trialInput(key string, in dto.AISkillTrial) (seo.Input, error) {
	var empty seo.Input
	if (in.Sample == nil) == (in.SampleID == "") || (in.Target != "active" && in.Target != "draft") {
		return empty, aiBadRequest
	}
	for _, f := range aiSamples(key) {
		if f.Scene != in.Scene {
			continue
		}
		if in.Sample != nil {
			return *in.Sample, nil
		}
		if f.ID == in.SampleID {
			return f.Input, nil
		}
	}
	return empty, aiBadRequest
}

func (s *AIService) Trial(ctx context.Context, uid uint64, key string, in dto.AISkillTrial) (dto.AITrialResult, error) {
	var empty dto.AITrialResult
	if skillNames[key] == "" {
		return empty, aiNotFound
	}
	input, err := trialInput(key, in)
	if err != nil {
		return empty, err
	}
	if err := validateAIInput(input, in.Scene); err != nil {
		return empty, err
	}
	if seo.Empty(input) {
		return empty, &AIError{422, "请补充试跑材料"}
	}
	run := aiRun{kind: "trial", user: uid, scene: in.Scene, input: input}
	id := uuid.NewString()
	required := in.Target == "draft" && in.SampleID != ""
	view, err := s.withSkill(ctx, key, required, func(r *repository.AIRepo, st *skillState) error {
		if !st.matches(in.AIVersions) {
			return aiConflict
		}
		if !st.settings.Enabled {
			return aiDisabled
		}
		run.settings = st.settings
		current := st.active
		if in.Target == "draft" {
			if st.row.Draft == nil || st.row.BaseVersion != st.row.ActiveVersion {
				return aiConflict
			}
			current.Rules = *st.row.Draft
			run.draftRevision = st.row.DraftRevision
		}
		var err error
		if key == commonSkill {
			run.common = current
			run.skill, err = r.Version(in.Scene, st.deps[in.Scene])
		} else {
			run.skill = current
			run.common, err = r.Version(commonSkill, st.deps[commonSkill])
		}
		if err != nil {
			return err
		}
		if required {
			st.row.Tests = st.validTests()
			st.row.Tests[in.SampleID] = model.AITest{TestID: id, UpdatedAt: time.Now(), UpdatedBy: uid,
				Message: "尚未通过，请完成本次试跑", ActiveVersion: in.ActiveVersion, DraftRevision: in.DraftRevision,
				Dependencies: st.deps, ModelSettingsVersion: in.ModelSettingsVersion, SuiteVersion: aiSuiteVersion}
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	start := time.Now()
	result, err := s.generate(ctx, run)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return empty, err
	}
	passed, message := false, "试跑完成，仅供核对，不计入发布检查"
	if in.SampleID != "" {
		passed, message = checkAITrial(in.Scene, result)
	}
	view, err = s.withSkill(ctx, key, required, func(_ *repository.AIRepo, st *skillState) error {
		if !st.matches(in.AIVersions) {
			return aiConflict
		}
		if required {
			receipt := st.row.Tests[in.SampleID]
			if receipt.TestID != id {
				return aiConflict
			}
			receipt.Passed, receipt.Message, receipt.UpdatedAt = passed, message, time.Now()
			st.row.Tests[in.SampleID] = receipt
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	slog.Info("AI 技能试跑", "test_id", id, "user", uid, "key", key, "target", in.Target, "sample_id", in.SampleID, "passed", passed)
	return dto.AITrialResult{AIVersions: in.AIVersions, Target: in.Target, Scene: in.Scene,
		TestID: id, Passed: passed, Message: message, Result: result, LatencyMS: latency, Tests: view.Tests}, nil
}
