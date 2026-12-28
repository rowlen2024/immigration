//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作结果采用与页面事务
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/net/html"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// allowsWritingFields 按任务审核结果判断能否采用所选字段。
func allowsWritingFields(t *Task[writingWork], fields []string) bool {
	if t.Saved || len(fields) == 0 || len(fields) > 3 || t.Flow.State != "done" && t.Flow.State != "failed" {
		return false
	}
	for i, field := range fields {
		if !slices.Contains([]string{"body", "title", "description"}, field) || slices.Contains(fields[:i], field) {
			return false
		}
	}
	body, title, description := slices.Contains(fields, "body"), slices.Contains(fields, "title"), slices.Contains(fields, "description")
	if body != (t.Work.in.Mode != "seo") || body && !t.Flow.Approved {
		return false
	}
	if body && containsOriginalMask(t.Work.title+"\n"+writingText(t.Work.candidate)) {
		return false
	}
	if !title && !description {
		return body
	}
	result := t.Work.seo
	if result == nil || result.Status != "suggested" || result.Suggestion == nil || result.Apply == nil {
		return false
	}
	if title && containsOriginalMask(result.Suggestion.Title) || description && containsOriginalMask(result.Suggestion.Description) {
		return false
	}
	if title && description {
		return result.Apply.Both.Allowed
	}
	return title && result.Apply.Title.Allowed || description && result.Apply.Description.Allowed
}

// VerifyWriting 复查当前材料与允许采用的字段，为本次选择签发凭证。
func (s *Service) VerifyWriting(ctx context.Context, uid uint64, id string, rev uint64, fields []string) (dto.WritingAdoption, error) {
	var empty dto.WritingAdoption
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return empty, err
	}
	defer t.Unlock()
	if rev != t.Flow.Revision || !allowsWritingFields(t, fields) {
		return empty, ai.ErrConflict
	}
	if _, err := s.writingRun(ctx, uid, &t.Work, t.Flow.Stage); err != nil {
		return empty, err
	}
	t.VerifiedUntil = s.deps.AdoptionTime().Add(15 * time.Minute)
	t.Adoption = &dto.WritingAdoption{
		TaskID:           id,
		AdoptionRevision: uuid.NewString(),
		BaseRevision:     t.Work.in.BaseRevision,
		Fields:           slices.Clone(fields),
	}
	return *t.Adoption, nil
}

// 对照净化后的可见内容。只允许行内格式、图片及段落边界，表格分隔符与编辑器一致。
func writingVisible(content string) (string, bool) {
	root, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return "", false
	}
	var b strings.Builder
	var walk func(*html.Node) bool
	walk = func(n *html.Node) bool {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return true
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "style", "script", "template", "noscript":
				return false
			case "p", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "br":
				b.WriteByte('\n')
			case "td", "th":
				if n.PrevSibling != nil {
					b.WriteString(" / ")
				}
			}
			for _, a := range n.Attr {
				if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" || a.Key == "style" && strings.Contains(strings.ToLower(a.Val), "display") {
					return false
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if !walk(child) {
				return false
			}
		}
		return true
	}
	if !walk(root) {
		return "", false
	}
	return strings.Join(strings.Fields(b.String()), " "), true
}

// 超长段可能按句分批，渲染时分界处不会额外插入空格。
// 只允许完整句之间省去分隔，不删除词内、数字或单位之间的空白。
func (w *writingWork) matchesVisible(visible string) bool {
	var previous string
	for _, batch := range w.candidate {
		for _, b := range batch {
			if previous != "" {
				last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(previous, "”」』’）】"))
				if strings.HasPrefix(visible, " ") {
					visible = visible[1:]
				} else if !strings.ContainsRune("。！？!?", last) {
					return false
				}
			}
			previous = strings.Join(strings.Fields(b.Text), " ")
			if previous == "" || !strings.HasPrefix(visible, previous) {
				return false
			}
			visible = visible[len(previous):]
		}
	}
	return visible == ""
}

