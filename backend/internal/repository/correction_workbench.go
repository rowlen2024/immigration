package repository

import (
	"slices"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// ActiveCorrections 从活动任务出发，排除同篇已有后续可见记录的任务。
// 同一篇文章只需核对一次当前可见性。后续记录不限状态，避免旧任务重新出现。
func (r *CorrectionRepo) ActiveCorrections(uid uint64, projects bool) ([]dto.ActiveCorrection, error) {
	pages := r.visiblePages(projects).Where("pages.status='published'").Select("pages.id")
	newer := r.accountTasks(uid, projects).Table("ai_correction_tasks AS newer").Select("1").
		Where("newer.page_id=ai_correction_tasks.page_id AND newer.id>ai_correction_tasks.id")
	items := []dto.ActiveCorrection{}
	err := r.accountTasks(uid, projects).Select("id, page_id, status").
		Where("status IN ('queued','running') AND page_id IN (?)", pages).
		Where("NOT EXISTS (?)", newer).Order("page_id ASC").Scan(&items).Error
	return items, err
}

// WorkbenchCorrections 先按本人和权限选每篇最新任务，再判定状态。今日核查按文章去重。
// 仅对有报告的文章分批比对完整底稿，不将正文、报告或任务历史留在工作台索引中。
func (r *CorrectionRepo) WorkbenchCorrections(uid uint64, projects bool, since time.Time, revision func(model.Page) string) (map[uint64]dto.WorkbenchCorrection, *dto.WorkbenchProgress, error) {
	states := make(map[uint64]dto.WorkbenchCorrection)
	progress := &dto.WorkbenchProgress{Handling: make(map[string]int), ActiveTasks: []dto.ActiveCorrection{}}
	err := r.Tx(func(tx *CorrectionRepo) error {
		latest := tx.visibleTasks(uid, projects).Select(`page_id, MAX(id) AS task_id,
			MAX(CASE WHEN status IN ('completed','partial') AND updated_at >= ? THEN 1 ELSE 0 END) AS today`, since).Group("page_id")
		var rows []struct {
			PageID, TaskID              uint64
			Status, BaseRevision, Stage string
			FindingCount                int
			Today                       int64
		}
		err := tx.visiblePages(projects).Where("pages.status='published'").
			Joins("LEFT JOIN (?) AS latest ON latest.page_id=pages.id", latest).
			Joins("LEFT JOIN ai_correction_tasks AS t ON t.id=latest.task_id").
			Select("pages.id AS page_id, latest.task_id, latest.today, t.status, t.finding_count, t.base_revision, t.stage").
			Order("pages.id ASC").Scan(&rows).Error
		if err != nil {
			return err
		}
		var reports []uint64
		for _, row := range rows {
			if row.FindingCount > 0 {
				reports = append(reports, row.TaskID)
			}
		}
		decisions, err := tx.DecisionCounts(reports)
		if err != nil {
			return err
		}
		var ready []uint64
		bases := make(map[uint64]string)
		for _, row := range rows {
			progress.Today += row.Today
			item := dto.WorkbenchCorrection{ID: row.TaskID, Status: row.Status, Count: row.FindingCount}
			switch row.Status {
			case "":
				item.State = "unchecked"
			case "queued", "running":
				item.State = "active"
				progress.ActiveTasks = append(progress.ActiveTasks, dto.ActiveCorrection{
					ID: row.TaskID, PageID: row.PageID, Status: row.Status,
				})
			case "completed", "partial":
				item.State = row.Status
				item.CorrectionDecisions = decisions[row.TaskID]
				item.HandlingState = item.Handling(item.Status, item.Count)
				progress.Handling[item.HandlingState]++
				if row.Status == "partial" {
					item.Stage = row.Stage
					progress.Partial++
				} else {
					progress.Completed++
				}
				ready = append(ready, row.PageID)
				bases[row.PageID] = row.BaseRevision
			default:
				item.State = "recheck"
				progress.Recheck++
			}
			states[row.PageID] = item
		}
		progress.Active = len(progress.ActiveTasks)
		for ids := range slices.Chunk(ready, 50) {
			var pages []model.Page
			if err := tx.db.Where("id IN ?", ids).Find(&pages).Error; err != nil {
				return err
			}
			for _, p := range pages {
				if revision(p) != bases[p.ID] {
					item := states[p.ID]
					item.Stale = true
					states[p.ID] = item
				}
			}
		}
		return nil
	})
	return states, progress, err
}
