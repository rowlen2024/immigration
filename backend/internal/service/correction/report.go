package correction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
)

func binding(t model.CorrectionTask, kind string) string {
	return fmt.Sprintf("correction/%s/%d/%d/%d/%s", kind, t.UserID, t.PageID, t.ID, t.BaseRevision)
}

// 保留原文的风险随报告加密。按原句和改句关联，不依赖数据库返回顺序，旧报告可直接读取。
type storedReport struct {
	Body
	Boundaries map[string]string `json:"boundaries,omitempty"`
}

func findingKey(f ce.Finding) string {
	return fmt.Sprintf("%x", snapshot.Digest([]any{f.Line, f.Quote, f.Fix}))
}

func encodeReport(body Body, items []ce.Finding) ([]byte, error) {
	report := storedReport{Body: body, Boundaries: make(map[string]string)}
	for _, f := range items {
		if f.Boundary != "" {
			report.Boundaries[findingKey(f)] = f.Boundary
		}
	}
	return json.Marshal(report)
}

// Detail 按任务编号读取本人有权查看的历史报告。
func (s *Service) Detail(ctx context.Context, uid, id uint64) (Detail, error) {
	t, p, projects, err := s.load(ctx, uid, id)
	if err != nil {
		return Detail{}, err
	}
	latest, err := s.repo.Corrections(ctx).LatestIDs(uid, []uint64{p.ID}, projects)
	if err != nil {
		return Detail{}, err
	}
	return s.buildDetail(ctx, t, p, latest[p.ID])
}

// buildDetail 复用已授权的任务和当前底稿，仅在任务已生成报告时读取加密快照和引文。
func (s *Service) buildDetail(ctx context.Context, t model.CorrectionTask, p model.Page, latest uint64) (Detail, error) {
	out := Detail{
		LatestID:   latest,
		Task:       summary(t, p),
		PageStatus: p.Status,
		Body: Body{
			Lines:  []string{},
			After:  []string{},
			Limits: []string{},
		},
		Findings: []Finding{},
	}
	if !ready(t) {
		return out, nil
	}
	report, items, err := s.repo.Corrections(ctx).Report(t.ID)
	if err != nil {
		return Detail{}, safe(err)
	}
	raw, err := s.vault.Open(report.Body, binding(t, "report"))
	stored := storedReport{Body: out.Body}
	if err != nil || json.Unmarshal([]byte(raw), &stored) != nil || len(stored.Lines) != len(stored.After) || len(items) != t.FindingCount {
		return Detail{}, &ai.Error{Code: 500, Message: "无法读取该版本的纠错报告。"}
	}
	out.Body = stored.Body
	for _, f := range items {
		decision := f.Decision
		switch decision {
		case "saved":
			out.SavedCount++
			decision = "accepted"
		case "selected":
			decision = "accepted"
		case "accepted":
			out.LegacyCount++
		case "ignored":
			out.IgnoredCount++
		}
		item := readFinding(f)
		item.Boundary = stored.Boundaries[findingKey(item)]
		out.Findings = append(out.Findings, Finding{ID: f.ID, Finding: item, Decision: decision})
	}
	out.HandlingState = out.Handling(t.Status, t.FindingCount)
	return out, nil
}

func readFinding(f model.CorrectionFinding) ce.Finding {
	item := ce.Finding{Line: f.Line, Quote: f.Quote, Fix: f.Fix, Priority: f.Priority, Problem: f.Problem, Basis: f.Basis}
	for _, source := range f.Evidence {
		item.Sources = append(item.Sources, ce.Source{Title: source.Title, URL: source.URL, Excerpt: source.Excerpt, Page: source.Page})
	}
	return item
}
func storeFindings(t model.CorrectionTask, items []ce.Finding) []model.CorrectionFinding {
	result := make([]model.CorrectionFinding, 0, len(items))
	for _, f := range items {
		rec := model.CorrectionFinding{TaskID: t.ID, Line: f.Line, Quote: f.Quote, Fix: f.Fix, Problem: f.Problem, Basis: f.Basis, Priority: f.Priority, Decision: "pending"}
		// RetrievedAt 记录取得本轮模型引用的时间，不表示后端下载过该网页。
		for _, source := range f.Sources {
			rec.Evidence = append(rec.Evidence, model.CorrectionEvidence{Title: source.Title, URL: source.URL, Excerpt: source.Excerpt, Page: source.Page, RetrievedAt: time.Now()})
		}
		result = append(result, rec)
	}
	return result
}

func ready(t model.CorrectionTask) bool { return t.Status == "completed" || t.Status == "partial" }

