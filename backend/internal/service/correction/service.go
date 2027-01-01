package correction

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
)

type Models interface {
	ActiveUser(context.Context, uint64) bool
	CorrectionCall(context.Context, uint64, string, string, func() error, func() error) ([]byte, int, error)
}
type Service struct {
	repo        *repository.Repository
	models      Models
	permissions func(uint64) ([]string, error)
	vault       aigateway.Vault
	wake        chan struct{}
	// testing 仅记录正在执行的账号和请求号，禁止重发造成并发重复计费。
	testing sync.Map
}

func New(repo *repository.Repository, models Models, permissions func(uint64) ([]string, error)) *Service {
	return &Service{
		repo:        repo,
		models:      models,
		permissions: permissions,
		vault: aigateway.Vault{
			Directory: "ai-secrets",
		},
		wake: make(chan struct{}, 2),
	}
}

var (
	forbidden = &ai.Error{Code: 403, Message: "当前账号无权查看或操作此文章的政策纠错。"}
	notFound  = &ai.Error{Code: 404, Message: "未找到文章或纠错任务。"}
	running   = &ai.Error{Code: 409, Message: "文章已有排队或运行中的纠错任务，请查看进度。"}
)

func safe(err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return notFound
	case errors.Is(err, repository.ErrCorrectionConflict):
		return ai.ErrConflict
	default:
		return err
	}
}
func (s *Service) access(ctx context.Context, uid uint64) (bool, error) {
	return s.allowed(ctx, uid, false)
}

// allowed 复查有效账号和角色，只有技能测试额外要求管理权限。
func (s *Service) allowed(ctx context.Context, uid uint64, trial bool) (bool, error) {
	if uid == 0 || !s.models.ActiveUser(ctx, uid) {
		return false, forbidden
	}
	codes, err := s.permissions(uid)
	if err != nil {
		return false, err
	}
	if trial && !slices.Contains(codes, "ai:skills") {
		return false, forbidden
	}
	for _, code := range []string{"ai:seo", "ai:body", "pages:read", "pages:write"} {
		if !slices.Contains(codes, code) {
			return false, forbidden
		}
	}
	return slices.Contains(codes, "projects:read"), nil
}
func article(repo *repository.CorrectionRepo, id uint64, project, lock bool) (model.Page, bool, error) {
	p, linked, err := repo.Page(id, lock)
	if err != nil {
		return p, false, safe(err)
	}
	if linked && !project {
		return p, false, forbidden
	}
	if !eligible(p) {
		return p, false, notFound
	}
	return p, linked, nil
}

