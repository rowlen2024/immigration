//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  技能草稿、版本与试验记录管理
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
)

func skillInfo(row model.AISkill, hasDraft bool) dto.AISkillInfo {
	seed := writingTemplates[row.SkillKey]
	if row.SkillKey == skills.Correction {
		seed.name = "政策纠错"
		seed.scope = "已保存普通页面和新闻的政策事实核查"
	}
	return dto.AISkillInfo{
		Key:           row.SkillKey,
		Name:          seed.name,
		Scope:         seed.scope,
		ActiveVersion: row.ActiveVersion,
		DraftRevision: row.DraftRevision,
		HasDraft:      hasDraft,
		UpdatedAt:     row.UpdatedAt,
		UpdatedBy:     row.UpdatedBy,
	}
}

func (s *Service) ListWritingSkills(ctx context.Context) ([]dto.AISkillInfo, error) {
	order := managedSkills
	rows, err := s.repo.ForRequest(ctx).SkillSummaries(order)
	if err != nil {
		return nil, err
	}
	var result []dto.AISkillInfo
	for _, key := range order {
		for _, row := range rows {
			if key == row.SkillKey {
				result = append(result, skillInfo(row.AISkill, row.HasDraft))
			}
		}
	}
	if len(result) != len(order) {
		return nil, ai.ErrDisabled
	}
	return result, nil
}

type skillState struct {
	// initial 是该技能安装时的基准版本，仅用于载入初始规则。
	initial  seo.Rules
	row      model.AISkill
	active   model.AISkillVersion
	settings model.AISettings
	deps     map[string]uint64
}

// suite 返回当前技能采用的发布套件，零表示人工确认。
func (st *skillState) suite() int {
	if st.row.SkillKey == skills.Correction {
		return 0
	}
	return writingSuiteVersion
}

func (st *skillState) matches(v dto.AIVersions) bool {
	return st.row.ActiveVersion == v.ActiveVersion && st.row.DraftRevision == v.DraftRevision &&
		v.SuiteVersion == st.suite() && maps.Equal(st.deps, v.Dependencies)
}

func (st *skillState) validTests() map[string]model.AITest {
	out := map[string]model.AITest{}
	// 只接受本技能的发布必测白名单，额外样本即使有同版本摘要也不得随发布入库。
	for _, sample := range aiSamples(st.row.SkillKey) {
		t, ok := st.row.Tests[sample.ID]
		if !ok || t.TestID == "" {
			continue
		}
		if st.matches(dto.AIVersions{
			ActiveVersion: t.ActiveVersion,
			DraftRevision: t.DraftRevision,
			SuiteVersion:  t.SuiteVersion,
			Dependencies:  t.Dependencies,
		}) {
			out[sample.ID] = t
		}
	}
	return out
}

func testSummaries(tests map[string]model.AITest) map[string]dto.AITestSummary {
	out := make(map[string]dto.AITestSummary, len(tests))
	for id, t := range tests {
		out[id] = dto.AITestSummary{
			TestID:    t.TestID,
			Passed:    t.Passed,
			Message:   t.Message,
			UpdatedBy: t.UpdatedBy,
			UpdatedAt: t.UpdatedAt,
		}
	}
	return out
}

func (st *skillState) detail() dto.AISkillDetail {
	var draft *seo.Rules
	if st.row.Draft != nil {
		doc := st.row.Draft.Document()
		draft = &doc
	}
	return dto.AISkillDetail{
		Initial:      st.initial.Document(),
		AISkillInfo:  skillInfo(st.row, st.row.Draft != nil),
		BaseVersion:  st.row.BaseVersion,
		Dependencies: st.deps,
		SuiteVersion: st.suite(),
		CanTest:      st.settings.Enabled && len(st.settings.TokenCipher) > 0,
		Active:       ai.ExecutionRules(st.active).Document(),
		Draft:        draft,
		Samples:      aiSamples(st.row.SkillKey),
		Tests:        testSummaries(st.validTests()),
	}
}

