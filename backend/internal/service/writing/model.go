//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  模型调用、阶段材料和技能试跑
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/writing/review"
)

var writingPolicyQuestion = regexp.MustCompile(`(?:申请|续签|签证|居留|入籍|移民|办理|受养|递交|投资).{0,12}(?:门槛|资格|条件是什么|要多少钱|费用是多少|要多久|截止日|最低金额|期限是|年龄限制)|能否.{0,8}(?:申请|续签|入境|受雇|随行|工作|就读)|(?:法定|官方)(?:要求|规定|收费)`)

var answerPolicy = regexp.MustCompile(`法规|政策|法定|批准|获批|审批|申请|签证|续签|移民|许可|递交|受理|居留|入境|出境|纳税|准入|配额|官方|主管机关|转签|入籍`)

func writingEssential(subject, question string, unit coverageUnit) bool {
	text := coverageText(unit.text)
	if coveragePromise.MatchString(text) {
		return false
	}
	return writingPolicyQuestion.MatchString(subject) || writingPolicyQuestion.MatchString(question) || writingContextIssue(unit, text) != ""
}

type writingPlan struct {
	Question   string             `json:"question"`
	Outline    []string           `json:"outline"`
	References []writingReference `json:"references"`
}
type writingDraft struct {
	ArticleTitle string             `json:"article_title"`
	Blocks       []dto.WritingBlock `json:"blocks"`
	Changes      []string           `json:"changes"`
	Issues       review.Issues      `json:"issues"`
}
type claimLink struct {
	Text   string `json:"text"`
	ID     string `json:"id"`
	Anchor string `json:"anchor"`
}

type writingAssessment struct {
	Claims      []claimLink `json:"claims,omitempty"`
	Ref         string      `json:"ref"`
	Text        string      `json:"text"`
	Verdict     string      `json:"verdict"`
	EvidenceIDs []string    `json:"evidence_ids"`
	Reason      string      `json:"reason"`
}
type writingReport struct {
	Checks      []writingAssessment `json:"checks"`
	Issues      review.Issues       `json:"issues"`
	Suggestions []string            `json:"suggestions,omitempty"`
}
type writingWork struct {
	in              dto.WritingInput
	stamp           [32]byte
	projects        ai.CategoryPreview
	original        [][]dto.WritingBlock
	feedback        *reviewFeedback
	plan            writingPlan
	scopes          []repository.WritingScope
	searchHints     map[repository.WritingScope]writingHint
	lookup          *writingSearch
	overLimit       bool
	questions       []writingQuestionMatch
	proofs          []writingProof
	gaps            []string
	priorIssues     []string
	essential       []string
	needsEvidence   bool
	title           string
	candidate       [][]dto.WritingBlock
	changes, issues []string
	suggestions     []string // 可选表达建议，不进入待修订问题或证据判断。
	checks          []dto.WritingCheck
	links           map[string][]claimLink
	coverage        *dto.WritingCoverage
	seo             *seo.Result
}

// writingBody 是写作任务单个分段的只读视图，直接复用候选稿中的正文块。
type writingBody struct {
	// title 是本轮审校的稿件标题。
	title string
	// blocks 按候选稿中的顺序包含所有可编辑和只读块。
	blocks []dto.WritingBlock
}

// body 按从 1 开始的任务分段编号取出待审校内容。
func (w *writingWork) body(part int) writingBody {
	return writingBody{
		title:  w.title,
		blocks: w.candidate[part-1],
	}
}

func (w *writingWork) evidence() []policy.Check {
	var list []policy.Check
	for _, p := range w.proofs {
		list = append(list, p.check)
	}
	return list
}
func (w *writingWork) seoInput() seo.Input {
	in := writingInput(w.in)
	in.Extra.Projects = w.projects.Items
	in.Extra.Partial = in.Extra.Partial || w.projects.Partial
	if w.in.Mode != "seo" {
		text := writingText(w.candidate)
		in.Subject = w.title
		in.Excerpt = ai.Clip(text, 4000)
		in.Extra.Partial = in.Excerpt != text
		in.Extra.Policies = w.evidence()
	}
	return in
}

