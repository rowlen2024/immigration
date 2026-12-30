//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  独立库核对技能版本绑定、技能测试计量、历史复用、撤权及正式队列隔离
//
//  Date: 2026-12-30
//  Author: mixlinker

package correction

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/servicetest"
)

// trialChannel 复用正式模拟响应并记录实际送出的规则和内容。
type trialChannel struct {
	// fakeChannel 提供与正式网关相同的额度回调顺序。
	fakeChannel
	// systems 记录各侧实际执行的文档。
	systems []string
	// inputs 记录每次提交给模型的脱敏材料。
	inputs []string
	// sent 在模拟返回之前触发改稿或取消。
	sent func()
}

// CorrectionCall 在计量后模拟外发与迟到响应。
func (m *trialChannel) CorrectionCall(ctx context.Context, uid uint64, system, user string, web bool, reserve, charged func() error) ([]byte, int, error) {
	raw, n, err := m.fakeChannel.CorrectionCall(ctx, uid, system, user, web, reserve, charged)
	if err == nil {
		m.systems = append(m.systems, system)
		m.inputs = append(m.inputs, user)
		m.sent()
	}
	return raw, n, err
}

// TestCorrectionTrialsMySQL 验证两个底稿来源、请求内去重、侧间隔离和授权失效。
func TestCorrectionTrialsMySQL(t *testing.T) {
	ctx := t.Context()
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	// must 让测试装配或存储操作失败时立即终止。
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	repo := repository.New(tx)
	r := repo.Corrections(ctx)
	codes := []string{"pages:read", "pages:write", "ai:seo", "ai:body", "ai:skills"}
	c := &trialChannel{
		fakeChannel: fakeChannel{
			authorized: true,
		},
		sent: func() {},
	}
	s := New(repo, c, func(uint64) ([]string, error) { return codes, nil })
	s.vault.Directory = t.TempDir()
	_, err := s.vault.Seal("test", "test", true)
	must(err)
	u := model.User{
		Username: uuid.NewString(),
		Role:     "admin",
		Status:   1,
	}
	must(tx.Create(&u).Error)
	uid := u.ID
	must(tx.Exec("UPDATE ai_model_settings SET enabled=1, model='模拟渠道', timeout_seconds=120,token_cipher='test' WHERE id=1").Error)
	p := model.Page{
		Title:    "技能测试未发布稿",
		PageType: "news",
		Slug:     uuid.NewString(),
		Status:   "draft",
		Content:  `<p>当前<a href="/about">正文</a>资料。</p><p>电话：13812345678</p>`,
	}
	must(tx.Create(&p).Error)
	opts, total, err := s.TrialArticles(ctx, uid, p.ID, "", 1, 20)
	must(err)
	if total != 1 || opts[0].Title != p.Title || opts[0].Status != "draft" {
		t.Fatal(opts)
	}
	opts, total, err = s.TrialArticles(ctx, uid, 0, p.Title, 2, 1)
	must(err)
	if total != 1 || len(opts) != 0 {
		t.Fatal("标题分页有误")
	}
	rev, err := s.TrialRevision(ctx, uid, p.ID)
	must(err)
	formalID := uuid.NewString()
	formal, err := s.Start(ctx, uid, []uint64{p.ID}, formalID, rev, nil)
	must(err)
	if formal[0].CorrectionSkillVersion == nil || *formal[0].CorrectionSkillVersion != 1 {
		t.Fatal("正式任务未绑定首版")
	}
	job, err := r.Claim("first", time.Now(), lease)
	must(err)
	req := TrialRequest{
		Request:       uuid.NewString(),
		Mode:          "both",
		PageID:        &p.ID,
		BaseRevision:  &rev,
		ActiveVersion: 1,
		DraftRevision: 1,
	}
	// run 按浏览器接收事件的方式合并首帧原文与两侧进度，保留每侧已经收到的结果。
	run := func(ctx context.Context, uid uint64, req TrialRequest) (TrialDetail, error) {
		t.Helper()
		var out TrialDetail
		err := s.TestSkill(ctx, uid, req, func(frame TrialDetail) error {
			body, err := json.Marshal(frame)
			if err != nil {
				return err
			}
			if len(out.Lines) > 0 && len(frame.Lines) > 0 {
				t.Fatal("重复发送底稿")
			}
			return json.Unmarshal(body, &out)
		})
		return out, err
	}
	// 首次外发时改动生效版和团队草稿，已提交的两侧和正式任务仍使用原版本。
	c.sent = func() {
		if c.calls != 1 {
			return
		}
		if _, e := run(ctx, uid, req); e == nil || !strings.Contains(e.Error(), "重复提交") {
			t.Fatal("并发重复请求未拦截", e)
		}
		must(tx.Exec("INSERT INTO ai_skill_versions(skill_key,version,rules,note,dependencies,suite_version) VALUES('policy-correction',2,JSON_OBJECT('markdown','第二次生效规则'),'更新',JSON_OBJECT(),0)").Error)
		must(tx.Exec("UPDATE ai_skills SET draft=JSON_OBJECT('markdown','第二份规则'), draft_revision=2, active_version=2,base_version=2 WHERE skill_key='policy-correction'").Error)
	}
	out, err := run(ctx, uid, req)
	must(err)
	c.sent = func() {}
	replayed, err := s.Start(ctx, uid, []uint64{p.ID}, formalID, rev, nil)
	must(err)
	if len(replayed) != 1 || replayed[0].ID != job.ID || replayed[0].CorrectionSkillVersion == nil || *replayed[0].CorrectionSkillVersion != 1 {
		t.Fatal("发布新版后重发未复用原任务和原规则版本", replayed)
	}
	must(s.process(ctx, job))
	if out.Status != "completed" || out.Active.Status != "completed" || out.Draft.Status != "completed" || out.Draft.Charged != 1 || out.Draft.Tokens != 123 || out.Active.Calls != 1 || len(c.systems) != 3 ||
		c.systems[0] != c.systems[2] || c.inputs[0] != c.inputs[1] || !strings.Contains(c.systems[1], "充分条件") || strings.Contains(c.systems[0], "充分条件") || strings.Contains(strings.Join(out.Lines, ""), "13812345678") {
		t.Fatal("版本、用量或脱敏不符", out, c.calls)
	}
	// 完成后同一请求号不再命中旧数据，新请求仅按当前版本判断。
	if _, err = run(ctx, uid, req); !errors.Is(err, ai.ErrConflict) {
		t.Fatal("测试结束后仍占用请求号或返回旧结果", err)
	}
	latest, err := s.Latest(ctx, uid, p.ID)
	must(err)
	if latest.ID != job.ID || latest.Stale || latest.Status != "completed" || latest.CorrectionSkillVersion == nil || *latest.CorrectionSkillVersion != 1 {
		t.Fatal("技能测试污染正式任务", latest)
	}
	req.Request = uuid.NewString()
	req.ActiveVersion, req.DraftRevision = 2, 2
	must(tx.Model(&p).Update("sort_order", 8).Error)
	if _, err = run(ctx, uid, req); !errors.Is(err, errTrialRevision) {
		t.Fatal("放过陈旧版本", err)
	}
	// 保留旧报告中的独立限制和不同的改后稿，确保只使用 lines。
	body := Body{
		Lines:  []string{"原稿标题", "历史原文", "电话：13812345678"},
		After:  []string{"改后标题", "改后句", "电话：13812345678"},
		Limits: []string{"隐藏区域未核查"},
	}
	raw, err := json.Marshal(body)
	must(err)
	sealed, err := s.vault.Seal(string(raw), binding(job, "report"), false)
	must(err)
	must(tx.Model(&model.CorrectionReport{}).Where("task_id=?", job.ID).Update("body", sealed).Error)
	must(tx.Model(&job).Update("status", "partial").Error)
	req.PageID, req.BaseRevision, req.TaskID = nil, nil, &job.ID
	req.Mode = "draft"
	if _, err = run(ctx, uid+1, req); !errors.Is(err, notFound) {
		t.Fatal("越权选择历史原稿", err)
	}
	c.sent = func() {
		must(tx.Model(&p).Update("content", "<p>更新后的当前稿</p>").Error)
	}
	out, err = run(ctx, uid, req)
	must(err)
	if c.calls != 4 || out.Active != nil || out.Draft.Status != "completed" || len(out.Draft.Result.Limits) != 0 || !strings.Contains(c.inputs[3], "历史原文") || strings.Contains(c.inputs[3], "改后") || strings.Contains(c.inputs[3], "更新后") || !strings.Contains(c.systems[3], "第二份规则") {
		t.Fatal("历史材料或重跑次数不符", out)
	}
	must(tx.Model(&job).Update("requires_projects", true).Error)
	if _, err = run(ctx, uid, req); !errors.Is(err, forbidden) {
		t.Fatal("越权使用曾关联项目的原稿", err)
	}
	must(tx.Model(&job).Update("requires_projects", false).Error)
	historyReq := req
	req.TaskID, req.PageID, req.BaseRevision = nil, &p.ID, &rev
	// current 在每次新测试时显式选择当前稿。
	current := func(mode string) TrialRequest {
		t.Helper()
		req.Request, req.Mode = uuid.NewString(), mode
		rev, err = s.TrialRevision(ctx, uid, p.ID)
		must(err)
		return req
	}
	c.sent = func() {
		if c.calls == 6 {
			must(tx.Model(&p).Update("title", "迟到前已更新").Error)
		}
	}
	out, err = run(ctx, uid, current("both"))
	must(err)
	if out.Active.Status != "completed" || out.Draft.Status != "expired" || out.Draft.Result != nil || out.Active.Result == nil {
		t.Fatal("迟到结果覆盖已完成侧", out)
	}

	// 关闭页面相当于取消请求，不能继续执行另一侧。
	closed, cancel := context.WithCancel(ctx)
	defer cancel()
	c.sent = cancel
	before := c.calls
	out, err = run(closed, uid, current("both"))
	if !errors.Is(err, context.Canceled) || c.calls != before+1 || out.Active.Result != nil || out.Draft.Result != nil {
		t.Fatal("取消后继续外发或返回结果", err, out)
	}
	c.sent = func() {}
	c.dailyLimit = true
	out, err = run(ctx, uid, current("draft"))
	must(err)
	if out.Draft.Status != "failed" || out.Draft.Calls != 1 || out.Draft.Charged != 0 {
		t.Fatal("额度不足时计量错误", out)
	}
	c.dailyLimit = false
	c.fail = true
	activeFailed := false
	err = s.TestSkill(ctx, uid, current("both"), func(frame TrialDetail) error {
		if frame.Active != nil && frame.Active.Status == "failed" {
			activeFailed = true
			c.fail = false
		}
		if frame.Status == "completed" && frame.Draft.Status != "completed" {
			t.Fatal("单侧失败影响另一侧")
		}
		return nil
	})
	must(err)
	if !activeFailed {
		t.Fatal("未报告生效版失败")
	}
	// 两种来源均保留选稿时的项目权限，解绑后撤权不能返回受限结果。
	pr := model.Project{
		Name: "关联权限测试",
		Slug: uuid.NewString(),
	}
	must(tx.Create(&pr).Error)
	for _, historical := range []bool{false, true} {
		must(tx.Model(&p).Update("project_id", pr.ID).Error)
		if _, err = s.TrialRevision(ctx, uid, p.ID); !errors.Is(err, forbidden) {
			t.Fatal("未过滤受限稿件")
		}
		codes = append(codes, "projects:read")
		input := historyReq
		if !historical {
			input = current("draft")
		}
		c.sent = func() {
			must(tx.Model(&p).Update("project_id", nil).Error)
			codes = codes[:5]
		}
		out, err = run(ctx, uid, input)
		if !errors.Is(err, forbidden) || out.Draft.Result != nil {
			t.Fatal("项目解绑后泄露结果", err)
		}
	}
	// 限额变更不影响连接，切换渠道时保留已经送达的生效版，丢弃草稿。
	before = c.calls
	c.sent = func() {
		if c.calls == before+1 {
			must(tx.Exec("UPDATE ai_model_settings SET per_day=per_day+1 WHERE id=1").Error)
			return
		}
		must(tx.Exec("UPDATE ai_model_settings SET model='新的模拟模型' WHERE id=1").Error)
	}
	out, err = run(ctx, uid, current("both"))
	must(err)
	if out.Active.Status != "completed" || out.Draft.Status != "expired" || out.Draft.Result != nil {
		t.Fatal("模型变更时未准确终止测试", out)
	}
	codes = codes[:4]
	if _, err = run(ctx, uid, req); !errors.Is(err, forbidden) {
		t.Fatal("缺少技能权限仍可测试")
	}
	codes = append(codes, "ai:skills")
	if _, err = s.Detail(ctx, uid, job.ID); err != nil {
		t.Fatal("测试影响正式报告", err)
	}
	must(tx.Delete(&p).Error)
	if _, err = run(ctx, uid, historyReq); !errors.Is(err, notFound) {
		t.Fatal("删除后仍可测试历史稿", err)
	}
}

