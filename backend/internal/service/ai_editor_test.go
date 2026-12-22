package service

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

func TestAIBodyAndSEOQuotaMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	s := NewAIService(repo.AI)
	svc := &Service{AI: s, repo: repo, RBAC: NewRBACService(repo.RBAC, repo.User)}
	s.vault.Directory = t.TempDir()
	g := &fakeAI{Client: aigateway.NewClient("", "")}
	s.gateway = g
	ctx := t.Context()
	const uid = uint64(72941)
	init, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c := dto.AIConnection{Version: &init.Version, Provider: "sub2api", Protocol: "chat_completions", BaseURL: "http://gateway.example:8080/v1", Model: "example-a", TokenAction: "replace", Token: "fake-only-token", TimeoutSeconds: 120}
	ticket, err := s.TestSettings(ctx, uid, c)
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	_, err = s.ChangeSettings(ctx, uid, dto.AISettingsChange{AIConnection: c, Enabled: &enabled, Action: "apply", MaxConcurrent: 1, PerMinute: 4, PerDay: 4, TestTicket: ticket.TestTicket})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.User{ID: uid, Username: "writing-editor", Role: "admin", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	in := dto.WritingInput{Mode: "create", Scene: "seo-page", Subject: "如何整理文件", ClientRequestID: uuid.NewString(), Budget: 6}
	start, err := svc.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.StartWriting(ctx, uid, in)
	if err != nil || second.TaskID != start.TaskID {
		t.Fatal("请求未去重", err)
	}
	if _, err = svc.GetWriting(ctx, uid+1, start.TaskID); err != aiNotFound {
		t.Fatal("他人不可读取任务", err)
	}
	g.trialReply = `{"question":"如何整理文件","outline":["按用途分类"],"references":[]}`
	step := func(rev uint64) dto.WritingTask {
		result, err := svc.StepWriting(ctx, uid, start.TaskID, rev, "continue", 0)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := step(1); got.Stage != "create" {
		t.Fatalf("策划失败 %+v", got)
	}
	if _, err = svc.StepWriting(ctx, uid, start.TaskID, 1, "continue", 0); err != aiConflict {
		t.Fatal("旧版本推进", err)
	}
	g.trialReply = `{"article_title":"文件整理方法","blocks":[{"id":"B1","kind":"paragraph","text":"按用途分类归档。"}],"changes":[],"issues":[]}`
	if got := step(3); got.Stage != "review" {
		t.Fatalf("创作失败 %+v", got)
	}
	g.trialReply = `{"checks":[{"ref":"H1","text":"文件整理方法","verdict":"context","reason":"主题"},{"ref":"B1.S1","text":"按用途分类归档。","verdict":"context","reason":"方法建议"}],"issues":[]}`
	if got := step(5); got.Stage != "seo" || !got.BodyApproved {
		t.Fatalf("审核失败 %+v", got)
	}
	result := step(7)
	if result.State != "done" || result.Calls != 4 || result.SEO == nil || len(g.calls) != 5 || !g.calls[1].BodyReview || g.calls[4].BodyReview || !strings.Contains(g.calls[4].User, "按用途分类归档") {
		t.Fatalf("联动失败 %+v", result)
	}
	for _, req := range g.calls {
		if req.Timeout != 120*time.Second {
			t.Fatal("模型时限错误")
		}
	}
	proof, err := svc.VerifyWriting(ctx, uid, start.TaskID, 9, []string{"body"})
	if err != nil {
		t.Fatal(err)
	}
	page := dto.UpdatePageRequest{AIAdoption: &proof, Title: result.ArticleTitle, Content: "<p>夹带了别的内容。</p>", Status: "draft", PageType: "default", Slug: "writing-adoption"}
	if _, err := svc.SaveWritingPage(ctx, uid, 0, page); err != aiConflict {
		t.Fatal("未拒绝替换正文", err)
	}
	page.Content = "<p><strong>按用途分类归档。</strong></p>"
	// 模拟长时间校对后凭证已过期、原任务仍在。复验只换凭证，不能重跑模型。
	task, err := svc.lockWriting(ctx, uid, start.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	task.verifiedUntil = time.Now().Add(-time.Second)
	task.mu.Unlock()
	if _, err := svc.SaveWritingPage(ctx, uid, 0, page); err != aiConflict {
		t.Fatal("过期凭证仍然可用", err)
	}
	renewed, err := svc.VerifyWriting(ctx, uid, start.TaskID, 9, proof.Fields)
	if err != nil || renewed.AdoptionRevision == proof.AdoptionRevision || len(g.calls) != 5 {
		t.Fatal("复验没有换发凭证或重复调用模型", err, len(g.calls))
	}
	if _, err := svc.SaveWritingPage(ctx, uid, 0, page); err != aiConflict {
		t.Fatal("换发后仍接受旧凭证", err)
	}
	page.AIAdoption = &renewed
	saved, err := svc.SaveWritingPage(ctx, uid, 0, page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SaveWritingPage(ctx, uid, 0, page); err != aiConflict {
		t.Fatal("重复采用", err)
	}
	check := func(stale bool) {
		var ref model.PagePolicyRef
		if err := tx.Where("page_id=?", saved.ID).Take(&ref).Error; err != nil || ref.PolicyID != 0 || ref.Stale != stale {
			t.Fatal("无政策记录或已失效标记错误", err, ref)
		}
	}
	check(false)
	// 已打开的旧稿即便尚未扣费，原表单被他人修改后也必须停止。
	base, err := svc.WritingPageRevision(ctx, uid, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	existing := dto.WritingInput{Mode: "optimize", Scene: "seo-page", ClientRequestID: uuid.NewString(), Budget: 6,
		PageID: saved.ID, BaseRevision: base["base_revision"].(string), Subject: saved.Title,
		Blocks: []dto.WritingBlock{{ID: "W1.1", Kind: "paragraph", Text: "按用途分类归档。"}}}
	stale, err := svc.StartWriting(ctx, uid, existing)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&model.User{}).Where("id=?", uid).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetWriting(ctx, uid, stale.TaskID); err != writingDenied {
		t.Fatal("停用账号仍可读取", err)
	}
	if err := tx.Model(&model.User{}).Where("id=?", uid).Update("status", 1).Error; err != nil {
		t.Fatal(err)
	}
	pages := NewPageService(repo.Page, repo.Nav)
	if err = pages.UpdateStatus(saved.ID, dto.UpdatePageStatusRequest{Status: "published", BaseRevision: existing.BaseRevision}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StepWriting(ctx, uid, stale.TaskID, 1, "continue", 0); err != aiConflict {
		t.Fatal("旧稿版本未阻断", err)
	}
	check(false)
	latest, err := svc.WritingPageRevision(ctx, uid, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	page.AIAdoption, page.BaseRevision = nil, latest["base_revision"].(string)
	page.Title, page.Status, page.Template = saved.Title+"（修订）", "published", saved.Template
	if _, err = pages.Update(saved.ID, page); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err = repo.Page.Delete(saved.ID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err = tx.Model(&model.PagePolicyRef{}).Where("page_id=?", saved.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("删除后残留", err)
	}
	in.ClientRequestID = uuid.NewString()
	start, err = svc.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := step(1); got.State != "waiting" || got.ResumeAt == nil || got.Calls != 0 {
		t.Fatalf("未按分钟窗口暂停 %+v", got)
	}
	if _, err = svc.CancelWriting(ctx, uid, start.TaskID, 3); err != nil {
		t.Fatal(err)
	}
	s.limits = aiLimits{} // 模拟下一分钟，日额度不得重置
	in.ClientRequestID = uuid.NewString()
	start, err = svc.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := step(1); got.State != "failed" || got.Calls != 0 || len(g.calls) != 5 || !strings.Contains(got.Reason, "今日额度") {
		t.Fatalf("超日额度仍发送 %+v", got)
	}
}

func TestAICategoryPreviewMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	s := NewAIService(repository.New(tx).AI)
	cat := model.ProjectCategory{Name: "材料示例", Slug: "preview-sample", Status: "draft"}
	if err := tx.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	preview := func(user uint64) CategoryPreview {
		out, err := s.CategoryPreview(t.Context(), user, cat.ID)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if empty := preview(1); len(empty.Items) != 0 || empty.Partial || empty.Revision == "" {
		t.Fatalf("empty preview: %+v", empty)
	}
	var first uint64
	for i := 0; i < 16; i++ {
		p := model.Project{Name: fmt.Sprintf("示例项目%d", i), Slug: fmt.Sprintf("material-sample-%d", i), Status: 1}
		if i == 2 {
			p.Tagline = "请联系 demo@example.com"
		}
		if err := tx.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		m := model.ProjectCategoryMembership{CategoryID: cat.ID, ProjectID: p.ID, SortOrder: int32(i)}
		if err := tx.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		switch i {
		case 0:
			if err := tx.Model(&p).Update("status", 0).Error; err != nil {
				t.Fatal(err)
			}
		case 1:
			if err := tx.Delete(&p).Error; err != nil {
				t.Fatal(err)
			}
		case 3:
			first = p.ID
		}
	}
	a := preview(1)
	if len(a.Items) != 11 || !a.Partial || a.Items[0].Name != "示例项目3" || a.Revision != preview(1).Revision || a.Revision == preview(2).Revision {
		t.Fatalf("visibility, order or binding: %+v", a)
	}
	if err := tx.Model(&model.Project{}).Where("id=?", first).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if b := preview(1); a.Revision == b.Revision || b.Items[0].Name != "示例项目4" {
		t.Fatalf("unpublished material: %+v", b)
	}
}
