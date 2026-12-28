package correction

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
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

type fakeChannel struct {
	calls      int
	fail       bool
	authorized bool
}

func (f *fakeChannel) ActiveUser(context.Context, uint64) bool { return f.authorized }
func (f *fakeChannel) CorrectionCall(_ context.Context, _ uint64, _ uint64, system, user string, web bool, reserve func() error) ([]byte, int, error) {
	if err := reserve(); err != nil {
		return nil, 0, err
	}
	if strings.Contains(user, "13812345678") || strings.Contains(user, "secret@") {
		return nil, 0, ai.ErrBlocked
	}
	f.calls++
	if f.fail {
		return nil, 0, errors.New("内部错误与机密不应回显")
	}
	return []byte(`{"status":"completed","output":[{"type":"web_search_call","status":"completed","action":{"type":"open_page","url":"https://www.gov.hk/" }},{"type":"message","content":[{"type":"output_text","text":"{\"items\":[],\"limits\":[]}"}]}]}`), 123, nil
}

func TestCorrectionLifecycleMySQL(t *testing.T) {
	ctx := t.Context()
	db := servicetest.Open(t)
	tx := db.Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	r := repo.Corrections(ctx)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	c := &fakeChannel{authorized: true}
	codes := []string{"pages:read", "pages:write", "ai:seo", "ai:body"}
	s := New(repo, c, func(uid uint64) ([]string, error) { return codes, nil })
	s.vault.Directory = t.TempDir()
	_, e := s.vault.Seal("test", "test", true)
	must(e)
	user := model.User{Username: "correction-" + uuid.NewString(), Role: "admin", Status: 1}
	must(tx.Create(&user).Error)
	uid := user.ID
	must(tx.Model(&model.AISettings{}).Where("id=1").Updates(map[string]any{"enabled": true, "timeout_seconds": 120, "token_cipher": []byte("synthetic")}).Error)
	p := model.Page{Title: "办理须知", Slug: uuid.NewString(), PageType: "news", Content: `<p>办理期限为<strong>七</strong>天。</p><p>联系电话：13812345678</p>`}
	must(tx.Create(&p).Error)
	q := model.Page{Title: "示例二", Slug: uuid.NewString(), PageType: "default", Content: "<p>另一篇文章</p>"}
	must(tx.Create(&q).Error)
	ids := []uint64{q.ID, p.ID}
	req := uuid.NewString()
	if _, e = s.Start(ctx, uid, ids, req, "stale"); !errors.Is(e, ai.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Start(ctx, uid, []uint64{q.ID, q.ID}, req, ""); !errors.Is(e, ai.ErrBadRequest) {
		t.Fatal(e)
	}
	rows, e := s.Start(ctx, uid, ids, req, "")
	must(e)
	if len(rows) != 2 || rows[0].PageID != q.ID || rows[1].PageID != p.ID || rows[1].Stale {
		t.Fatal(rows)
	}
	must(tx.Model(&model.AISettings{}).Where("id=1").Update("enabled", false).Error)
	again, e := s.Start(ctx, uid, ids, req, "")
	must(e)
	if _, e = s.Start(ctx, uid, ids, uuid.NewString(), ""); !errors.Is(e, ai.ErrDisabled) {
		t.Fatal("新请求必须检查模型设置", e)
	}
	must(tx.Model(&model.AISettings{}).Where("id=1").Update("enabled", true).Error)
	if again[0].ID != rows[0].ID {
		t.Fatal("未按请求编号去重")
	}
	if _, e = s.Start(ctx, uid, slices.Clone(ids[:1]), req, ""); !errors.Is(e, ai.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Start(ctx, uid, ids, uuid.NewString(), ""); !errors.Is(e, running) {
		t.Fatal(e)
	}
	if _, e = s.Detail(ctx, uid+1, rows[1].ID); !errors.Is(e, notFound) {
		t.Fatal(e)
	}
	if _, e = s.Cancel(ctx, uid+1, rows[1].ID); !errors.Is(e, notFound) {
		t.Fatal(e)
	}
	list, e := s.List(ctx, repository.CorrectionFilter{UserID: uid, Page: 1, Size: 1})
	must(e)
	if list.Total != 2 || list.Active != 2 || len(list.Items) != 1 {
		t.Fatal(list)
	}
	// 已撤销的任务即便有旧租约也不能提交结果。
	claimed, e := r.Claim("first", time.Now(), lease)
	must(e)
	if claimed.ID != rows[0].ID || claimed.Status != "running" {
		t.Fatal(claimed)
	}
	_, e = s.Cancel(ctx, uid, claimed.ID)
	must(e)
	_, e = s.Cancel(ctx, uid, claimed.ID)
	must(e)
	if e = r.Finish(claimed, "completed", "", "", nil, nil); !errors.Is(e, repository.ErrCorrectionConflict) {
		t.Fatal(e)
	}
	// 模拟租约过期，只有后继 worker 可以提交加密报告。
	old, e := r.Claim("old", time.Now(), lease)
	must(e)
	next, e := r.Claim("next", time.Now().Add(time.Minute), lease)
	must(e)
	if next.ID != old.ID || next.Attempts != 2 {
		t.Fatal("未重领")
	}
	if e = r.Reserve(old, 8, "旧进程"); !errors.Is(e, repository.ErrCorrectionConflict) {
		t.Fatal(e)
	}
	doc, e := parse(p.Title, p.Content)
	must(e)
	proof := []ce.Source{{Title: "主管机关", URL: "https://www.gov.hk/", Excerpt: "材料原句", Page: 2}}
	findings := []ce.Finding{
		{Line: 1, Quote: "七天", Fix: "十天", Problem: "期限", Basis: "规定", Priority: "优先改", Sources: proof},
		{Line: 0, Quote: "须知", Fix: "说明", Problem: "标题", Basis: "规定", Priority: "补限定", Sources: proof},
	}
	after, _, e := doc.apply(findings)
	must(e)
	raw, e := json.Marshal(Body{Lines: doc.lines, After: after, Limits: []string{}})
	must(e)
	encrypted, e := s.vault.Seal(string(raw), binding(next, "report"), false)
	must(e)
	must(r.Finish(next, "completed", "完成", "", encrypted, storeFindings(next, findings)))
	detail, e := s.Detail(ctx, uid, next.ID)
	must(e)
	if detail.Count != 2 || len(detail.Findings) != 2 || len(detail.Findings[0].Sources) != 1 || detail.Findings[0].Sources[0].Page != 2 || !slices.Equal(detail.After, after) {
		t.Fatal(detail)
	}
	fid := detail.Findings[0].ID
	if _, e = s.Decide(ctx, uid+1, fid, "ignored"); !errors.Is(e, notFound) {
		t.Fatal(e)
	}
	_, e = s.Decide(ctx, uid, fid, "ignored")
	must(e)
	selection := []uint64{fid, detail.Findings[1].ID}
	if _, e = s.Draft(ctx, uid, next.ID, next.BaseRevision, append(selection, 999999)); !errors.Is(e, ai.ErrBadRequest) {
		t.Fatal(e)
	}
	draft, e := s.Draft(ctx, uid, next.ID, next.BaseRevision, selection)
	must(e)
	if !strings.Contains(draft.Content, "<strong>十</strong>天") || !strings.Contains(draft.Content, "13812345678") || draft.Title != "办理说明" {
		t.Fatal(draft.Title)
	}
	_, e = s.Draft(ctx, uid, next.ID, next.BaseRevision, selection[1:])
	must(e)
	latest, e := s.Latest(ctx, uid, p.ID)
	must(e)
	if latest == nil || latest.Findings[0].Decision != "pending" || latest.Findings[1].Decision != "accepted" {
		t.Fatal(latest)
	}
	page, e := s.Page(ctx, uid, next.ID)
	must(e)
	if page.Title != p.Title || page.Content != p.Content || page.BaseRevision != next.BaseRevision {
		t.Fatal("采用草稿不应保存正文")
	}
	must(tx.Model(&p).Update("title", "已另行编辑").Error)
	if _, e = s.Draft(ctx, uid, next.ID, next.BaseRevision, selection); !errors.Is(e, ai.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Decide(ctx, uid, fid, "accepted"); !errors.Is(e, ai.ErrConflict) {
		t.Fatal(e)
	}
	latest, e = s.Latest(ctx, uid, p.ID)
	must(e)
	if !latest.Stale {
		t.Fatal("应标明底稿过期")
	}
	retry, e := s.Retry(ctx, uid, claimed.ID)
	must(e)
	if retry.ID == claimed.ID {
		t.Fatal("重试覆盖历史")
	}
	// 无明确问题仍须有联网事件，保留原文，不写原审核记录。
	job, e := r.Claim("do", time.Now(), lease)
	must(e)
	must(s.process(ctx, job))
	done, e := s.Detail(ctx, uid, retry.ID)
	must(e)
	if done.Status != "completed" || done.Calls != 1 || done.Tokens != 123 || len(done.Findings) != 0 || done.Lines[1] != "另一篇文章" {
		t.Fatal(done)
	}
	list, e = s.List(ctx, repository.CorrectionFilter{UserID: uid, Page: 1, Size: 20, IDs: ids})
	must(e)
	if list.Total != 2 || list.Active != 0 || list.Today != 2 || list.Items[0].ID != retry.ID {
		t.Fatal(list)
	}
	started, e := s.Start(ctx, uid, []uint64{q.ID}, uuid.NewString(), done.BaseRevision)
	must(e)
	job, e = r.Claim("fail", time.Now(), lease)
	must(e)
	c.fail = true
	s.execute(ctx, job)
	failure, e := s.Detail(ctx, uid, started[0].ID)
	must(e)
	if failure.Status != "failed" || strings.Contains(failure.Error, "机密") {
		t.Fatal(failure)
	}
	c.fail = false
	// 同一版断点恢复不再次调用模型。
	_, e = s.Retry(ctx, uid, job.ID)
	must(e)
	job, e = r.Claim("cache", time.Now(), lease)
	must(e)
	_, e = s.caller(job, stepCache{})(ctx, "test", "input", true)
	must(e)
	prev := c.calls
	recovered, e := r.Claim("restore", time.Now().Add(time.Minute), lease)
	must(e)
	cache := stepCache{}
	bytes, e := s.vault.Open(recovered.Checkpoint, binding(recovered, "checkpoint"))
	must(e)
	must(json.Unmarshal([]byte(bytes), &cache))
	_, e = s.caller(recovered, cache)(ctx, "test", "input", true)
	must(e)
	if c.calls != prev {
		t.Fatal("重复计费")
	}
	// 关联项目时创建的任务，即使后来解除关联，撤权后也不可见。
	project := model.Project{Slug: uuid.NewString(), Name: "权限测试"}
	must(tx.Create(&project).Error)
	must(tx.Exec("INSERT INTO project_news(project_id,page_id) VALUES (?,?)", project.ID, p.ID).Error)
	if _, e = s.Detail(ctx, uid, next.ID); !errors.Is(e, forbidden) {
		t.Fatal(e)
	}
	codes = append(codes, "projects:read")
	scopedRequest := uuid.NewString()
	scoped, e := s.Start(ctx, uid, []uint64{p.ID}, scopedRequest, "")
	must(e)
	must(tx.Exec("DELETE FROM project_news WHERE project_id=? AND page_id=?", project.ID, p.ID).Error)
	codes = codes[:4]
	if _, e = s.Detail(ctx, uid, scoped[0].ID); !errors.Is(e, forbidden) {
		t.Fatal("不应泄露解绑前的任务", e)
	}
	if _, e = s.Start(ctx, uid, []uint64{p.ID}, scopedRequest, ""); !errors.Is(e, forbidden) {
		t.Fatal("幂等重放不应泄露旧任务", e)
	}
	filter := repository.CorrectionFilter{UserID: uid, Page: 1, Size: 20, IDs: []uint64{p.ID}}
	list, e = s.List(ctx, filter)
	must(e)
	if len(list.Items) != 1 || list.Items[0].ID != next.ID {
		t.Fatal("应仅返回当前有权读取的最近记录", list)
	}
	must(tx.Model(&p).Update("page_type", "other").Error)
	list, e = s.List(ctx, filter)
	must(e)
	if list.Total != 0 || list.Today != 1 {
		t.Fatal("非纠错文章不得出现在统计和列表", list)
	}
	codes = codes[:3]
	if _, e = s.Detail(ctx, uid, next.ID); !errors.Is(e, forbidden) {
		t.Fatal(e)
	}
	if e = s.process(ctx, recovered); !errors.Is(e, forbidden) {
		t.Fatal(e)
	}
	must(repo.Page.Delete(p.ID))
	for _, item := range []struct {
		table, column string
		id            uint64
	}{
		{"ai_correction_tasks", "page_id", p.ID}, {"ai_correction_reports", "task_id", next.ID},
		{"ai_correction_findings", "task_id", next.ID}, {"ai_correction_evidence", "finding_id", fid},
	} {
		var count int64
		must(tx.Table(item.table).Where(item.column+"=?", item.id).Count(&count).Error)
		if count != 0 {
			t.Fatal("删除后仍残留纠错数据", item.table)
		}
	}
}
