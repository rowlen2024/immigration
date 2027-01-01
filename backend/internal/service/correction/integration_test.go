package correction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/project"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

type fakeChannel struct {
	calls int
	fail  bool
	// dailyLimit 在任务预占预算后模拟账号日额度耗尽。
	dailyLimit bool
	authorized bool
}

func (f *fakeChannel) ActiveUser(context.Context, uint64) bool { return f.authorized }
func (f *fakeChannel) CorrectionCall(_ context.Context, _ uint64, system, user string, reserve, charged func() error) ([]byte, int, error) {
	if err := reserve(); err != nil {
		return nil, 0, err
	}
	if f.dailyLimit {
		return nil, 0, ai.ErrRateLimited
	}
	if err := charged(); err != nil {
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

// TestCorrectionLatestReadsMySQL 验证最新任务按需读取，跳过列表统计、执行断点和旧报告。
func TestCorrectionLatestReadsMySQL(t *testing.T) {
	ctx := t.Context()
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repo := repository.New(tx)
	page := model.Page{
		Title:    "最新任务查询",
		Slug:     uuid.NewString(),
		PageType: "default",
	}
	if err := tx.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	// uid 为当前查询账号，另一账号有更新的任务。
	const uid = 70112
	var queued uint64
	for _, status := range []string{"completed", "queued", "running"} {
		task := model.CorrectionTask{
			PageID:     page.ID,
			UserID:     uid,
			RequestID:  uuid.NewString(),
			Status:     status,
			Checkpoint: []byte("不应读取的运行断点"),
		}
		if status == "running" {
			task.UserID++
		}
		if err := tx.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		if status == "queued" {
			queued = task.ID
		}
	}
	var checks int
	s := New(repo, &fakeChannel{
		authorized: true,
	}, func(uint64) ([]string, error) {
		checks++
		return []string{"pages:read", "pages:write", "ai:seo", "ai:body"}, nil
	})
	var tables []string
	// 旧路径会额外查询今日完成、活动数、总数，并重复读取页面与任务。
	if err := tx.Callback().Query().After("gorm:query").Register("test:latest_reads", func(q *gorm.DB) {
		// GORM 拼接可见页面子查询时也会触发回调，只有外层语句实际发往 MySQL。
		if q.DryRun {
			return
		}
		tables = append(tables, q.Statement.Table)
		if q.Statement.Table == "ai_correction_tasks" {
			task, ok := q.Statement.Dest.(*model.CorrectionTask)
			if !ok || len(task.Checkpoint) != 0 {
				t.Error("最新任务不应读取列表、统计或运行断点")
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	latest, err := s.Latest(ctx, uid, page.ID)
	if err != nil || latest == nil || latest.ID != queued || checks != 1 ||
		!slices.Equal(tables, []string{"ai_correction_tasks", "pages", "project_news"}) {
		t.Fatal("排队任务的读取范围异常", latest, tables, checks, err)
	}
	tables = nil
	latest, err = s.Latest(ctx, uid+2, page.ID)
	if err != nil || latest != nil || !slices.Equal(tables, []string{"ai_correction_tasks"}) {
		t.Fatal("无本人任务时不应再查文章或报告", latest, tables, err)
	}
}

// TestCorrectionProjectDeletionMySQL 核对项目硬删除后旧关联和任务发起时的读取限制。
func TestCorrectionProjectDeletionMySQL(t *testing.T) {
	ctx := t.Context()
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repo := repository.New(tx)
	home := homepage.New(repo.HomeConfig, repo.Project, repo.Case, repo.Testimonial, repo.PublicVersion)
	projects := project.New(project.NewDependencies(repo, home))
	codes := []string{"pages:read", "pages:write", "ai:seo", "ai:body"}
	// permissions 模拟当前账号在项目删除后重新取得项目读取权限。
	permissions := func(uint64) ([]string, error) { return codes, nil }
	s := New(repo, &fakeChannel{
		authorized: true,
	}, permissions)
	// uid 是两项历史任务的发起人。
	const uid = 70113
	p := model.Project{
		Name: "待删除的项目",
		Slug: uuid.NewString(),
	}
	if err := tx.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	// 第一篇只有发起时绑定的权限，第二篇的任务早于旧字段关联，分别验证两种限制。
	pages := []model.Page{
		{
			Title:    "多对多关联",
			Slug:     uuid.NewString(),
			PageType: "news",
			Status:   "published",
		},
		{
			Title:     "历史单项目关联",
			Slug:      uuid.NewString(),
			PageType:  "news",
			Status:    "published",
			ProjectID: &p.ID,
		},
	}
	if err := tx.Create(&pages).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.ProjectNews{
		PageID:    pages[0].ID,
		ProjectID: p.ID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	tasks := make([]model.CorrectionTask, len(pages))
	for i, page := range pages {
		tasks[i] = model.CorrectionTask{
			UserID:           uid,
			PageID:           page.ID,
			RequestID:        uuid.NewString(),
			RequiresProjects: i == 0,
			Status:           "cancelled",
		}
	}
	if err := tx.Create(&tasks).Error; err != nil {
		t.Fatal(err)
	}
	if err := projects.Delete(p.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Unscoped().First(&model.Project{}, p.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("项目未硬删除", err)
	}
	for i, task := range tasks {
		current, linked, err := repo.Corrections(ctx).Page(task.PageID, false)
		if err != nil || linked != (i == 1) || i == 1 && (current.ProjectID == nil || *current.ProjectID != p.ID) {
			t.Fatal("删除后项目关联范围错误", task.PageID, err)
		}
		public, err := repo.Page.FindBySlugPublished(pages[i].Slug)
		if err != nil || public.ProjectID != nil {
			t.Fatal("公开文章应保留并隐藏失效项目", task.PageID, err)
		}
		if _, err := s.Detail(ctx, uid, task.ID); !errors.Is(err, forbidden) {
			t.Fatal("缺少项目读取权限仍可读任务", task.ID, err)
		}
		if latest, err := s.Latest(ctx, uid, task.PageID); err != nil || latest != nil {
			t.Fatal("最新记录泄露历史任务", task.ID, err)
		}
	}
	codes = append(codes, "projects:read")
	for _, task := range tasks {
		if latest, err := s.Latest(ctx, uid, task.PageID); err != nil || latest == nil || latest.ID != task.ID {
			t.Fatal("项目删除后有权账号应能查到历史任务", task.ID, err)
		}
	}
}

// TestCorrectionSaveMySQL 直接从报告写回选中片段，版本、引用和选用记录必须一起提交。
func TestCorrectionSaveMySQL(t *testing.T) {
	ctx := t.Context()
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := model.User{Username: "save-" + uuid.NewString(), Role: "admin", Status: 1}
	must(tx.Create(&user).Error)
	uid := user.ID
	repo := repository.New(tx)
	codes := []string{"pages:read", "pages:write", "ai:seo", "ai:body"}
	s := New(repo, &fakeChannel{authorized: true}, func(uint64) ([]string, error) { return codes, nil })
	for _, status := range []string{"draft", "published"} {
		p := model.Page{Slug: uuid.NewString(), Title: "材料须知", PageType: "news", Status: status,
			Content:   `<p class="legacy">需<strong>七天</strong>。</p><img src="/uploads/keep.jpg">`,
			MetaTitle: "搜索标题", MetaDescription: "搜索描述", Tags: []string{"保留"}, IsPinned: true, SortOrder: 9}
		must(tx.Create(&p).Error)
		prior, err := repo.Page.FindByID(p.ID)
		must(err)
		task := model.CorrectionTask{RequestID: uuid.NewString(), UserID: uid, PageID: p.ID, Title: p.Title,
			Status: "partial", FindingCount: 2, BaseRevision: snapshot.Page(*prior)}
		must(tx.Create(&task).Error)
		must(tx.Create(&model.CorrectionReport{TaskID: task.ID, Body: []byte("test")}).Error)
		items := storeFindings(task, []ce.Finding{
			{Line: 1, Quote: "七天", Fix: "十天", Priority: "优先改"},
			{Line: 0, Quote: "须知", Fix: "说明", Priority: "补限定"},
		})
		must(tx.Create(&items).Error)
		ref := model.PagePolicyRef{PageID: p.ID, SavedDigest: fmt.Sprintf("%x", prior.ReviewDigest())}
		must(tx.Create(&ref).Error)
		ids := []uint64{items[0].ID}
		save := func() (SavedArticle, error) { return s.Save(ctx, uid, task.ID, task.BaseRevision, ids) }
		for _, bad := range [][]uint64{nil, {items[0].ID, items[0].ID}, {items[1].ID + 500}} {
			if _, err := s.Save(ctx, uid, task.ID, task.BaseRevision, bad); !errors.Is(err, ai.ErrBadRequest) {
				t.Fatal("错误的建议编号", bad, err)
			}
		}
		if _, err := s.Save(ctx, uid+1, task.ID, task.BaseRevision, ids); !errors.Is(err, notFound) {
			t.Fatal("不能保存其他账号的任务", err)
		}
		if _, err := s.Save(ctx, uid, task.ID, "old", ids); !errors.Is(err, ai.ErrConflict) {
			t.Fatal("不能保存过期版本", err)
		}
		codes = codes[:3]
		if _, err := save(); !errors.Is(err, forbidden) {
			t.Fatal("撤销权限后不能保存", err)
		}
		codes = codes[:4]
		if status == "published" {
			ids = append(ids, items[1].ID)
			failure := errors.New("模拟政策引用写入失败")
			must(tx.Callback().Update().Before("gorm:update").Register("test:correction_ref", func(db *gorm.DB) {
				if db.Statement.Table == ref.TableName() {
					db.AddError(failure)
				}
			}))
			_, err = save()
			must(tx.Callback().Update().Remove("test:correction_ref"))
			if !errors.Is(err, failure) {
				t.Fatal("未报告引用更新错误", err)
			}
			_, choices, err := repo.Corrections(ctx).Report(task.ID)
			must(err)
			if choices[0].Decision != "pending" || choices[1].Decision != "pending" {
				t.Fatal("保存失败未回滚选择")
			}
		}
		if status == "draft" {
			must(repo.Corrections(ctx).Decide(task.ID, []uint64{items[1].ID}, "ignored"))
		}
		out, err := save()
		must(err)
		history, err := s.List(ctx, repository.CorrectionFilter{UserID: uid, PageID: p.ID, Page: 1, Size: 10})
		must(err)
		if len(history.Items) != 1 || history.Items[0].HandlingState != "handled" || history.Items[0].SavedCount != len(ids) || history.Items[0].IgnoredCount != 2-len(ids) || !history.Items[0].Stale || history.Items[0].Status != "partial" {
			t.Fatal("保存记录须与核查结果独立", history)
		}
		current, err := repo.Page.FindByID(p.ID)
		must(err)
		if out.BaseRevision == task.BaseRevision || out.BaseRevision != snapshot.Page(*current) || out.PageID != p.ID ||
			out.Content != current.Content || out.Title != current.Title || !out.UpdatedAt.Equal(current.UpdatedAt) {
			t.Fatal("返回值与实际落库版本不符", out)
		}
		want := *prior
		want.Content = strings.Replace(want.Content, "七天", "十天", 1)
		want.UpdatedAt = current.UpdatedAt
		if status == "published" {
			want.Title = "材料说明"
		}
		if snapshot.Page(want) != out.BaseRevision {
			t.Fatal("修改范围不符", current)
		}
		must(tx.First(&ref, ref.ID).Error)
		if !ref.Stale || ref.BodyDigest != fmt.Sprintf("%x", prior.BodyDigest()) {
			t.Fatal("未同步原稿政策引用", ref)
		}
		_, choices, err := repo.Corrections(ctx).Report(task.ID)
		must(err)
		if choices[0].Decision != "saved" || (choices[1].Decision == "saved") != (status == "published") {
			t.Fatal("选用记录与保存内容不一致")
		}
		if _, err := save(); !errors.Is(err, ai.ErrConflict) {
			t.Fatal("不能重复写入", err)
		}
	}
}

// 同一份报告可以整篇生成草稿并保存，校验依据是报告中的实际编号。
func TestCorrectionManyFindingsMySQL(t *testing.T) {
	ctx := t.Context()
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := model.User{Username: "many-" + uuid.NewString(), Role: "admin", Status: 1}
	must(tx.Create(&user).Error)
	repo := repository.New(tx)
	s := New(repo, &fakeChannel{authorized: true}, func(uint64) ([]string, error) {
		return []string{"pages:read", "pages:write", "ai:seo", "ai:body"}, nil
	})
	const count = 72
	p := model.Page{Slug: uuid.NewString(), Title: "办理时间", PageType: "news", Status: "draft",
		Content: strings.Repeat("<p>需七天。</p>", count)}
	must(tx.Create(&p).Error)
	prior, err := repo.Page.FindByID(p.ID)
	must(err)
	task := model.CorrectionTask{RequestID: uuid.NewString(), UserID: user.ID, PageID: p.ID,
		Title: p.Title, Status: "completed", FindingCount: count, BaseRevision: snapshot.Page(*prior)}
	must(tx.Create(&task).Error)
	must(tx.Create(&model.CorrectionReport{TaskID: task.ID, Body: []byte("test")}).Error)
	changes := make([]ce.Finding, count)
	for i := range changes {
		changes[i] = ce.Finding{Line: i + 1, Quote: "七天", Fix: "十天"}
	}
	items := storeFindings(task, changes)
	must(tx.Create(&items).Error)
	ids := make([]uint64, count)
	for i := range items {
		ids[i] = items[i].ID
	}
	draft, err := s.Draft(ctx, user.ID, task.ID, task.BaseRevision, ids)
	must(err)
	current, err := repo.Page.FindByID(p.ID)
	must(err)
	if draft.Content != strings.Repeat("<p>需十天。</p>", count) || current.Content != p.Content {
		t.Fatal("草稿未完整应用全部修改，或提前写入了文章")
	}
	out, err := s.Save(ctx, user.ID, task.ID, task.BaseRevision, ids)
	must(err)
	current, err = repo.Page.FindByID(p.ID)
	must(err)
	_, saved, err := repo.Corrections(ctx).Report(task.ID)
	must(err)
	if out.Content != draft.Content || current.Content != draft.Content || len(saved) != count {
		t.Fatal("保存后的文章与草稿或选择条数不符")
	}
	for _, f := range saved {
		if f.Decision != "saved" {
			t.Fatalf("第 %d 段的保存状态错误", f.Line)
		}
	}
}

// TestCorrectionLifecycleMySQL 核对任务领取、取消、重试、报告采用和历史可见范围。
func TestCorrectionLifecycleMySQL(t *testing.T) {
	ctx := t.Context()
	db := servicetest.Open(t)
	tx := db.Begin()
	defer tx.Rollback()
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
	if _, e = s.Start(ctx, uid, ids, req, "stale", nil); !errors.Is(e, ai.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Start(ctx, uid, []uint64{q.ID, q.ID}, req, "", nil); !errors.Is(e, ai.ErrBadRequest) {
		t.Fatal(e)
	}
	rows, e := s.Start(ctx, uid, ids, req, "", nil)
	must(e)
	if len(rows) != 2 || rows[0].PageID != q.ID || rows[1].PageID != p.ID || rows[1].Stale {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if row.CorrectionSkillVersion == nil || *row.CorrectionSkillVersion != 1 {
			t.Fatal("批量纠错未统一绑定生效版本", row)
		}
	}
	must(tx.Model(&model.AISettings{}).Where("id=1").Update("enabled", false).Error)
	again, e := s.Start(ctx, uid, ids, req, "", nil)
	must(e)
	if _, e = s.Start(ctx, uid, ids, uuid.NewString(), "", nil); !errors.Is(e, ai.ErrDisabled) {
		t.Fatal("新请求必须检查模型设置", e)
	}
	must(tx.Model(&model.AISettings{}).Where("id=1").Update("enabled", true).Error)
	if again[0].ID != rows[0].ID {
		t.Fatal("未按请求编号去重")
	}
	if _, e = s.Start(ctx, uid, slices.Clone(ids[:1]), req, "", nil); !errors.Is(e, ai.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Start(ctx, uid, ids, uuid.NewString(), "", nil); !errors.Is(e, running) {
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
	cancelled, e := s.Cancel(ctx, uid, claimed.ID)
	must(e)
	if _, e := s.caller(claimed, stepCache{})(ctx, "纠错", "取消后尝试调用"); !errors.Is(e, repository.ErrCorrectionConflict) ||
		cancelled.Status != "cancelled" || cancelled.Calls != 0 || c.calls != 0 {
		t.Fatal("取消后不能预占预算或发送请求", cancelled, c.calls, e)
	}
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
	if detail.PageStatus != "draft" || detail.Count != 2 || len(detail.Findings) != 2 || len(detail.Findings[0].Sources) != 1 || detail.Findings[0].Sources[0].Page != 2 || !slices.Equal(detail.After, after) {
		t.Fatal(detail)
	}
	fid := detail.Findings[0].ID
	if _, e = s.Decide(ctx, uid+1, fid, "ignored"); !errors.Is(e, notFound) {
		t.Fatal(e)
	}
	if _, e = s.Decide(ctx, uid, fid, "saved"); !errors.Is(e, ai.ErrBadRequest) {
		t.Fatal("不允许伪造采纳凭据", e)
	}
	_, e = s.Decide(ctx, uid, fid, "ignored")
	must(e)
	selection := []uint64{fid, detail.Findings[1].ID}
	if _, e = s.Save(ctx, uid, next.ID, next.BaseRevision, selection); e == nil {
		t.Fatal("不能写入已忽略的建议")
	}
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
	if latest == nil || latest.SavedCount != 0 || latest.HandlingState != "pending" || latest.LegacyCount != 0 || latest.Findings[0].Decision != "pending" || latest.Findings[1].Decision != "accepted" {
		t.Fatal(latest)
	}
	page, e := s.Page(ctx, uid, next.ID)
	must(e)
	if page.Title != p.Title || page.Content != p.Content || page.BaseRevision != next.BaseRevision {
		t.Fatal("采用草稿不应保存正文")
	}
	must(tx.Model(&p).Update("title", "已另行编辑").Error)
	if _, e = s.Save(ctx, uid, next.ID, next.BaseRevision, selection); !errors.Is(e, ai.ErrConflict) {
		t.Fatal("不能覆盖其他编辑的新稿", e)
	}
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
	if retry.ID == claimed.ID || retry.Calls != 0 || retry.Attempts != 0 {
		t.Fatal("重试覆盖历史")
	}
	// 无明确问题仍须有联网事件，保留原文。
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
	if _, err := s.Retry(ctx, uid, claimed.ID); err == nil {
		t.Fatal("不能从历史取消记录重复重试")
	}
	if _, err := s.Start(ctx, uid, []uint64{q.ID}, uuid.NewString(), done.BaseRevision, []uint64{0}); err == nil {
		t.Fatal("另一窗口已完成核查，不能按未核查提交")
	}
	guarded := uuid.NewString()
	started, e := s.Start(ctx, uid, []uint64{q.ID}, guarded, done.BaseRevision, []uint64{done.ID})
	must(e)
	replayed, e := s.Start(ctx, uid, []uint64{q.ID}, guarded, done.BaseRevision, []uint64{done.ID})
	must(e)
	priorReport, e := s.Detail(ctx, uid, done.ID)
	must(e)
	if replayed[0].ID != started[0].ID || priorReport.LatestID != started[0].ID {
		t.Fatal("重发或历史跳转未定位最新任务")
	}
	if _, e = s.Draft(ctx, uid, done.ID, done.BaseRevision, []uint64{1}); !errors.Is(e, ai.ErrConflict) {
		t.Fatal("历史报告只能查看", e)
	}
	if _, e = s.Page(ctx, uid, done.ID); !errors.Is(e, ai.ErrConflict) {
		t.Fatal("底稿未变也不能从已被替代的任务取稿", e)
	}
	if page, e := s.Page(ctx, uid, started[0].ID); e != nil || page.ID != q.ID {
		t.Fatal("最新任务仍可取稿", e)
	}
	latest, e = s.Latest(ctx, uid, q.ID)
	must(e)
	if latest == nil || latest.ID != started[0].ID || latest.Status != "queued" || len(latest.Lines) != 0 {
		t.Fatal("排队任务不应回退到旧报告", latest)
	}
	job, e = r.Claim("fail", time.Now(), lease)
	must(e)
	c.fail = true
	s.execute(ctx, job)
	failure, e := s.Latest(ctx, uid, q.ID)
	must(e)
	if failure == nil || failure.ID != job.ID || failure.Status != "failed" || failure.Calls != 1 ||
		len(failure.Lines) != 0 || strings.Contains(failure.Error, "机密") {
		t.Fatal(failure)
	}
	c.fail = false
	// 日额度耗尽会用掉任务预算，但没有外发请求和令牌用量。
	limited, e := s.Retry(ctx, uid, job.ID)
	must(e)
	job, e = r.Claim("limited", time.Now(), lease)
	must(e)
	c.dailyLimit = true
	sent := c.calls
	s.execute(ctx, job)
	c.dailyLimit = false
	latest, e = s.Latest(ctx, uid, q.ID)
	must(e)
	if latest == nil || latest.ID != limited.ID || latest.Status != "failed" || latest.Error != ai.ErrRateLimited.Message ||
		latest.Calls != 1 || latest.Tokens != 0 || c.calls != sent {
		t.Fatal("日额度耗尽时计量异常", latest, c.calls)
	}
	// 按任务编号倒序保留各次结果，重试不改变失败、完成和取消记录。
	history, e := s.List(ctx, repository.CorrectionFilter{
		UserID: uid,
		PageID: q.ID,
		Page:   1,
		Size:   10,
	})
	must(e)
	if history.Total != 4 || len(history.Items) != 4 || history.Items[0].ID != limited.ID ||
		history.Items[0].Calls != 1 || history.Items[0].Tokens != 0 || history.Items[1].ID != failure.ID ||
		history.Items[2].ID != done.ID || history.Items[2].Tokens != 123 || history.Items[3].ID != cancelled.ID ||
		history.Items[3].Status != "cancelled" || history.Items[3].Calls != 0 {
		t.Fatal("历史任务或预算记录被覆盖", history)
	}
	// 同一版断点恢复不再次调用模型。
	retry, e = s.Retry(ctx, uid, job.ID)
	must(e)
	if retry.ID == limited.ID || retry.Calls != 0 || retry.Tokens != 0 {
		t.Fatal("重试应使用独立预算", retry)
	}
	job, e = r.Claim("cache", time.Now(), lease)
	must(e)
	_, e = s.caller(job, stepCache{})(ctx, "test", "input")
	must(e)
	prev := c.calls
	recovered, e := r.Claim("restore", time.Now().Add(time.Minute), lease)
	must(e)
	cache := stepCache{}
	bytes, e := s.vault.Open(recovered.Checkpoint, binding(recovered, "checkpoint"))
	must(e)
	must(json.Unmarshal([]byte(bytes), &cache))
	_, e = s.caller(recovered, cache)(ctx, "test", "input")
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
	if latest, e = s.Latest(ctx, uid, p.ID); e != nil || latest != nil {
		t.Fatal("当前关联项目的文章不应返回无权读取的报告", latest, e)
	}
	codes = append(codes, "projects:read")
	scopedRequest := uuid.NewString()
	scoped, e := s.Start(ctx, uid, []uint64{p.ID}, scopedRequest, "", nil)
	must(e)
	if latest, e = s.Latest(ctx, uid, p.ID); e != nil || latest == nil || latest.ID != scoped[0].ID {
		t.Fatal("有项目权限时应能读取最新任务", latest, e)
	}
	must(tx.Exec("DELETE FROM project_news WHERE project_id=? AND page_id=?", project.ID, p.ID).Error)
	codes = codes[:4]
	if _, e = s.Detail(ctx, uid, scoped[0].ID); !errors.Is(e, forbidden) {
		t.Fatal("不应泄露解绑前的任务", e)
	}
	if _, e = s.Start(ctx, uid, []uint64{p.ID}, scopedRequest, "", nil); !errors.Is(e, forbidden) {
		t.Fatal("幂等重放不应泄露旧任务", e)
	}
	filter := repository.CorrectionFilter{UserID: uid, Page: 1, Size: 20, IDs: []uint64{p.ID}}
	list, e = s.List(ctx, filter)
	must(e)
	if len(list.Items) != 1 || list.Items[0].ID != next.ID {
		t.Fatal("应仅返回当前有权读取的最近记录", list)
	}
	if latest, e = s.Latest(ctx, uid, p.ID); e != nil || latest == nil || latest.ID != next.ID || !latest.Stale {
		t.Fatal("解绑及撤权后最新报告应与可见列表一致", latest, e)
	}
	must(tx.Model(&p).Update("page_type", "other").Error)
	list, e = s.List(ctx, filter)
	must(e)
	if list.Total != 0 || list.Today != 1 {
		t.Fatal("非纠错文章不得出现在统计和列表", list)
	}
	if latest, e = s.Latest(ctx, uid, p.ID); e != nil || latest != nil {
		t.Fatal("非纠错文章不应返回报告", latest, e)
	}
	codes = codes[:3]
	if _, e = s.Latest(ctx, uid, q.ID); !errors.Is(e, forbidden) {
		t.Fatal("撤销纠错权限后仍可读取报告", e)
	}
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