var writingVisibleURL = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s，。；！？、]+`)

// 与 seo-input.ts 的 redact 对齐。用于送审前安全检查和核对锁定版本的原值，
// 不得用脱敏后的相等代替新采用字段的逐字比对。
var writingRedactions = []*regexp.Regexp{
	regexp.MustCompile(`\p{Cf}`),
	writingVisibleURL,
	regexp.MustCompile(`(?i)[\w.+%-]{1,100}\s*[@＠]\s*[\w.-]+\.[a-z]{2,}`),
	regexp.MustCompile(`(?:\+?86[\s-]?)?1[3-9]\d[\s-]?\d{4}[\s-]?\d{4}|0\d{2,3}[-\s]?\d{7,8}|\+\d[\d ()-]{7,18}\d|\b\d{3}[\s-]\d{3}[\s-]\d{4}\b`),
	regexp.MustCompile(`(?i)(?:微信号?|wx|QQ号?|电话|手机号?|邮箱)\s*[:：]?\s*[\w.+@-]{5,}`),
}

func redactWritingField(normalized string) string {
	for _, rule := range writingRedactions {
		normalized = rule.ReplaceAllString(normalized, "")
	}
	return strings.Join(strings.Fields(normalized), " ")
}

func writingOriginalMatches(actual, expected, stored string) bool {
	normalized := strings.Join(strings.Fields(actual), " ")
	return normalized == expected || actual == stored && redactWritingField(normalized) == expected
}

func (w *writingWork) matchesPageVersion(p *model.Page, fields []string, previous *model.Page) bool {
	if previous == nil {
		previous = &model.Page{}
	}
	if p.PageType != writingPageType(w.in.Scene) {
		return false
	}
	if slices.Contains(fields, "body") {
		visible, ok := writingVisible(p.Content)
		if !ok || visible == "" || w.title != p.Title || !w.matchesVisible(visible) {
			return false
		}
	} else if !writingOriginalMatches(p.Title, w.in.Subject, previous.Title) {
		return false
	}
	title, description := w.in.SEO.Title, w.in.SEO.Description
	if slices.Contains(fields, "title") {
		title = w.seo.Suggestion.Title
	}
	if slices.Contains(fields, "description") {
		description = w.seo.Suggestion.Description
	}
	match := func(field, expected, actual string) bool {
		if slices.Contains(fields, field) {
			return actual == expected
		}
		// 模型收到的是脱敏预览。未采用的原字段可保留锁定版本中的原值。
		stored := previous.MetaTitle
		if field == "description" {
			stored = previous.MetaDescription
		}
		return writingOriginalMatches(actual, expected, stored)
	}
	return match("title", title, p.MetaTitle) && match("description", description, p.MetaDescription)
}
func (w *writingWork) pageRefs(p *model.Page) []model.PagePolicyRef {
	base := model.PagePolicyRef{
		PageID:      p.ID,
		SavedDigest: fmt.Sprintf("%x", p.ReviewDigest()),
		BodyDigest:  fmt.Sprintf("%x", p.BodyDigest()),
	}
	var refs []model.PagePolicyRef
	for _, proof := range w.proofs {
		check := proof.check
		if !slices.ContainsFunc(w.checks, func(c dto.WritingCheck) bool {
			return c.Status == "supported" && slices.Contains(c.EvidenceIDs, check.ID)
		}) {
			continue
		}
		ref := base
		ref.PolicyID, ref.Version, ref.Scope = proof.ref.Key, check.Version, proof.scope
		ref.EventDate, ref.Historical, ref.Quote = proof.ref.EventDate, proof.ref.Historical, w.proofQuote(proof)
		if ref.Quote == "" {
			return nil
		}
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return []model.PagePolicyRef{base}
	}
	return refs
}

// SaveWritingPage 在同一事务中锁定底稿、保存页面并按需替换政策引用。
func (s *Service) SaveWritingPage(ctx context.Context, uid, id uint64, req dto.UpdatePageRequest) (*model.Page, error) {
	a := req.AIAdoption
	if a == nil {
		return nil, ai.ErrBadRequest
	}
	t, err := s.lockWriting(ctx, uid, a.TaskID)
	if err != nil {
		return nil, err
	}
	defer t.Unlock()
	w := &t.Work
	if w.in.Scene == "seo-category" || id != w.in.PageID || t.Adoption == nil || snapshot.Digest(a) != snapshot.Digest(t.Adoption) || !s.deps.AdoptionTime().Before(t.VerifiedUntil) || !allowsWritingFields(t, a.Fields) {
		return nil, ai.ErrConflict
	}
	if _, err := s.writingRun(ctx, uid, w, t.Flow.Stage); err != nil {
		return nil, err
	}
	var saved *model.Page
	err = s.deps.Transaction(ctx, func(tx SaveTx) error {
		if len(w.proofs) > 0 {
			// 与发布、撤回共用锁。普通一致性读取必须在获取锁之后进行。
			if err := tx.LockPolicies(); err != nil {
				return err
			}
		}
		var previous *model.Page
		if id != 0 {
			before, err := tx.LockPage(id)
			if err != nil || snapshot.Page(before) != a.BaseRevision {
				return ai.ErrConflict
			}
			previous = &before
		}
		if err := w.revalidate(tx.Versions); err != nil {
			return err
		}
		var err error
		if id == 0 {
			create := dto.CreatePageRequest(req)
			saved, err = tx.Pages.Create(&create)
		} else {
			// 采用只能使用已验证凭证绑定的底稿，不能信任普通更新字段。
			req.BaseRevision = a.BaseRevision
			saved, err = tx.Pages.Update(id, req)
		}
		if err != nil {
			return err
		}
		if !w.matchesPageVersion(saved, a.Fields, previous) || !s.deps.AdoptionTime().Before(t.VerifiedUntil) {
			return ai.ErrConflict
		}
		if slices.Contains(a.Fields, "body") {
			return w.recordApproval(tx, uid, saved.ID, "adopt", w.pageRefs(saved))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	t.Saved = true
	t.Adoption = nil
	return saved, nil
}
