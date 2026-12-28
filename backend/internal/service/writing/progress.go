package writing

import (
	"context"
	"slices"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

// 只恢复已收齐材料并绑定已保存文章的编辑稿复审或优化任务。
func recoverable(t *Task[writingWork]) bool {
	in, f := t.Work.in, t.Flow
	return !t.Saved && time.Now().Before(t.Expires) && in.PageID != 0 && in.BaseRevision != "" &&
		(in.Mode == "review" || in.Mode == "optimize") && len(t.Work.original) == f.Parts &&
		f.State != "cancelled" && f.State != "uploading"
}

// AttachProgress 仅在工作台已核实账号、文章读写和全文审核权限后调用。
// 先复制本人任务指针，再逐一读取，避免持有索引锁等待任务锁。翻页不续期。
func (s *Service) AttachProgress(uid uint64, projects bool, items []dto.WorkbenchArticle) {
	if uid == 0 || len(items) == 0 {
		return
	}
	var tasks []*Task[writingWork]
	s.tasks.mu.Lock()
	for _, t := range s.tasks.tasks {
		if t.owner == uid {
			tasks = append(tasks, t)
		}
	}
	s.tasks.mu.Unlock()

	for _, t := range tasks {
		t.Lock()
		if recoverable(t) && (projects || len(t.Work.in.ProjectIDs) == 0 &&
			(t.Work.feedback == nil || !t.Work.feedback.requiresProjects)) {
			for _, item := range items {
				if item.Review == nil || item.Review.PageID != t.Work.in.PageID || item.Source.BaseRevision != t.Work.in.BaseRevision {
					continue
				}
				f := t.Flow
				p := dto.ReviewProgress{
					TaskID: t.ID, CreatedAt: t.created, ExpiresAt: t.Expires,
					Part: f.Part, Parts: f.Parts, State: f.State, Stage: f.Stage, Approved: f.Approved,
				}
				for _, check := range t.Work.checks {
					if check.Status == "unverified" {
						p.Missing++
					}
				}
				item.Review.Progress = append(item.Review.Progress, p)
				break
			}
		}
		t.Unlock()
	}
	for _, item := range items {
		if item.Review != nil {
			slices.SortFunc(item.Review.Progress, func(a, b dto.ReviewProgress) int {
				return b.CreatedAt.Compare(a.CreatedAt)
			})
		}
	}
}

// ReviewProgress 恢复时重新检查版本、项目、模型设置、技能和依据，失败不延长有效期。
func (s *Service) ReviewProgress(ctx context.Context, uid uint64, id string) (dto.ReviewSnapshot, error) {
	var empty dto.ReviewSnapshot
	t, err := s.tasks.Lock(uid, id)
	if err != nil {
		return empty, err
	}
	defer t.Unlock()
	if !recoverable(t) {
		return empty, ai.ErrNotFound
	}
	w := &t.Work
	if _, err := s.writingRun(ctx, uid, w, t.Flow.Stage); err != nil {
		return empty, err
	}
	if !time.Now().Before(t.Expires) {
		return empty, ai.ErrNotFound
	}
	t.Touch()
	in := w.in
	return dto.ReviewSnapshot{
		Task: writingView(t), Subject: in.Subject, BaseRevision: in.BaseRevision, SEO: in.SEO,
		Blocks: slices.Concat(w.original...), PartCount: in.PartCount,
		PageID: in.PageID, Reader: in.Reader, References: in.References,
		Brief: in.Brief, ProjectIDs: slices.Clone(in.ProjectIDs),
	}, nil
}
