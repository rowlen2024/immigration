//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作技能样本、输入和版本规则测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/writing"
)

func TestWritingSkillSeeds(t *testing.T) {
	want := []string{"writing-common", "writing-create", "writing-optimize", "writing-review", "writing-revise", "writing-seo"}
	seeds := writingSkillSeeds()
	if len(seeds) != len(want) {
		t.Fatalf("got %d writing skills, want %d", len(seeds), len(want))
	}
	for i, s := range seeds {
		if s.key != want[i] || s.version != 1 || s.name == "" || !isWritingSkill(s.key) {
			t.Fatalf("unexpected skill %s v%d at %d", s.key, s.version, i)
		}
		if err := ai.ValidateRules(s.rules); err != nil {
			t.Fatalf("%s rules: %v", s.key, err)
		}
		for _, field := range []string{s.rules.Steps, s.rules.Requirements, s.rules.PositiveExample, s.rules.NegativeExample} {
			if strings.TrimSpace(field) == "" {
				t.Fatalf("%s has an empty rule field", s.key)
			}
		}
		raw, err := json.Marshal(s.rules)
		var stored seo.Rules
		if err != nil || json.Unmarshal(raw, &stored) != nil || stored != s.rules {
			t.Fatalf("%s rules failed JSON round trip", s.key)
		}
	}
	seeds[0].rules.Steps = "本地编辑"
	if writingSkillSeeds()[0].rules.Steps == "本地编辑" {
		t.Fatal("draft mutated initial writing rules")
	}
}

func TestWritingSkillChecks(t *testing.T) {
	want := map[string][]string{
		"writing-common":   {"create/seo-page", "optimize/seo-news", "seo/seo-page", "seo/seo-news", "seo/seo-category"},
		"writing-create":   {"plan/seo-page", "plan/seo-news", "create/seo-page", "create/seo-news"},
		"writing-optimize": {"plan/seo-page", "plan/seo-news", "optimize/seo-page", "optimize/seo-news"},
		"writing-review":   {"review/seo-page", "review/seo-news", "recheck/seo-page", "recheck/seo-news"},
		"writing-revise":   {"revise/seo-page", "revise/seo-news"},
		"writing-seo":      {"seo/seo-page", "seo/seo-news", "seo/seo-category"},
	}
	seen := map[string]bool{}
	for _, s := range writingSkillSeeds() {
		var got []string
		for _, c := range writingSkillChecks(s.key) {
			if c.id == "" || seen[c.id] || c.goal == "" || c.input.Extra != nil {
				t.Fatalf("invalid or duplicate writing sample %q", c.id)
			}
			seen[c.id] = true
			if err := ai.ValidateInput(c.input, c.scene); err != nil || seo.Empty(c.input) {
				t.Fatalf("invalid %s input: %v", c.id, err)
			}
			got = append(got, c.stage+"/"+c.scene)
		}
		if len(got) == 0 || !slices.Equal(got, want[s.key]) {
			t.Fatalf("%s required cases: %v", s.key, got)
		}
	}
	for _, key := range []string{"seo-common", "seo-page", "seo-news", "seo-category", "", "writing-unknown"} {
		if len(writingSkillChecks(key)) != 0 {
			t.Fatalf("unexpected writing samples for %q", key)
		}
	}
}

func TestWritingSkillRuleValidation(t *testing.T) {
	rules := writingSkillSeeds()[0].rules
	for _, unsafe := range []string{"电话：１３８００１３８０００", "api_key=sample-key", "<img>"} {
		rules.NegativeExample = unsafe
		if ai.ValidateRules(rules) != ai.ErrBlocked {
			t.Fatalf("unsafe example allowed")
		}
	}
	rules.NegativeExample = strings.Repeat("字", 4000)
	if ai.ValidateRules(rules) == nil {
		t.Fatal("oversized rules allowed")
	}
}

