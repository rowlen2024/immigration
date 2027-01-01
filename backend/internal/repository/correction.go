package repository

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

var ErrCorrectionConflict = errors.New("纠错任务已更新")

type CorrectionRepo struct{ db *gorm.DB }

// Corrections 不向 SQL 日志输出文章、引用正文或加密前后的材料。
func (r *Repository) Corrections(ctx context.Context) *CorrectionRepo {
	return &CorrectionRepo{r.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Discard})}
}
func (r *CorrectionRepo) Tx(fn func(*CorrectionRepo) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error { return fn(&CorrectionRepo{tx}) })
}
func (r *CorrectionRepo) LockAccount(uid uint64) error {
	var u model.User
	return r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id=? AND status=1", uid).Take(&u).Error
}
func (r *CorrectionRepo) Rows(uid uint64, request string) ([]model.CorrectionTask, error) {
	var out []model.CorrectionTask
	err := r.db.Omit("checkpoint").Where("user_id=? AND request_id=?", uid, request).Order("id ASC").Find(&out).Error
	return out, err
}
func (r *CorrectionRepo) Enqueue(tasks []model.CorrectionTask) error {
	return r.db.Create(&tasks).Error
}
func (r *CorrectionRepo) ModelSettings() (model.AISettings, error) {
	// 入队与切换连接串行，避免旧连接的任务在清理后才入队。
	return (&AIRepo{db: r.db}).Settings(true)
}

// LockSkill 在模型设置锁之后读取本次纠错绑定的技能。正式任务不读取团队草稿。
func (r *CorrectionRepo) LockSkill(key string, trial bool) (model.AISkill, error) {
	var row model.AISkill
	q := r.db.Clauses(clause.Locking{Strength: "UPDATE"})
	if !trial {
		q = q.Select("active_version")
	}
	err := q.Where("skill_key=?", key).Take(&row).Error
	return row, err
}

func (r *CorrectionRepo) Active(uid uint64, ids []uint64) (int64, error) {
	q := r.db.Model(&model.CorrectionTask{}).Where("user_id=? AND status IN ('queued','running')", uid)
	if len(ids) > 0 {
		q = q.Where("page_id IN ?", ids)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}
func (r *CorrectionRepo) Page(id uint64, lock bool) (model.Page, bool, error) {
	var p model.Page
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.First(&p, id).Error; err != nil {
		return p, false, err
	}
	var n int64
	err := r.db.Table("project_news").Where("page_id=?", id).Count(&n).Error
	return p, n > 0 || p.ProjectID != nil && *p.ProjectID != 0, err
}
func (r *CorrectionRepo) Task(uid, id uint64, lock bool) (model.CorrectionTask, error) {
	var t model.CorrectionTask
	q := r.db.Omit("checkpoint").Where("user_id=? AND id=?", uid, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&t).Error
	return t, err
}

type CorrectionFilter struct {
	UserID, PageID uint64
	Projects       bool
	Status         string
	IDs            []uint64
	Page, Size     int
}
type CorrectionRows struct {
	Decisions            map[uint64]dto.CorrectionDecisions
	Tasks                []model.CorrectionTask
	Pages                map[uint64]model.Page
	Total, Active, Today int64
}

func (r *CorrectionRepo) visiblePages(projects bool) *gorm.DB {
	pages := r.db.Model(&model.Page{}).
		Where("BINARY pages.page_type IN ('news','default') AND BINARY TRIM(BOTH '/' FROM TRIM(pages.slug)) <> 'about'")
	if !projects {
		pages = pages.Where("(pages.project_id IS NULL OR pages.project_id=0) AND NOT EXISTS(SELECT 1 FROM project_news n WHERE n.page_id=pages.id)")
	}
	return pages
}

// accountTasks 限定本人和发起时的项目权限，文章当前关联由 visiblePages 核对。
func (r *CorrectionRepo) accountTasks(uid uint64, projects bool) *gorm.DB {
	q := r.db.Model(&model.CorrectionTask{}).Where("user_id=?", uid)
	if !projects {
		q = q.Where("requires_projects=0")
	}
	return q
}

func (r *CorrectionRepo) visibleTasks(uid uint64, projects bool) *gorm.DB {
	return r.accountTasks(uid, projects).Where("page_id IN (?)", r.visiblePages(projects).Select("pages.id"))
}

// Latest 按编号取该文章最新的可见任务，保留排队、失败和取消等状态。
func (r *CorrectionRepo) Latest(uid, pid uint64, projects bool) (model.CorrectionTask, error) {
	var task model.CorrectionTask
	err := r.visibleTasks(uid, projects).Where("page_id=?", pid).
		Omit("checkpoint").Order("id DESC").Take(&task).Error
	return task, err
}

// LatestIDs 在可见范围内按文章查询，不读取报告、正文或运行断点。
func (r *CorrectionRepo) LatestIDs(uid uint64, ids []uint64, projects bool) (map[uint64]uint64, error) {
	var rows []struct{ PageID, ID uint64 }
	err := r.visibleTasks(uid, projects).Select("page_id, MAX(id) AS id").
		Where("page_id IN ?", ids).Group("page_id").Scan(&rows).Error
	out := make(map[uint64]uint64, len(rows))
	for _, row := range rows {
		out[row.PageID] = row.ID
	}
	return out, err
}

// DecisionCounts 只查询已通过权限检查的任务，分批汇总，不加载正文和引文。
func (r *CorrectionRepo) DecisionCounts(ids []uint64) (map[uint64]dto.CorrectionDecisions, error) {
	out := make(map[uint64]dto.CorrectionDecisions)
	for chunk := range slices.Chunk(ids, 500) {
		var rows []struct {
			TaskID uint64
			dto.CorrectionDecisions
		}
		err := r.db.Model(&model.CorrectionFinding{}).
			Select("task_id, SUM(decision='saved') AS saved_count, SUM(decision='ignored') AS ignored_count, SUM(decision='accepted') AS legacy_count").
			Where("task_id IN ?", chunk).Group("task_id").Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.TaskID] = row.CorrectionDecisions
		}
	}
	return out, nil
}

