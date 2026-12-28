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
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/writing"
)

func aiSamples(key string) []dto.AISample {
	var out []dto.AISample
	for _, f := range writingSkillChecks(key) {
		out = append(out, dto.AISample{
			ID:    f.id,
			Name:  f.goal,
			Scene: f.scene,
			Stage: f.stage,
			Input: f.input,
		})
	}
	return out
}

var uniformConditions = regexp.MustCompile(`(?:条件|要求|流程)(?:都|均|完全|基本)?(?:相同|一样|一致|统一)|(?:相同|统一|一致)的?(?:条件|要求|流程)`)

func stagedTrialInput(key string, in dto.AIWritingTrial) (seo.Input, error) {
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

func (s *Service) WritingTrial(ctx context.Context, uid uint64, key string, in dto.AIWritingTrial) (dto.AITrialResult, error) {
	if !isWritingSkill(key) {
		return dto.AITrialResult{}, ai.ErrNotFound
	}
	stage := in.Stage
	var empty dto.AITrialResult
	input, err := stagedTrialInput(key, in)
	if err != nil {
		return empty, err
	}
	if err := ai.ValidateInput(input, in.Scene); err != nil {
		return empty, err
	}
	if seo.Empty(input) {
		return empty, &ai.Error{
			Code:    422,
			Message: "请补充试跑材料",
		}
	}
	run := ai.Run{
		Kind:  "trial",
		User:  uid,
		Scene: in.Scene,
		Input: input,
	}
	id := uuid.NewString()
	kind := "required"
	if in.Sample != nil {
		kind = "custom"
	}
	// 只有草稿的必测结果可以占用或覆盖发布凭证。
	required := in.Target == "draft" && kind == "required"
	view, err := s.withSkill(ctx, key, required, func(r *repository.AIRepo, st *skillState) error {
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
			run.DraftRevision = st.row.DraftRevision
		}
		var err error
		common, specific := writingCommonSkill, "writing-"+stage
		if key == common {
			run.Common = current
			run.Skill, err = r.Version(specific, st.deps[specific])
		} else {
			run.Skill = current
			run.Common, err = r.Version(common, st.deps[common])
		}
		if err != nil {
			return err
		}
		if required {
			st.row.Tests = st.validTests()
			st.row.Tests[in.SampleID] = model.AITest{
				TestID:               id,
				UpdatedAt:            time.Now(),
				UpdatedBy:            uid,
				Message:              "尚未通过，请完成本次试跑",
				ActiveVersion:        in.ActiveVersion,
				DraftRevision:        in.DraftRevision,
				Dependencies:         st.deps,
				ModelSettingsVersion: in.ModelSettingsVersion,
				SuiteVersion:         writingSuiteVersion,
			}
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	start := time.Now()
	var result seo.Result
	var preview, raw, user string
	if stage != "seo" {
		run.Kind = "body"
		var system string
		system, user = writing.TrialPrompt(run.Skill.SkillKey, stage, in.Scene, input, run.Common.Rules, run.Skill.Rules)
		if !ai.SafePrompt(user) {
			return empty, ai.ErrBlocked
		}
		result = seo.Result{
			Status:   "suggested",
			Warnings: []string{},
			Basis:    []seo.Basis{},
		}
		result.RequestID, err = s.complete(ctx, run, system, user, func(content string) (string, error) {
			var parseErr error
			raw = content
			preview, parseErr = writing.ParseTrial(stage, in.Scene, input, content)
			return result.Status, parseErr
		})
	} else {
		result, err = s.generate(ctx, run)
	}
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return empty, err
	}
	passed, message := false, "试跑完成，仅供核对，不计入发布检查"
	if kind == "required" {
		passed, message = checkWritingTrial(stage, in.Scene, result, raw, user)
	}
	view, err = s.withSkill(ctx, key, required, func(_ *repository.AIRepo, st *skillState) error {
		if !st.matches(in.AIVersions) {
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
	slog.Info("AI 技能试跑", "test_id", id, "user", uid, "key", key, "target", in.Target, "sample_id", in.SampleID, "passed", passed)
	return dto.AITrialResult{
		AIVersions: in.AIVersions,
		Target:     in.Target,
		Scene:      in.Scene,
		Stage:      stage,
		Preview:    preview,
		SampleKind: kind,
		TestID:     id,
		Passed:     passed,
		Message:    message,
		Result:     result,
		LatencyMS:  latency,
		Tests:      view.Tests,
	}, nil
}