// writeOnce 调用当前阶段的模型并解析返回的工作副本。
func (s *Service) writeOnce(ctx context.Context, w *writingWork, step Step, run ai.Run) (Outcome, error) {
	if !w.safeMaterials() {
		return Failed, ai.ErrBlocked
	}
	if step.Stage == "seo" {
		run.Input = w.seoInput()
		if err := ai.ValidateInput(run.Input, run.Scene); err != nil {
			return Failed, err
		}
		result, err := s.deps.Models.Generate(ctx, run)
		if err != nil {
			return Failed, err
		}
		w.seo = &result
		return OK, nil
	}
	repo := s.deps.Policies(ctx)
	if step.Stage == "plan" {
		if err := w.loadWritingHints(repo); err != nil {
			return Failed, err
		}
		lookup := w.searchWritingScopes(w.scopes, false)
		// 嵌入服务仅辅助排序，配置不可用时保留全文检索结果。
		if len(lookup.catalogue) >= 2 {
			if embedding, err := s.deps.EmbeddingModel(ctx); err == nil && embedding != "" {
				w.rerankWriting(ctx, &lookup, embedding, &http.Transport{DisableKeepAlives: true})
			}
		}
		w.lookup = &lookup
	}
	system, user := w.prompt(step, run.Common.Rules, run.Skill.Rules)
	if !ai.SafePrompt(user) {
		return Failed, ai.ErrBlocked
	}
	outcome := OK
	_, err := s.deps.Models.Complete(ctx, run, system, user, func(raw string) (string, error) {
		var err error
		switch step.Stage {
		case "plan":
			err = w.parsePlan(raw)
			if err != nil && w.in.Mode == "review" {
				// 只在确实收到模型回复时采用本地检索。拒绝整份回复，不复用任何字段。
				// 连接、额度、权限或读库失败仍走正常错误路径。
				w.plan = writingPlan{}
				return "plan_rejected", nil
			}
		case "create", "optimize", "revise":
			err = w.parseDraft(step, raw)
		case "review", "recheck":
			outcome, err = w.parseReview(step, raw)
		default:
			return "", ai.ErrBadRequest
		}
		return step.Stage, err
	})
	if err == nil && step.Stage == "plan" {
		w.proofs, w.gaps, err = w.resolveReviewPlan(repo)
		w.overLimit = w.lookup.overLimit
		w.lookup, w.searchHints = nil, nil
		if w.in.Mode == "review" {
			// 所有批次已上传，复审、生成 SEO 与采用时始终使用编辑提交的同一份正文。
			w.title, w.candidate = w.in.Subject, w.original
		}
	}
	if err == nil && step.Part == w.in.PartCount && (step.Stage == "create" || step.Stage == "optimize" || step.Stage == "revise") {
		err = w.supplementProofs(repo)
	}
	return outcome, err
}

func trialWork(stage, scene string, in seo.Input) writingWork {
	block := []dto.WritingBlock{{ID: "B1", Kind: "paragraph", Text: in.Excerpt}}
	return writingWork{in: dto.WritingInput{Mode: stage, Scene: scene, Subject: in.Subject, References: in.Excerpt, PartCount: 1}, original: [][]dto.WritingBlock{block}, candidate: [][]dto.WritingBlock{block}, title: in.Subject}
}

// TrialPrompt 使用正式任务的提示词为单阶段试跑准备输入。
func TrialPrompt(key, stage, scene string, in seo.Input, common, skill seo.Rules) (string, string) {
	w := trialWork(stage, scene, in)
	if stage == "plan" {
		w.in.Mode = strings.TrimPrefix(key, "writing-")
	}
	return w.prompt(Step{
		Stage: stage,
		Part:  1,
	}, common, skill)
}

// ParseTrial 按正式任务的规则解析单阶段试跑的结果。
func ParseTrial(stage, scene string, in seo.Input, raw string) (string, error) {
	w := trialWork(stage, scene, in)
	step := Step{
		Stage: stage,
		Part:  1,
	}
	switch stage {
	case "plan":
		if w.parsePlan(raw) != nil || len(w.plan.References) > 0 {
			return "", ai.ErrBadRequest
		}
		return w.plan.Question + "\n" + strings.Join(w.plan.Outline, "\n"), nil
	case "create", "optimize", "revise":
		if err := w.parseDraft(step, raw); err != nil {
			return "", err
		}
		return strings.TrimSpace(w.title + "\n" + writingText(w.candidate) + "\n" + strings.Join(w.issues, "\n")), nil
	case "review", "recheck":
		if _, err := w.parseReview(step, raw); err != nil || w.coverage.Status == "incomplete" {
			return "", ai.ErrBadRequest
		}
		var lines []string
		for _, c := range w.checks {
			lines = append(lines, c.Ref+" "+c.Status+" "+c.Reason)
		}
		return strings.Join(append(lines, w.issues...), "\n"), nil
	}
	return "", ai.ErrBadRequest
}