// TestTrialWritebackBoundary 同一组候选在当前稿模拟网页写回，历史稿仅检查文本。
func TestTrialWritebackBoundary(t *testing.T) {
	doc, err := parse("标题", `<p>申请需<a href="/a">满十八岁</a>方可</p>`)
	if err != nil {
		t.Fatal(err)
	}
	item := ce.Finding{
		Line:  1,
		Quote: "申请需满十八岁",
		Fix:   "年满二十岁",
		Sources: []ce.Source{{
			URL: "https://www.gov.hk/",
		}},
	}
	// sample 每次模拟一次独立取证和终审，避免共享候选切片。
	sample := func() ce.Result {
		return ce.Result{
			Findings: []ce.Finding{item},
			Reviews: []ce.Review{{
				Finding: item,
				Action:  "keep",
			}},
		}
	}
	web := trialFindings(doc, sample(), nil)
	if len(web.Findings) != 0 || len(web.Reviews) != 0 || !web.Partial || !strings.Contains(web.Limits[0], "链接") {
		t.Fatal("不应暴露跨链接候选", web)
	}
	old := trialFindings(&document{
		lines:    doc.lines,
		textOnly: true,
	}, sample(), nil)
	if old.Partial || len(old.Findings) != 1 || len(old.Reviews) != 1 || !strings.Contains(doc.lines[1], "十八岁") {
		t.Fatal("历史稿受到现有网页影响", old)
	}
}