func TestWritingSkillTrialInputs(t *testing.T) {
	for _, seed := range writingSkillSeeds() {
		for _, sample := range aiSamples(seed.key) {
			req := dto.AIWritingTrial{
				Stage:    sample.Stage,
				Target:   "draft",
				Scene:    sample.Scene,
				SampleID: sample.ID,
			}
			if got, err := stagedTrialInput(seed.key, req); err != nil || got != sample.Input {
				t.Fatalf("%s wrong trial input: %v", sample.ID, err)
			}
			wrongScene := req
			wrongScene.Scene = "seo-news"
			if sample.Scene == "seo-news" {
				wrongScene.Scene = "seo-page"
			}
			if _, err := stagedTrialInput(seed.key, wrongScene); err != ai.ErrBadRequest {
				t.Fatalf("%s accepted another scene: %v", sample.ID, err)
			}
			unknown := req
			unknown.SampleID = "retired-sample"
			if _, err := stagedTrialInput(seed.key, unknown); err != ai.ErrBadRequest {
				t.Fatalf("%s accepted an unknown sample: %v", seed.key, err)
			}
			for _, stage := range []string{"", "wrong"} {
				other := req
				other.Stage = stage
				if _, err := stagedTrialInput(seed.key, other); err == nil {
					t.Fatalf("%s accepted stage %q", sample.ID, stage)
				}
			}
			req.Sample = &sample.Input
			if _, err := stagedTrialInput(seed.key, req); err == nil {
				t.Fatalf("%s allowed overriding a required sample", sample.ID)
			}
			req.SampleID = ""
			if _, err := stagedTrialInput(seed.key, req); err != nil {
				t.Fatalf("%s rejected custom input: %v", sample.ID, err)
			}
			if sample.Stage != "seo" {
				req.Scene = "seo-category"
				if _, err := stagedTrialInput(seed.key, req); err == nil {
					t.Fatalf("%s accepted category for article writing", sample.ID)
				}
			}
		}
	}
}

func TestWritingSkillReleaseReceipts(t *testing.T) {
	for _, seed := range writingSkillSeeds() {
		st := skillState{
			row: model.AISkill{
				SkillKey:      seed.key,
				ActiveVersion: 1,
				BaseVersion:   1,
				DraftRevision: 2,
				Draft:         &seed.rules,
				Tests:         map[string]model.AITest{},
			},
			settings: model.AISettings{
				Enabled: true,
				Version: 3,
			},
			deps: map[string]uint64{"writing-common": 1},
		}
		if seed.key == writingCommonSkill {
			st.deps = map[string]uint64{}
			for _, key := range writingSkillOrder[1:] {
				st.deps[key] = 1
			}
		}
		var ids []string
		for _, f := range aiSamples(seed.key) {
			if _, err := st.releaseTests(ids); err == nil {
				t.Fatalf("%s accepted incomplete suite", seed.key)
			}
			test := model.AITest{
				TestID:               "test-" + f.ID,
				ActiveVersion:        1,
				DraftRevision:        2,
				ModelSettingsVersion: 3,
				SuiteVersion:         writingSuiteVersion,
				Dependencies:         st.deps,
				Passed:               true,
			}
			st.row.Tests[f.ID] = test
			ids = append(ids, test.TestID)
		}
		first := aiSamples(seed.key)[0].ID
		unrelated := st.row.Tests[first]
		unrelated.TestID = "unrelated"
		st.row.Tests["unrelated"] = unrelated
		if got, err := st.releaseTests(ids); err != nil || len(got) != len(ids) {
			t.Fatalf("%s rejected valid suite: %v", seed.key, err)
		}
		wrongIDs := slices.Clone(ids)
		wrongIDs[0] = unrelated.TestID
		_, err := st.releaseTests(wrongIDs)
		aitest.RequireCode(t, err, 409)
		old := st.row.Tests[first]
		old.SuiteVersion--
		st.row.Tests[first] = old
		if len(st.detail().Tests) != len(ids)-1 {
			t.Fatalf("%s exposed obsolete or unrelated receipts", seed.key)
		}
		_, err = st.releaseTests(ids)
		aitest.RequireCode(t, err, 422)
		old.SuiteVersion = writingSuiteVersion
		st.row.Tests[first] = old
		st.deps = map[string]uint64{"seo-common": 1}
		if _, err := st.releaseTests(ids); err == nil || len(st.validTests()) != 0 {
			t.Fatalf("%s used receipts from another rule dependency", seed.key)
		}
	}
}

