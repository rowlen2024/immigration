//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 技能样例、输入和版本规则测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/internal/aitest"
)

// installedSkillVersions 是迁移完成后两项 SEO 技能的预期初始版本，仅供测试对照。
var installedSkillVersions = map[string]uint64{
	skills.Common:       1,
	skills.Optimization: 2,
}

func legacyFixture() seo.Rules {
	return seo.Rules{Steps: "核对材料", Requirements: "紧扣本页", PositiveExample: "示例", NegativeExample: "反例"}
}

// TestWritingSkillSeeds 核对 SEO 技能清单及编辑器可恢复的内置规则。
func TestWritingSkillSeeds(t *testing.T) {
	if len(writingTemplates) != len(installedSkillVersions) {
		t.Fatalf("内置技能数量 %d，期望 %d", len(writingTemplates), len(installedSkillVersions))
	}
	for key := range installedSkillVersions {
		s := writingTemplates[key]
		if s.name == "" || s.scope == "" || !isWritingSkill(key) {
			t.Fatalf("技能 %s 缺少名称或适用范围", key)
		}
		if s.initialVersion != installedSkillVersions[key] {
			t.Fatalf("%s 初始版本不符", key)
		}
		rules := legacyFixture()
		raw, err := json.Marshal(rules)
		var stored seo.Rules
		if err != nil || json.Unmarshal(raw, &stored) != nil || stored != rules {
			t.Fatalf("%s rules failed JSON round trip", key)
		}
		// 修改详情返回的初始规则不能影响下一次查询。
		state := skillState{
			initial: rules,
			row: model.AISkill{
				SkillKey: key,
			},
		}
		detail := state.detail()
		if detail.Initial != rules.Document() {
			t.Fatalf("%s 初始规则与内置模板不符", key)
		}
		detail.Initial.Markdown = "本地编辑"
		if state.detail().Initial != rules.Document() {
			t.Fatalf("%s 初始规则被编辑稿修改", key)
		}
	}
}

func TestWritingSkillChecks(t *testing.T) {
	want := []string{"seo/seo-page", "seo/seo-news", "seo/seo-category"}
	seen := map[string]bool{}
	for _, key := range writingSkillOrder {
		var got []string
		for _, c := range aiSamples(key) {
			if c.ID == "" || seen[c.ID] || c.Name == "" || c.Input.Extra != nil {
				t.Fatalf("invalid or duplicate writing sample %q", c.ID)
			}
			seen[c.ID] = true
			if err := ai.ValidateInput(c.Input, c.Scene); err != nil || seo.Empty(c.Input) {
				t.Fatalf("invalid %s input: %v", c.ID, err)
			}
			got = append(got, c.Stage+"/"+c.Scene)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s required cases: %v", key, got)
		}
	}
}

func TestWritingSkillRuleValidation(t *testing.T) {
	rules := legacyFixture()
	for _, unsafe := range []string{"电话：１３８００１３８０００", "api_key=sample-key", "<img>"} {
		rules.NegativeExample = unsafe
		if ai.ValidateRules(rules) != ai.ErrBlocked {
			t.Fatalf("unsafe example allowed")
		}
	}
	rules.NegativeExample = strings.Repeat("字", 9000)
	if err := ai.ValidateRules(rules); err != nil {
		t.Fatal("历史四字段规则被长度限制拒绝", err)
	}
	rules.Requirements = " "
	if ai.ValidateRules(rules) == nil {
		t.Fatal("旧规则缺少文案要求")
	}
}

func TestWritingSkillTrialInputs(t *testing.T) {
	for _, key := range writingSkillOrder {
		for _, sample := range aiSamples(key) {
			req := dto.AIWritingTrial{
				Stage:    sample.Stage,
				Target:   "draft",
				Scene:    sample.Scene,
				SampleID: sample.ID,
			}
			if got, err := trialInput(key, req); err != nil || got != sample.Input {
				t.Fatalf("%s wrong trial input: %v", sample.ID, err)
			}
			wrongScene := req
			wrongScene.Scene = "seo-news"
			if sample.Scene == "seo-news" {
				wrongScene.Scene = "seo-page"
			}
			if _, err := trialInput(key, wrongScene); err != ai.ErrBadRequest {
				t.Fatalf("%s accepted another scene: %v", sample.ID, err)
			}
			unknown := req
			unknown.SampleID = "retired-sample"
			if _, err := trialInput(key, unknown); err != ai.ErrBadRequest {
				t.Fatalf("%s accepted an unknown sample: %v", key, err)
			}
			for _, stage := range []string{"", "wrong"} {
				other := req
				other.Stage = stage
				if _, err := trialInput(key, other); err == nil {
					t.Fatalf("%s accepted stage %q", sample.ID, stage)
				}
			}
			req.Sample = &sample.Input
			if _, err := trialInput(key, req); err == nil {
				t.Fatalf("%s allowed overriding a required sample", sample.ID)
			}
			req.SampleID = ""
			if _, err := trialInput(key, req); err != nil {
				t.Fatalf("%s rejected custom input: %v", sample.ID, err)
			}
		}
	}
}