// 技能写入先锁定模型配置，再按键顺序锁定本次业务依赖的技能，网络请求在事务外执行。
// 记录测试结果时再次核对同一快照。
func (s *Service) withSkill(ctx context.Context, key string, write bool, fn func(*repository.AIRepo, *skillState) error) (dto.AISkillDetail, error) {
	var view dto.AISkillDetail
	order := writingSkillOrder
	if key == skills.Correction {
		order = []string{key}
	} else if !isWritingSkill(key) {
		return view, ai.ErrNotFound
	}
	err := s.repo.ForRequest(ctx).Tx(func(r *repository.AIRepo) error {
		settings, err := r.Settings(write)
		if err != nil {
			return err
		}
		rows, err := r.Skills(write, order)
		if err != nil {
			return err
		}
		st := skillState{
			settings: settings,
			deps:     map[string]uint64{},
		}
		for _, row := range rows {
			if row.SkillKey == key {
				st.row = row
			} else {
				st.deps[row.SkillKey] = row.ActiveVersion
			}
		}
		if st.row.ActiveVersion == 0 || len(st.deps) != len(order)-1 {
			return ai.ErrDisabled
		}
		st.active, err = r.Version(key, st.row.ActiveVersion)
		if err != nil {
			return err
		}
		initialVersion := uint64(1)
		if key != skills.Correction {
			initialVersion = writingTemplates[key].initialVersion
		}
		initial := st.active
		if st.active.Version != initialVersion {
			initial, err = r.Version(key, initialVersion)
			if err != nil {
				return err
			}
		}
		st.initial = ai.ExecutionRules(initial)
		if fn != nil {
			if err := fn(r, &st); err != nil {
				return err
			}
		}
		if write {
			if err := r.UpdateSkill(&st.row); err != nil {
				return err
			}
		}
		view = st.detail()
		return nil
	})
	return view, err
}

func (s *Service) Skill(ctx context.Context, key string) (dto.AISkillDetail, error) {
	return s.withSkill(ctx, key, false, nil)
}

func (s *Service) ChangeDraft(ctx context.Context, uid uint64, key string, in dto.AIDraftRequest) (dto.AISkillDetail, error) {
	if in.DraftRevision == nil || in.ActiveVersion == 0 {
		return dto.AISkillDetail{}, ai.ErrBadRequest
	}
	view, err := s.withSkill(ctx, key, true, func(_ *repository.AIRepo, st *skillState) error {
		row := &st.row
		if in.ActiveVersion != row.ActiveVersion || *in.DraftRevision != row.DraftRevision {
			return ai.ErrConflict
		}
		switch in.Action {
		case "save":
			if in.Rules == nil {
				return ai.ErrBadRequest
			}
			if in.Rules.Markdown == "" {
				return &ai.Error{
					Code:    400,
					Message: "请刷新后台并填写完整 Markdown 规则，旧表单不能覆盖文档",
				}
			}
			if err := ai.ValidateRules(*in.Rules); err != nil {
				return err
			}
			row.Draft, row.DraftBy = in.Rules, uid
		case "discard":
			if in.Rules != nil || row.Draft == nil {
				return ai.ErrBadRequest
			}
			row.Draft, row.DraftBy = nil, 0
		default:
			return ai.ErrBadRequest
		}
		row.Tests = nil
		row.DraftRevision++
		row.BaseVersion = row.ActiveVersion
		row.UpdatedBy, row.UpdatedAt = uid, time.Now()
		return nil
	})
	if err == nil {
		slog.Info("AI 技能草稿", "user", uid, "key", key, "action", in.Action, "revision", view.DraftRevision)
	}
	return view, err
}

func (st *skillState) releaseTests(ids []string) (map[string]model.AITest, error) {
	if st.row.SkillKey != skills.Correction && !st.settings.Enabled {
		return nil, ai.ErrDisabled
	}
	if st.row.Draft == nil || st.row.Draft.Document() == ai.ExecutionRules(st.active).Document() {
		return nil, &ai.Error{
			Code:    422,
			Message: "请先保存与生效版不同的草稿",
		}
	}
	if st.row.BaseVersion != st.row.ActiveVersion {
		return nil, ai.ErrConflict
	}
	if st.row.SkillKey == skills.Correction {
		if ids != nil {
			return nil, ai.ErrBadRequest
		}
		return nil, nil
	}
	tests := st.validTests()
	required := aiSamples(st.row.SkillKey)
	missing := &ai.Error{
		Code:    422,
		Message: "请先通过所有受影响场景的内置样例",
	}
	if len(ids) != len(required) {
		return nil, missing
	}
	for _, sample := range required {
		t, ok := tests[sample.ID]
		if ok && !slices.Contains(ids, t.TestID) {
			return nil, ai.ErrConflict
		}
		if !ok || !t.Passed {
			return nil, missing
		}
	}
	return tests, nil
}

func (s *Service) Publish(ctx context.Context, uid uint64, key string, in dto.AISkillPublish) (dto.AISkillDetail, error) {
	return s.releaseSkill(ctx, uid, key, in, 0)
}
func (s *Service) Rollback(ctx context.Context, uid uint64, key string, in dto.AISkillRollback) (dto.AISkillDetail, error) {
	if in.TargetVersion == 0 {
		return dto.AISkillDetail{}, ai.ErrBadRequest
	}
	return s.releaseSkill(ctx, uid, key, dto.AISkillPublish{
		AIVersions: in.AIVersions,
		Reviewed:   in.Reviewed,
		Note:       in.Note,
	}, in.TargetVersion)
}