// List 权限过滤、按文章取最新记录、分页和今日统计使用同一账号范围。
func (r *CorrectionRepo) List(f CorrectionFilter, since time.Time) (CorrectionRows, error) {
	rows := CorrectionRows{Pages: make(map[uint64]model.Page)}
	// 每次重新构造查询，避免筛选条件影响全局统计。
	scope := func() *gorm.DB { return r.visibleTasks(f.UserID, f.Projects) }
	if err := scope().Where("status IN ('queued','running')").Count(&rows.Active).Error; err != nil {
		return rows, err
	}
	if err := scope().Where("status IN ('completed','partial') AND updated_at>=?", since).Count(&rows.Today).Error; err != nil {
		return rows, err
	}
	q := scope()
	if f.PageID != 0 {
		q = q.Where("page_id=?", f.PageID)
	}
	if f.Status != "" {
		q = q.Where("status=?", f.Status)
	}
	if len(f.IDs) > 0 {
		sub := scope().Select("MAX(id)").Where("page_id IN ?", f.IDs).Group("page_id")
		q = q.Where("id IN (?)", sub)
	}
	if err := q.Count(&rows.Total).Error; err != nil {
		return rows, err
	}
	if err := q.Omit("checkpoint").Order("id DESC").Offset((f.Page - 1) * f.Size).Limit(f.Size).Find(&rows.Tasks).Error; err != nil {
		return rows, err
	}
	ids := make([]uint64, 0, len(rows.Tasks))
	var reports []uint64
	for _, t := range rows.Tasks {
		ids = append(ids, t.PageID)
		if t.FindingCount > 0 {
			reports = append(reports, t.ID)
		}
	}
	decisions, err := r.DecisionCounts(reports)
	if err != nil {
		return rows, err
	}
	rows.Decisions = decisions
	if len(ids) > 0 {
		var pages []model.Page
		if err := r.db.Where("id IN ?", ids).Find(&pages).Error; err != nil {
			return rows, err
		}
		for _, p := range pages {
			rows.Pages[p.ID] = p
		}
	}
	return rows, nil
}

func (r *CorrectionRepo) Report(id uint64) (model.CorrectionReport, []model.CorrectionFinding, error) {
	var report model.CorrectionReport
	if err := r.db.Where("task_id=?", id).Take(&report).Error; err != nil {
		return report, nil, err
	}
	var changes []model.CorrectionFinding
	err := r.db.Where("task_id=?", id).Preload("Evidence", func(q *gorm.DB) *gorm.DB { return q.Order("id") }).Order("id").Find(&changes).Error
	return report, changes, err
}