// 历史报告含发起时的原稿，不能仅根据现在的关联判断其读取权限。
func taskArticle(repo *repository.CorrectionRepo, t model.CorrectionTask, project, lock bool) (model.Page, error) {
	if t.RequiresProjects && !project {
		return model.Page{}, forbidden
	}
	p, _, err := article(repo, t.PageID, project, lock)
	return p, err
}
func unique(ids []uint64, maxCount int) bool {
	if len(ids) == 0 || len(ids) > maxCount {
		return false
	}
	for i, id := range ids {
		if id == 0 || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

// Start 在账号锁内核对用户看到的最新任务。零表示尚未检查，旧客户端未传时沿用原行为。
func (s *Service) Start(ctx context.Context, uid uint64, ids []uint64, request, revision string, expected []uint64) ([]Task, error) {
	if !unique(ids, 20) || expected != nil && len(expected) != len(ids) || len(request) != 36 || uuid.Validate(request) != nil || request == uuid.Nil.String() || len(revision) > 64 {
		return nil, ai.ErrBadRequest
	}
	project, err := s.access(ctx, uid)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", snapshot.Digest([]any{ids, revision}))
	if expected != nil {
		hash = fmt.Sprintf("%x", snapshot.Digest([]any{ids, revision, expected}))
	}
	var out []Task
	err = s.repo.Corrections(ctx).Tx(func(tx *repository.CorrectionRepo) error {
		if e := tx.LockAccount(uid); e != nil {
			return e
		}
		prev, e := tx.Rows(uid, request)
		if e != nil {
			return e
		}
		if len(prev) > 0 {
			if len(prev) != len(ids) || prev[0].RequestHash != hash {
				return ai.ErrConflict
			}
			var reports []uint64
			for _, t := range prev {
				if t.FindingCount > 0 {
					reports = append(reports, t.ID)
				}
			}
			counts, e := tx.DecisionCounts(reports)
			if e != nil {
				return e
			}
			for _, t := range prev {
				p, e := taskArticle(tx, t, project, false)
				if e != nil {
					return e
				}
				out = append(out, taskSummary(t, p, counts[t.ID]))
			}
			return nil
		}
		// 同一请求号重发已在上面返回，新的请求不得越过另一窗口提交的任务。
		if expected != nil {
			latest, err := tx.LatestIDs(uid, ids, project)
			if err != nil {
				return err
			}
			for i, id := range ids {
				if latest[id] != expected[i] {
					return &ai.Error{Code: 409, Message: "已有更新的纠错记录，请先查看最新任务。"}
				}
			}
		}
		settings, e := tx.ModelSettings()
		if e != nil {
			return e
		}
		if !settings.Enabled || len(settings.TokenCipher) == 0 || !ai.ValidTimeout(settings.TimeoutSeconds) {
			return ai.ErrDisabled
		}
		skill, e := tx.LockSkill(skills.Correction, false)
		if e != nil || skill.ActiveVersion == 0 {
			return ai.ErrCorrectionSkill
		}
		n, e := tx.Active(uid, nil)
		if e != nil {
			return e
		}
		if n+int64(len(ids)) > 40 {
			return &ai.Error{Code: 429, Message: "队列中最多保留 40 篇，请稍后再提交。"}
		}
		busy, e := tx.Active(uid, ids)
		if e != nil {
			return e
		}
		if busy != 0 {
			return running
		}
		inserts := make([]model.CorrectionTask, len(ids))
		pages := make([]model.Page, len(ids))
		for i, id := range ids {
			p, linked, e := article(tx, id, project, false)
			if e != nil {
				return e
			}
			base := snapshot.Page(p)
			if revision != "" && revision != base {
				return ai.ErrConflict
			}
			if _, e = parse(p.Title, p.Content); e != nil {
				return e
			}
			pages[i] = p
			inserts[i] = model.CorrectionTask{
				CorrectionSkillVersion: &skill.ActiveVersion,
				UserID:                 uid,
				PageID:                 id,
				RequestID:              request,
				RequestHash:            hash,
				BaseRevision:           base,
				RequiresProjects:       linked,
				Title:                  p.Title,
				Status:                 "queued",
				Stage:                  "排队等待政策核查",
			}
		}
		if e := tx.Enqueue(inserts); e != nil {
			return e
		}
		for i, t := range inserts {
			out = append(out, summary(t, pages[i]))
		}
		return nil
	})
	if err == nil {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return out, safe(err)
}

func todayStart() time.Time {
	now := time.Now().In(zone)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
}

// ActiveTasks 与站内检查使用相同权限范围，轮询时无需重新读取底稿和 SEO。
func (s *Service) ActiveTasks(ctx context.Context, uid uint64) ([]dto.ActiveCorrection, error) {
	projects, err := s.access(ctx, uid)
	if err != nil {
		return nil, err
	}
	return s.repo.Corrections(ctx).ActiveCorrections(uid, projects)
}

// Workbench 仅为有纠错权限的本人计算已发布文章的状态，和编辑器复用同一底稿版本。
func (s *Service) Workbench(ctx context.Context, uid uint64) (map[uint64]dto.WorkbenchCorrection, *dto.WorkbenchProgress, error) {
	projects, err := s.access(ctx, uid)
	if err != nil {
		return nil, nil, err
	}
	return s.repo.Corrections(ctx).WorkbenchCorrections(uid, projects, todayStart(), snapshot.Page)
}

func (s *Service) List(ctx context.Context, f repository.CorrectionFilter) (List, error) {
	var out List
	if f.Page < 1 || f.Page > 1000000 || f.Size < 1 || f.Size > 100 || f.IDs != nil && !unique(f.IDs, 100) ||
		!slices.Contains([]string{"", "queued", "running", "completed", "partial", "failed", "cancelled", "expired"}, f.Status) {
		return out, ai.ErrBadRequest
	}
	project, err := s.access(ctx, f.UserID)
	if err != nil {
		return out, err
	}
	f.Projects = project
	rows, err := s.repo.Corrections(ctx).List(f, todayStart())
	if err != nil {
		return out, err
	}
	out = List{Items: []Task{}, Total: rows.Total, Today: rows.Today, Active: rows.Active}
	if f.PageID != 0 {
		latest, err := s.repo.Corrections(ctx).LatestIDs(f.UserID, []uint64{f.PageID}, project)
		if err != nil {
			return List{}, err
		}
		out.LatestID = latest[f.PageID]
	}
	for _, t := range rows.Tasks {
		if p, ok := rows.Pages[t.PageID]; ok {
			out.Items = append(out.Items, taskSummary(t, p, rows.Decisions[t.ID]))
		}
	}
	return out, nil
}

func (s *Service) load(ctx context.Context, uid, id uint64) (model.CorrectionTask, model.Page, bool, error) {
	var t model.CorrectionTask
	var p model.Page
	project, err := s.access(ctx, uid)
	if err != nil {
		return t, p, false, err
	}
	r := s.repo.Corrections(ctx)
	t, err = r.Task(uid, id, false)
	if err != nil {
		return t, p, false, safe(err)
	}
	p, err = taskArticle(r, t, project, false)
	return t, p, project, err
}

// Page 兼容旧编辑器取稿。历史报告仍可查看，但不能再据此领取当前底稿。
func (s *Service) Page(ctx context.Context, uid, id uint64) (dto.AdminPage, error) {
	t, p, projects, err := s.load(ctx, uid, id)
	if err != nil {
		return dto.AdminPage{}, err
	}
	latest, err := s.repo.Corrections(ctx).LatestIDs(uid, []uint64{p.ID}, projects)
	if err != nil {
		return dto.AdminPage{}, err
	}
	if latest[p.ID] != t.ID || snapshot.Page(p) != t.BaseRevision {
		return dto.AdminPage{}, ai.ErrConflict
	}
	return page.AdminPageItem(p), nil
}

func (s *Service) Cancel(ctx context.Context, uid, id uint64) (Task, error) {
	t, p, _, err := s.load(ctx, uid, id)
	if err != nil {
		return Task{}, err
	}
	if t.Status != "cancelled" {
		r := s.repo.Corrections(ctx)
		if err = r.Cancel(uid, id); err != nil && !errors.Is(err, repository.ErrCorrectionConflict) {
			return Task{}, safe(err)
		}
		t, err = r.Task(uid, id, false)
		if err == nil && t.Status != "cancelled" {
			return Task{}, ai.ErrConflict
		}
	}
	return summary(t, p), safe(err)
}
func (s *Service) Retry(ctx context.Context, uid, id uint64) (Task, error) {
	t, _, _, err := s.load(ctx, uid, id)
	if err != nil {
		return Task{}, err
	}
	if !slices.Contains([]string{"failed", "cancelled", "partial"}, t.Status) {
		return Task{}, ai.ErrConflict
	}
	rows, err := s.Start(ctx, uid, []uint64{t.PageID}, uuid.NewString(), t.BaseRevision, []uint64{t.ID})
	if err != nil {
		return Task{}, err
	}
	return rows[0], nil
}