func (s *Service) releaseSkill(ctx context.Context, uid uint64, key string, in dto.AISkillPublish, previous uint64) (dto.AISkillDetail, error) {
	note := strings.TrimSpace(in.Note)
	if !in.Reviewed || note == "" || utf8.RuneCountInString(note) > 200 {
		return dto.AISkillDetail{}, &ai.Error{
			Code:    422,
			Message: "请确认影响范围并填写 1–200 字说明",
		}
	}
	if seo.Sensitive(note) {
		return dto.AISkillDetail{}, ai.ErrBlocked
	}
	view, err := s.withSkill(ctx, key, true, func(r *repository.AIRepo, st *skillState) error {
		if !st.matches(in.AIVersions) {
			return ai.ErrConflict
		}
		row := &st.row
		next := model.AISkillVersion{
			SkillKey:     key,
			Version:      row.ActiveVersion + 1,
			Note:         note,
			PublishedBy:  uid,
			PublishedAt:  time.Now(),
			Dependencies: st.deps,
			SuiteVersion: st.suite(),
			RollbackFrom: previous,
		}
		if previous != 0 {
			if previous >= row.ActiveVersion {
				return ai.ErrBadRequest
			}
			old, err := r.Version(key, previous)
			if err != nil {
				return aiVersionError(err)
			}
			// 回滚不能把不兼容的历史协议伪装为当前协议。
			if key == skills.Correction && old.SuiteVersion != st.suite() {
				return ai.ErrCorrectionSkill
			}
			next.Rules, next.EditedBy = old.Rules, old.EditedBy
			next.LegacyInstructions = old.LegacyInstructions
			// 保留其他编辑的草稿，原基线阻止发布，直至人工核对并基于恢复版本重新保存。
			if row.Draft == nil {
				row.BaseVersion = next.Version
			}
		} else {
			tests, err := st.releaseTests(in.TestIDs)
			if err != nil {
				return err
			}
			next.Rules, next.EditedBy, next.Tests = *row.Draft, row.DraftBy, tests
			row.Draft, row.DraftBy, row.BaseVersion = nil, 0, next.Version
		}
		if key == skills.Correction && next.Rules.Markdown == "" {
			return ai.ErrCorrectionSkill
		}
		if err := ai.ValidateRules(next.Rules); err != nil {
			return err
		}
		if err := r.CreateVersion(&next); err != nil {
			return err
		}
		row.ActiveVersion = next.Version
		row.DraftRevision++
		row.Tests = nil
		row.UpdatedBy, row.UpdatedAt = uid, next.PublishedAt
		st.active = next
		return nil
	})
	if err == nil {
		slog.Info("AI 技能发布", "user", uid, "key", key, "version", view.ActiveVersion, "rollback_from", previous)
	}
	return view, err
}

func aiVersionError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ai.ErrNotFound
	}
	return err
}

func aiHistory(v model.AISkillVersion, detail bool) dto.AIHistory {
	item := dto.AIHistory{
		Key:          v.SkillKey,
		Version:      v.Version,
		Note:         v.Note,
		EditedBy:     v.EditedBy,
		PublishedBy:  v.PublishedBy,
		PublishedAt:  v.PublishedAt,
		RollbackFrom: v.RollbackFrom,
		Dependencies: v.Dependencies,
		SuiteVersion: v.SuiteVersion,
		Tests:        testSummaries(v.Tests),
	}
	if detail {
		doc := ai.ExecutionRules(v).Document()
		item.Rules = &doc
	}
	return item
}

func (s *Service) History(ctx context.Context, key string, page, perPage int) ([]dto.AIHistory, int64, error) {
	if !slices.Contains(managedSkills, key) {
		return nil, 0, ai.ErrNotFound
	}
	rows, count, err := s.repo.ForRequest(ctx).Versions(key, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.AIHistory, len(rows))
	for i, v := range rows {
		items[i] = aiHistory(v, false)
	}
	return items, count, nil
}

func (s *Service) HistoryItem(ctx context.Context, key string, version uint64) (dto.AIHistory, error) {
	if !slices.Contains(managedSkills, key) {
		return dto.AIHistory{}, ai.ErrNotFound
	}
	v, err := s.repo.ForRequest(ctx).Version(key, version)
	if err != nil {
		return dto.AIHistory{}, aiVersionError(err)
	}
	return aiHistory(v, true), nil
}