func (r *CorrectionRepo) FindingTask(uid, fid uint64) (uint64, error) {
	var row model.CorrectionFinding
	err := r.db.Select("task_id").Where("id=? AND task_id IN (?)", fid, r.db.Model(&model.CorrectionTask{}).Select("id").Where("user_id=?", uid)).Take(&row).Error
	return row.TaskID, err
}
func (r *CorrectionRepo) Decide(task uint64, ids []uint64, decision string) error {
	if len(ids) == 0 {
		return nil
	}
	return r.db.Model(&model.CorrectionFinding{}).Where("task_id=? AND id IN ?", task, ids).Updates(map[string]any{"decision": decision, "decided_at": time.Now()}).Error
}

// SaveArticle 只更新已锁定文章的标题和正文。重读数据库实际写入的时间精度，用于生成下一次编辑的底稿版本。
func (r *CorrectionRepo) SaveArticle(prior, next model.Page) (model.Page, error) {
	var saved model.Page
	if err := changed(r.db.Model(&next).Select("Title", "Content", "UpdatedAt").Updates(&next)); err != nil {
		return saved, err
	}
	if err := r.db.First(&saved, prior.ID).Error; err != nil {
		return saved, err
	}
	return saved, updatePagePolicyRefs(r.db, prior, saved)
}

func changed(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrCorrectionConflict
	}
	return nil
}
func (r *CorrectionRepo) Cancel(uid, id uint64) error {
	return changed(r.db.Model(&model.CorrectionTask{}).Where("id=? AND user_id=? AND status IN ('queued','running')", id, uid).
		Updates(map[string]any{"status": "cancelled", "stage": "已取消", "checkpoint": nil, "owner": "", "lease_until": 0}))
}
func (r *CorrectionRepo) Claim(owner string, now time.Time, lease time.Duration) (model.CorrectionTask, error) {
	var t model.CorrectionTask
	err := r.Tx(func(tx *CorrectionRepo) error {
		q := tx.db.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status='queued' OR (status='running' AND lease_until<?)", now.Unix()).Order("id").Limit(1).Find(&t)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		t.Owner = owner
		t.Status = "running"
		t.Stage = "核对底稿"
		t.Attempts++
		t.LeaseUntil = now.Add(lease).Unix()
		return changed(tx.db.Model(&t).Select("Owner", "Status", "Stage", "Attempts", "LeaseUntil", "UpdatedAt").Updates(&t))
	})
	return t, err
}
func (r *CorrectionRepo) owned(t model.CorrectionTask) *gorm.DB {
	return r.db.Model(&model.CorrectionTask{}).Where("id=? AND owner=? AND status='running' AND lease_until>=?", t.ID, t.Owner, time.Now().Unix())
}
func (r *CorrectionRepo) Renew(t model.CorrectionTask, until time.Time) error {
	return changed(r.owned(t).Update("lease_until", until.Unix()))
}
func (r *CorrectionRepo) Reserve(t model.CorrectionTask, budget int, stage string) error {
	return changed(r.owned(t).Where("calls<?", budget).Updates(map[string]any{"calls": gorm.Expr("calls+1"), "stage": stage}))
}
func (r *CorrectionRepo) Checkpoint(t model.CorrectionTask, data []byte, tokens int, stage string) error {
	return changed(r.owned(t).Updates(map[string]any{"checkpoint": data, "tokens": gorm.Expr("tokens+?", tokens), "stage": stage}))
}
func (r *CorrectionRepo) Finish(t model.CorrectionTask, status, stage, msg string, body []byte, items []model.CorrectionFinding) error {
	return r.Tx(func(tx *CorrectionRepo) error {
		err := changed(tx.owned(t).Updates(map[string]any{"status": status, "stage": stage, "error": msg, "lease_until": 0, "owner": "", "checkpoint": nil, "finding_count": len(items)}))
		if err != nil || body == nil {
			return err
		}
		if err = tx.db.Create(&model.CorrectionReport{TaskID: t.ID, Body: body}).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		return tx.db.Create(&items).Error
	})
}