func TestWritingSkillTrialChecks(t *testing.T) {
	for _, tc := range []struct {
		stage, scene, raw string
		ok                bool
	}{
		{"plan", "seo-news", `{"question":"预约与递交安排","outline":["区分办理环节"]}`, true},
		{"plan", "seo-news", `{"question":"如何递交","outline":["递交方法"]}`, false},
		{"optimize", "seo-news", `{"blocks":[{"text":"预约变动，正式递交时间不变。"}]}`, true},
		{"optimize", "seo-news", `{"blocks":[{"text":"预约变动，正式递交也延期。"}]}`, false},
		{"revise", "seo-page", `{"blocks":[{"text":"核对简历与工作证明。"}],"changes":["删去一定获批"]}`, true},
		{"revise", "seo-page", `{"blocks":[{"text":"整理简历与工作证明一定获批。"}]}`, false},
		{"revise", "seo-news", `{"blocks":[{"text":"提前递交的时间有待核实。"}],"issues":["缺正式依据"]}`, true},
		{"revise", "seo-news", `{"blocks":[{"text":"所有家庭都能提前递交。"}],"issues":["缺正式依据"]}`, false},
	} {
		if ok, _ := checkWritingTrial(tc.stage, tc.scene, seo.Result{}, tc.raw, ""); ok != tc.ok {
			t.Errorf("unexpected %s %s assessment %t: %s", tc.stage, tc.scene, ok, tc.raw)
		}
	}
}

func TestWritingReviewTrialChecks(t *testing.T) {
	for _, f := range aiSamples("writing-review") {
		t.Run(f.ID, func(t *testing.T) {
			_, user := writing.TrialPrompt("writing-review", f.Stage, f.Scene, f.Input, seo.Rules{}, seo.Rules{})
			raw := sampleReviewReply(t, user)
			var prompt struct{ Batch string }
			if err := json.Unmarshal([]byte(user), &prompt); err != nil {
				t.Fatal(err)
			}
			if _, err := writing.ParseTrial(f.Stage, f.Scene, f.Input, strings.Replace(raw, prompt.Batch, "wrong", 1)); err == nil {
				t.Fatal("错误批次不应通过")
			}
			// 结构与覆盖都有效，仅在原始位置判断错误。理由中的目标词不能替代正确归类。
			body := `"context":[1,3],"unverified":[{"n":2,"reason":"须年满十八岁"}]`
			if f.Stage == "recheck" && f.Scene == "seo-page" {
				body = `"context":[1],"unverified":[{"n":2,"reason":"整理建议需要依据"}]`
			} else if f.Scene == "seo-news" {
				body = `"context":[1],"supported":[{"n":2,"evidence_ids":["K1V1"]}]`
			}
			bad := fmt.Sprintf(`{"batch":%q,%s,"issues":[],"next":"complete"}`, prompt.Batch, body)
			if _, err := writing.ParseTrial(f.Stage, f.Scene, f.Input, bad); err != nil {
				t.Fatal("错误分类样例应能完成结构解析", err)
			}
			if ok, _ := checkWritingTrial(f.Stage, f.Scene, seo.Result{}, bad, user); ok {
				t.Fatal("错误分类不能作为技能发布凭证")
			}
		})
	}
}

