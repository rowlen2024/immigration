//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策纠错技能测试的选稿、授权与请求内版本绑定
//
//  Date: 2026-12-30
//  Author: mixlinker

package correction

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/ai/skills"
	"mygo-immigration/backend/internal/service/snapshot"
)

// TrialRequest 只接受一个底稿引用，不接受外部文章、引文或改句。
type TrialRequest struct {
	// Request 是本次主动提交的请求号。
	Request string `json:"client_request_id"`
	// ActiveVersion 是确认时看到的生效版本。
	ActiveVersion uint64 `json:"active_version"`
	// DraftRevision 是提交时看到的草稿修订。
	DraftRevision uint64 `json:"draft_revision"`
	// Mode 取 draft 或 both。
	Mode string `json:"mode"`
	// PageID 仅在选用当前稿时传入。
	PageID *uint64 `json:"page_id,omitempty"`
	// BaseRevision 是当前稿的完整页面摘要。
	BaseRevision *string `json:"base_revision,omitempty"`
	// TaskID 仅在选用历史原稿时传入。
	TaskID *uint64 `json:"task_id,omitempty"`
}

// TrialSummary 标识本次测试使用的底稿与版本。
type TrialSummary struct {
	// PageID 是底稿所属文章。
	PageID uint64 `json:"page_id"`
	// TaskID 是历史报告编号，当前稿省略。
	TaskID uint64 `json:"task_id,omitempty"`
	// BaseRevision 是该轮实际使用的底稿版本。
	BaseRevision string `json:"base_revision"`
	// Mode 表示新执行一侧或两侧。
	Mode string `json:"mode"`
	// Status 表示测试是否已结束。
	Status string `json:"status"`
	// ActiveVersion 是提交时绑定的生效版。
	ActiveVersion uint64 `json:"active_version"`
	// DraftRevision 是提交时绑定的草稿。
	DraftRevision uint64 `json:"draft_revision"`
	// Model 是本次审核使用的模型。
	Model string `json:"model"`
	// CheckDate 是当前稿或历史原稿的核查日期。
	CheckDate string `json:"check_date"`
}

// TrialResult 区分每侧预占预算、实际登记用量与可展示的结果。
type TrialResult struct {
	// Status 使用正式纠错的状态词汇。
	Status string `json:"status"`
	// Message 表示进度或具体失败原因。
	Message string `json:"message"`
	// Calls 为已预占的任务预算。
	Calls int `json:"calls"`
	// Charged 为登记到账号的日额度次数。
	Charged int `json:"charged"`
	// Tokens 为已取得的上游用量。
	Tokens int `json:"tokens"`
	// Result 仅包含最终建议、核查限制及允许展示的终审候选。
	Result *ce.Result `json:"result,omitempty"`
}

// TrialDetail 随当前请求返回进度，脱敏原文只在首条消息发送。
type TrialDetail struct {
	// TrialSummary 标识这次提交的规则和材料。
	TrialSummary
	// Lines 是两侧共用的脱敏原文。
	Lines []string `json:"lines,omitempty"`
	// Active 只存在于两版对比中。
	Active *TrialResult `json:"active,omitempty"`
	// Draft 为草稿侧结果或状态。
	Draft *TrialResult `json:"draft"`
}

// skillTest 仅在本次请求中持有测试材料与身份，不保留加密凭据。
type skillTest struct {
	// TrialDetail 含两侧的即时进度和已完成结果。
	TrialDetail
	// userID 是有权核查该稿的发起人。
	userID uint64
	// requiresProjects 保存选择时的项目授权要求。
	requiresProjects bool
	// connection 绑定当时的渠道、模型和凭据标识。
	connection [32]byte
	// draftRules 是提交时团队草稿的完整副本。
	draftRules string
}

// TrialArticles 仅允许同时具备纠错和技能权限的人选择文章。
func (s *Service) TrialArticles(ctx context.Context, uid, id uint64, title string, page, size int) ([]repository.TrialArticle, int64, error) {
	projects, err := s.allowed(ctx, uid, true)
	if err != nil {
		return nil, 0, err
	}
	return s.repo.Corrections(ctx).TrialArticles(projects, id, title, page, size)
}

// TrialRevision 选用当前稿后才读取完整页面计算底稿版本。
func (s *Service) TrialRevision(ctx context.Context, uid, id uint64) (string, error) {
	projects, err := s.allowed(ctx, uid, true)
	if err != nil {
		return "", err
	}
	p, _, err := article(s.repo.Corrections(ctx), id, projects, false)
	if err != nil {
		return "", err
	}
	return snapshot.Page(p), nil
}

