package service

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/writing"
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
type writingAssessment struct {
	Ref         string   `json:"ref"`
	Text        string   `json:"text"`
	Verdict     string   `json:"verdict"`
	EvidenceIDs []string `json:"evidence_ids"`
	Reason      string   `json:"reason"`
}
type writingReport struct {
	Checks []writingAssessment `json:"checks"`
	Issues review.Issues       `json:"issues"`
}
type writingWork struct {
	in              dto.WritingInput
	stamp           [32]byte
	projects        CategoryPreview
	original        [][]dto.WritingBlock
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
	checks          []dto.WritingCheck
	coverage        *dto.WritingCoverage
	seo             *seo.Result
}

func (w *writingWork) body(part int) seo.BodyInput {
	in := seo.BodyInput{PageType: writingPageType(w.in.Scene), Subject: w.title}
	for _, b := range w.candidate[part-1] {
		in.Blocks = append(in.Blocks, seo.BodyBlock{ID: b.ID, Kind: b.Kind, Text: b.Text})
	}
	return in
}
func (w *writingWork) evidence() []policy.Check {
	var list []policy.Check
	for _, p := range w.proofs {
		list = append(list, p.check)
	}
	return list
}
func clippedWriting(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n])
}

func (w *writingWork) seoInput() seo.Input {
	in := writingInput(w.in)
	in.Extra.Projects = w.projects.Items
	in.Extra.Partial = in.Extra.Partial || w.projects.Partial
	if w.in.Mode != "seo" {
		text := writingText(w.candidate)
		in.Subject = w.title
		in.Excerpt = clippedWriting(text, 4000)
		in.Extra.Partial = in.Excerpt != text
		in.Extra.Policies = w.evidence()
	}
	return in
}

// writeOnce 调用当前阶段的模型并解析返回的工作副本。
func (s *writingService) writeOnce(ctx context.Context, w *writingWork, step writing.Step, run ai.Run) (writing.Outcome, error) {
	if step.Stage == "seo" {
		run.Input = w.seoInput()
		if err := validateAIInput(run.Input, run.Scene); err != nil {
			return writing.Failed, err
		}
		result, err := s.models.generate(ctx, run)
		if err != nil {
			return writing.Failed, err
		}
		w.seo = &result
		return writing.OK, nil
	}
	repo := s.policies(ctx)
	if step.Stage == "plan" {
		if err := w.loadWritingHints(repo); err != nil {
			return writing.Failed, err
		}
		lookup := w.searchWritingScopes(w.scopes, false)
		// 嵌入服务仅辅助排序，配置不可用时保留全文检索结果。
		if len(lookup.catalogue) >= 2 {
			if cfg, err := loadPolicySettings(repo, false); err == nil && cfg.EmbedModel != "" {
				w.rerankWriting(ctx, &lookup, cfg.EmbedModel, &http.Transport{DisableKeepAlives: true})
			}
		}
		w.lookup = &lookup
	}
	system, user := w.prompt(step, run.Common.Rules, run.Skill.Rules)
	outcome := writing.OK
	_, err := s.models.complete(ctx, run, system, user, func(raw string) (string, error) {
		var err error
		switch step.Stage {
		case "plan":
			err = w.parsePlan(raw)
		case "create", "optimize", "revise":
			err = w.parseDraft(step, raw)
		case "review", "recheck":
			outcome, err = w.parseReview(step, raw)
		default:
			return "", aiBadRequest
		}
		return step.Stage, err
	})
	if err == nil && step.Stage == "plan" {
		w.proofs, w.gaps, err = w.resolvePlanProofs(repo)
		w.overLimit = w.lookup.overLimit
		w.lookup, w.searchHints = nil, nil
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
func writingTrialPrompt(key, stage, scene string, in seo.Input, common, skill seo.Rules) (string, string) {
	w := trialWork(stage, scene, in)
	if stage == "plan" {
		w.in.Mode = strings.TrimPrefix(key, "writing-")
	}
	return w.prompt(writing.Step{
		Stage: stage,
		Part:  1,
	}, common, skill)
}
func parseWritingTrial(stage, scene string, in seo.Input, raw string) (string, error) {
	w := trialWork(stage, scene, in)
	step := writing.Step{
		Stage: stage,
		Part:  1,
	}
	switch stage {
	case "plan":
		if w.parsePlan(raw) != nil || len(w.plan.References) > 0 {
			return "", aiBadRequest
		}
		return w.plan.Question + "\n" + strings.Join(w.plan.Outline, "\n"), nil
	case "create", "optimize", "revise":
		if err := w.parseDraft(step, raw); err != nil {
			return "", err
		}
		return strings.TrimSpace(w.title + "\n" + writingText(w.candidate) + "\n" + strings.Join(w.issues, "\n")), nil
	case "review", "recheck":
		if _, err := w.parseReview(step, raw); err != nil || w.coverage.Status == "incomplete" {
			return "", aiBadRequest
		}
		var lines []string
		for _, c := range w.checks {
			lines = append(lines, c.Ref+" "+c.Status+" "+c.Reason)
		}
		return strings.Join(append(lines, w.issues...), "\n"), nil
	}
	return "", aiBadRequest
}