// Latest 直接查询单篇文章的最新可见任务，无记录时返回空结果。
func (s *Service) Latest(ctx context.Context, uid, pid uint64) (*Detail, error) {
	if pid == 0 {
		return nil, ai.ErrBadRequest
	}
	projects, err := s.access(ctx, uid)
	if err != nil {
		return nil, err
	}
	r := s.repo.Corrections(ctx)
	t, err := r.Latest(uid, pid, projects)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 查询任务后页面可能已重新关联项目，读取当前底稿时沿用详情权限检查。
	p, err := taskArticle(r, t, projects, false)
	if err != nil {
		return nil, err
	}
	d, err := s.buildDetail(ctx, t, p, t.ID)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// 反馈、生成草稿和确认保存共用任务与页面行锁，防止跨版本写回。
func (s *Service) edit(ctx context.Context, uid, id uint64, fn func(*repository.CorrectionRepo, model.CorrectionTask, model.Page) error) error {
	projects, err := s.access(ctx, uid)
	if err != nil {
		return err
	}
	return safe(s.repo.Corrections(ctx).Tx(func(tx *repository.CorrectionRepo) error {
		if err := tx.LockAccount(uid); err != nil {
			return err
		}
		t, e := tx.Task(uid, id, true)
		if e != nil {
			return e
		}
		p, e := taskArticle(tx, t, projects, true)
		if e != nil {
			return e
		}
		latest, e := tx.LatestIDs(uid, []uint64{p.ID}, projects)
		if e != nil {
			return e
		}
		if latest[p.ID] != t.ID || !ready(t) || snapshot.Page(p) != t.BaseRevision {
			return ai.ErrConflict
		}
		return fn(tx, t, p)
	}))
}
func (s *Service) Decide(ctx context.Context, uid, fid uint64, decision string) (Detail, error) {
	if !slices.Contains([]string{"ignored", "accepted", "pending"}, decision) {
		return Detail{}, ai.ErrBadRequest
	}
	if decision == "accepted" {
		decision = "selected"
	}
	task, err := s.repo.Corrections(ctx).FindingTask(uid, fid)
	if err != nil {
		return Detail{}, safe(err)
	}
	err = s.edit(ctx, uid, task, func(tx *repository.CorrectionRepo, t model.CorrectionTask, p model.Page) error {
		return tx.Decide(task, []uint64{fid}, decision)
	})
	if err != nil {
		return Detail{}, err
	}
	return s.Detail(ctx, uid, task)
}

func (s *Service) Draft(ctx context.Context, uid, id uint64, revision string, ids []uint64) (Draft, error) {
	out, err := s.applySelection(ctx, uid, id, revision, ids, false)
	return out.Draft, err
}

// Save 在同一个事务内记录选择并修改文章。
func (s *Service) Save(ctx context.Context, uid, id uint64, revision string, ids []uint64) (SavedArticle, error) {
	return s.applySelection(ctx, uid, id, revision, ids, true)
}

func (s *Service) applySelection(ctx context.Context, uid, id uint64, revision string, ids []uint64, save bool) (SavedArticle, error) {
	var out SavedArticle
	if revision == "" || len(ids) == 0 {
		return out, ai.ErrBadRequest
	}
	err := s.edit(ctx, uid, id, func(tx *repository.CorrectionRepo, t model.CorrectionTask, p model.Page) error {
		if revision != t.BaseRevision {
			return ai.ErrConflict
		}
		if len(ids) > t.FindingCount {
			return ai.ErrBadRequest
		}
		chosen := make(map[uint64]bool, len(ids))
		for _, fid := range ids {
			if fid == 0 || chosen[fid] {
				return ai.ErrBadRequest
			}
			chosen[fid] = true
		}
		_, items, e := tx.Report(id)
		if e != nil {
			return e
		}
		var reset []uint64
		var selected []ce.Finding
		for _, f := range items {
			if chosen[f.ID] {
				if save && f.Decision == "ignored" {
					return &ai.Error{Code: 409, Message: "所选建议已被忽略，请刷新报告后重新选择。"}
				}
				selected = append(selected, readFinding(f))
			} else if f.Decision == "accepted" || f.Decision == "selected" {
				reset = append(reset, f.ID)
			}
		}
		if len(selected) != len(ids) {
			return ai.ErrBadRequest
		}
		doc, e := parse(p.Title, p.Content)
		if e != nil {
			return e
		}
		after, html, e := doc.apply(selected)
		if e != nil {
			return e
		}
		if e = tx.Decide(id, reset, "pending"); e != nil {
			return e
		}
		out.Draft = Draft{PageID: p.ID, BaseRevision: t.BaseRevision, Title: after[0], Content: html}
		if !save {
			return tx.Decide(id, ids, "selected")
		}
		// apply 只替换并转义已定位的纯文本，保留存量标签、属性和媒体，不接收客户端 HTML。
		next := p
		next.Title, next.Content = after[0], html
		if e = page.ValidatePublication(&next); e != nil {
			return e
		}
		saved, e := tx.SaveArticle(next)
		if e != nil {
			return e
		}
		if e = tx.Decide(id, ids, "saved"); e != nil {
			return e
		}
		out.BaseRevision = snapshot.Page(saved)
		out.UpdatedAt = saved.UpdatedAt
		return nil
	})
	if err != nil {
		return SavedArticle{}, err
	}
	return out, nil
}