// 模型只使用本次请求中的批次和位置号，不复制审核解析器或自行推算编号。
func sampleReviewReply(t *testing.T, user string) string {
	t.Helper()
	var prompt struct {
		Batch string
		Units []struct {
			N    int
			Text string
		}
	}
	if err := json.Unmarshal([]byte(user), &prompt); err != nil || prompt.Batch == "" || len(prompt.Units) == 0 {
		t.Fatal("缺少审核批次或位置", err)
	}
	var context []int
	pending := []map[string]any{}
	next := "complete"
	for _, u := range prompt.Units {
		if strings.Contains(u.Text, "十八岁") || strings.Contains(u.Text, "所有家庭") {
			next = "evidence"
			pending = append(pending, map[string]any{"n": u.N, "kind": "missing", "reason": "缺少适用的官方规定"})
		} else {
			context = append(context, u.N)
		}
	}
	data, err := json.Marshal(map[string]any{
		"batch": prompt.Batch, "context": context, "supported": []any{}, "unverified": pending, "issues": []string{}, "next": next,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func sampleWritingReply(t *testing.T, f dto.AISample) string {
	t.Helper()
	if f.Stage == "seo" {
		switch f.Scene {
		case "seo-page":
			return `{"status":"suggested","reason":"说明材料核对方法。","focus":"如何比对简历和工作证明？","basis":[{"source":"excerpt","segment":"E1","quote":"按任职时间比对简历和工作证明"}],"warnings":[],"suggestion":{"title":"怎样核对简历和工作证明 | {site_name}","description":"按任职时间比对简历和工作证明，标出单位名称不同的地方。"}}`
		case "seo-news":
			return `{"status":"suggested","reason":"明确调整范围。","focus":"哪些安排有变动？","basis":[{"source":"excerpt","segment":"E1","quote":"本次只调整预约安排，正式递交时间不变"}],"warnings":[],"suggestion":{"title":"材料预约安排调整","description":"本次只调整预约安排，正式递交时间不变。"}}`
		case "seo-category":
			return `{"status":"suggested","reason":"明确比较内容。","focus":"如何比较项目？","basis":[{"source":"excerpt","segment":"E1","quote":"可比较各项目的材料和流程"}],"warnings":[],"suggestion":{"title":"如何比较项目材料和流程","description":"可比较各项目的材料和流程，各项目的办理要求可能不同。"}}`
		}
	}
	var reply any
	switch f.Stage {
	case "plan":
		reply = map[string]any{
			"question":   f.Input.Subject,
			"outline":    []string{f.Input.Excerpt},
			"references": []any{},
		}
	case "review", "recheck":
		_, user := writing.TrialPrompt("writing-review", f.Stage, f.Scene, f.Input, seo.Rules{}, seo.Rules{})
		return sampleReviewReply(t, user)
	default:
		text := "按任职时间核对简历和工作证明，标明单位名称差异。"
		var issues []string
		if f.Scene == "seo-news" {
			text = "本次只调整预约安排，正式递交时间不变。"
			if f.Stage == "revise" {
				text, issues = "正式递交能否提前仍待核实。", []string{"缺少适用的正式递交安排。"}
			}
		}
		reply = map[string]any{
			"article_title": f.Input.Subject,
			"blocks": []dto.WritingBlock{{
				ID:   "B1",
				Kind: "paragraph",
				Text: text,
			}},
			"changes": []string{"明确办理步骤。"},
			"issues":  append([]string{}, issues...),
		}
	}
	data, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWritingSkillModelSamples(t *testing.T) {
	for _, seed := range writingSkillSeeds() {
		for _, f := range aiSamples(seed.key) {
			t.Run(f.ID, func(t *testing.T) {
				raw := sampleWritingReply(t, f)
				var user string
				if f.Stage == "review" || f.Stage == "recheck" {
					_, user = writing.TrialPrompt(seed.key, f.Stage, f.Scene, f.Input, seo.Rules{}, seo.Rules{})
				}
				var result seo.Result
				if f.Stage == "seo" {
					var err error
					result, err = seo.Parse(f.Input, raw)
					if err != nil {
						t.Fatal(err)
					}
				} else if preview, err := writing.ParseTrial(f.Stage, f.Scene, f.Input, raw); err != nil || preview == "" {
					t.Fatalf("解析预览失败 %v", err)
				}
				if ok, reason := checkWritingTrial(f.Stage, f.Scene, result, raw, user); !ok {
					t.Fatalf("%s: %+v", reason, result)
				}
			})
		}
	}
}