// trialSource 复查发起时和当前访问范围，历史稿只认原任务的所属文章。
func trialSource(r *repository.CorrectionRepo, t *skillTest, projects, lock bool) (model.Page, model.CorrectionTask, bool, error) {
	var task model.CorrectionTask
	var p model.Page
	if t.requiresProjects && !projects {
		return p, task, false, forbidden
	}
	pid := t.PageID
	if t.TaskID != 0 {
		var err error
		task, err = r.Task(t.userID, t.TaskID, false)
		if err != nil {
			return p, task, false, safe(err)
		}
		if task.RequiresProjects && !projects {
			return p, task, false, forbidden
		}
		if !ready(task) || pid != 0 && task.PageID != pid {
			return p, task, false, ai.ErrConflict
		}
		pid = task.PageID
	}
	p, linked, err := article(r, pid, projects, lock)
	return p, task, linked, err
}

// errTrialRevision 让客户端只需重新选稿，避免丢失本地技能编辑。
var errTrialRevision = &ai.Error{
	Code:    409,
	Message: "底稿已更新，请重新选择当前已保存稿。",
}

// TestSkill 测试当前稿或本人原报告。重复请求只在本次执行期间被拦截，连接断开后不再恢复。
func (s *Service) TestSkill(ctx context.Context, uid uint64, in TrialRequest, send func(TrialDetail) error) error {
	// 当前稿必须带页面版本，历史稿只接受原报告编号。
	current := in.PageID != nil && *in.PageID != 0 && in.BaseRevision != nil && *in.BaseRevision != "" && in.TaskID == nil
	history := in.TaskID != nil && *in.TaskID != 0 && in.PageID == nil && in.BaseRevision == nil
	if len(in.Request) != 36 || uuid.Validate(in.Request) != nil || in.Request == uuid.Nil.String() ||
		(in.Mode != "draft" && in.Mode != "both") || in.ActiveVersion == 0 || (!current && !history) {
		return ai.ErrBadRequest
	}
	projects, err := s.allowed(ctx, uid, true)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("%d/%s", uid, in.Request)
	if _, loaded := s.testing.LoadOrStore(key, struct{}{}); loaded {
		return &ai.Error{
			Code:    409,
			Message: "本次技能测试正在进行中，请勿重复提交。",
		}
	}
	defer s.testing.Delete(key)

	t := &skillTest{
		userID: uid,
		TrialDetail: TrialDetail{
			TrialSummary: TrialSummary{
				Mode:          in.Mode,
				Status:        "running",
				ActiveVersion: in.ActiveVersion,
				DraftRevision: in.DraftRevision,
			},
			Draft: &TrialResult{
				Status: "queued",
			},
		},
	}
	if in.Mode == "both" {
		t.Active = &TrialResult{
			Status: "queued",
		}
	}
	if history {
		t.TaskID = *in.TaskID
	} else {
		t.PageID = *in.PageID
	}

	var p model.Page
	var task model.CorrectionTask
	// 取稿和绑定规则在同一事务内完成。联网和模型调用不占用数据库锁。
	err = s.repo.Corrections(ctx).Tx(func(tx *repository.CorrectionRepo) error {
		m, err := tx.ModelSettings()
		if err != nil {
			return err
		}
		if !m.Enabled || len(m.TokenCipher) == 0 || !ai.ValidTimeout(m.TimeoutSeconds) {
			return ai.ErrDisabled
		}
		row, err := tx.LockSkill(skills.Correction, true)
		if err != nil {
			return err
		}
		if row.ActiveVersion != in.ActiveVersion || row.DraftRevision != in.DraftRevision || row.BaseVersion != row.ActiveVersion || row.Draft == nil {
			return ai.ErrConflict
		}
		if row.Draft.Markdown == "" || ai.ValidateRules(*row.Draft) != nil {
			return ai.ErrCorrectionSkill
		}
		t.Model, t.connection, t.draftRules = m.Model, ai.ConnectionIdentity(m), row.Draft.Markdown
		p, task, t.requiresProjects, err = trialSource(tx, t, projects, true)
		if err != nil {
			return err
		}
		t.PageID = p.ID
		if history {
			t.BaseRevision = task.BaseRevision
			t.CheckDate = task.CreatedAt.In(zone).Format(time.DateOnly)
		} else {
			t.BaseRevision = snapshot.Page(p)
			if t.BaseRevision != *in.BaseRevision {
				return errTrialRevision
			}
			t.CheckDate = time.Now().In(zone).Format(time.DateOnly)
		}
		return nil
	})
	if err != nil {
		return safe(err)
	}
	return s.runSkillTest(ctx, t, p, task, send)
}