func TestWritingSkillReleaseReceipts(t *testing.T) {
	for key, version := range installedSkillVersions {
		seed := legacyFixture()
		st := skillState{
			row: model.AISkill{
				SkillKey:      key,
				ActiveVersion: version,
				BaseVersion:   version,
				DraftRevision: 2,
				Draft:         &seed,
				Tests:         map[string]model.AITest{},
			},
			settings: model.AISettings{
				Enabled: true,
			},
			deps: map[string]uint64{},
		}
		for other, dependency := range installedSkillVersions {
			if other != key {
				st.deps[other] = dependency
			}
		}
		var ids []string
		for _, f := range aiSamples(key) {
			if _, err := st.releaseTests(ids); err == nil {
				t.Fatalf("%s accepted incomplete suite", key)
			}
			test := model.AITest{
				TestID:        "test-" + f.ID,
				ActiveVersion: version,
				DraftRevision: 2,
				SuiteVersion:  writingSuiteVersion,
				Dependencies:  st.deps,
				Passed:        true,
			}
			st.row.Tests[f.ID] = test
			ids = append(ids, test.TestID)
		}
		first := aiSamples(key)[0].ID
		unrelated := st.row.Tests[first]
		unrelated.TestID = "unrelated"
		st.row.Tests["unrelated"] = unrelated
		if got, err := st.releaseTests(ids); err != nil || len(got) != len(ids) {
			t.Fatalf("%s rejected valid suite: %v", key, err)
		}
		wrongIDs := slices.Clone(ids)
		wrongIDs[0] = unrelated.TestID
		_, err := st.releaseTests(wrongIDs)
		aitest.RequireCode(t, err, 409)
		old := st.row.Tests[first]
		old.SuiteVersion--
		st.row.Tests[first] = old
		if len(st.detail().Tests) != len(ids)-1 {
			t.Fatalf("%s exposed obsolete or unrelated receipts", key)
		}
		_, err = st.releaseTests(ids)
		aitest.RequireCode(t, err, 422)
		old.SuiteVersion = writingSuiteVersion
		st.row.Tests[first] = old
		// 只改变另一项技能的生效版本，核对原有试跑凭证立即失效。
		st.deps = maps.Clone(st.deps)
		for dependency := range st.deps {
			st.deps[dependency]++
		}
		if _, err := st.releaseTests(ids); err == nil || len(st.validTests()) != 0 {
			t.Fatalf("%s used receipts from another rule dependency", key)
		}
	}
}

// sampleWritingReply 提供三类 SEO 必测样例的模型应答。
func sampleWritingReply(t *testing.T, f dto.AISample) string {
	t.Helper()
	switch f.Scene {
	case "seo-page":
		return `{"status":"suggested","reason":"说明材料核对方法。","focus":"如何比对简历和工作证明？","basis":[{"source":"body","segment":"E1","quote":"按任职时间比对简历和工作证明"}],"warnings":[],"suggestion":{"title":"怎样核对简历和工作证明 | {site_name}","description":"按任职时间比对简历和工作证明，标出单位名称不同的地方。"}}`
	case "seo-news":
		return `{"status":"suggested","reason":"明确调整范围。","focus":"哪些安排有变动？","basis":[{"source":"body","segment":"E1","quote":"本次只调整预约安排，正式递交时间不变"}],"warnings":[],"suggestion":{"title":"材料预约安排调整","description":"本次只调整预约安排，正式递交时间不变。"}}`
	case "seo-category":
		return `{"status":"suggested","reason":"明确比较内容。","focus":"如何比较项目？","basis":[{"source":"body","segment":"E1","quote":"可比较各项目的材料和流程"}],"warnings":[],"suggestion":{"title":"如何比较项目材料和流程","description":"可比较各项目的材料和流程，各项目的办理要求可能不同。"}}`
	}
	t.Fatalf("未知试跑场景 %q", f.Scene)
	return ""
}

func TestWritingSkillModelSamples(t *testing.T) {
	for _, key := range writingSkillOrder {
		for _, f := range aiSamples(key) {
			t.Run(f.ID, func(t *testing.T) {
				raw := sampleWritingReply(t, f)
				result, err := seo.Parse(f.Input, raw)
				if err != nil {
					t.Fatal(err)
				}
				if ok, reason := checkSEOTrial(f.Scene, result); !ok {
					t.Fatalf("%s: %+v", reason, result)
				}
			})
		}
	}
}

// TestMarkdownRules 检查长篇旧稿转换、敏感信息、混合执行和新版本存储格式。
func TestMarkdownRules(t *testing.T) {
	old := seo.Rules{
		Steps:           strings.Repeat("字", 12000),
		Requirements:    "甲",
		PositiveExample: "乙",
		NegativeExample: "丙",
	}
	doc := old.Document()
	if err := ai.ValidateRules(doc); err != nil || !strings.Contains(doc.Markdown, old.Steps) || !strings.HasSuffix(doc.Markdown, "丙") {
		t.Fatalf("旧稿转换丢失内容：%v", err)
	}
	for _, text := range []string{"# 示例\n> 引用", "  无标题\n", strings.Repeat("界", 8193), strings.Repeat("文", 30000)} {
		doc.Markdown = text
		raw, err := json.Marshal(doc)
		var got seo.Rules
		if err != nil || json.Unmarshal(raw, &got) != nil || got != doc || strings.Contains(string(raw), "steps") || ai.ValidateRules(got) != nil {
			t.Fatal("文档未按原文保存")
		}
	}
	for _, text := range []string{" \n", "api_key=sample-key", strings.Repeat("界", 8193) + "\x00"} {
		doc.Markdown = text
		if ai.ValidateRules(doc) == nil {
			t.Fatal("接受了无效规则")
		}
	}
	doc.Markdown = "按原稿核查"
	system, _ := seo.Prompt(seo.Input{}, "seo-news", old, doc)
	if !strings.Contains(system, `"common":{"steps":`) || !strings.Contains(system, `"skill":{"markdown":"按原稿核查"}`) {
		t.Fatal("混合版本未独立组装")
	}
	if json.Unmarshal([]byte(`{"steps":"甲","markdown":"乙"}`), &doc) == nil {
		t.Fatal("接受了两份规则")
	}
}
