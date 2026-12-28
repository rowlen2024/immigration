//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作与编辑调用额度、采用核验及事务集成测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/identity"
	pagesvc "mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/service/writing"
	"mygo-immigration/backend/internal/servicetest"
)

func TestAIBodyAndSEOQuotaMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	models := New(repo.AI, &config.Config{})
	rbac := identity.NewRBACService(repo.RBAC, repo.User)
	// 只推进采用凭证时间，任务时钟和模型额度保持真实运行状态。
	now := time.Now()
	writer := writing.New(WritingDependencies(repo, models, rbac.EffectivePermissions, func() time.Time { return now }))
	s := models
	s.vault.Directory = t.TempDir()
	g := &fakeAI{Client: aigateway.NewClient("", "")}
	s.gateway = g
	ctx := t.Context()
	const uid = uint64(72941)
	init, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c := dto.AIConnection{
		Version:        &init.Version,
		Provider:       "sub2api",
		Protocol:       "chat_completions",
		BaseURL:        "http://gateway.example:8080/v1",
		Model:          "example-a",
		TokenAction:    "replace",
		Token:          "fake-only-token",
		TimeoutSeconds: 120,
	}
	ticket, err := s.TestSettings(ctx, uid, c)
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	_, err = s.ChangeSettings(ctx, uid, dto.AISettingsChange{
		AIConnection:  c,
		Enabled:       &enabled,
		Action:        "apply",
		MaxConcurrent: 1,
		PerMinute:     4,
		PerDay:        4,
		TestTicket:    ticket.TestTicket,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.User{
		ID:       uid,
		Username: "writing-editor",
		Role:     "admin",
		Status:   1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	in := dto.WritingInput{
		Mode:            "create",
		Scene:           "seo-page",
		Subject:         "如何整理文件",
		ClientRequestID: uuid.NewString(),
		Budget:          6,
	}
	start, err := writer.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	second, err := writer.StartWriting(ctx, uid, in)
	if err != nil || second.TaskID != start.TaskID {
		t.Fatal("请求未去重", err)
	}
	if _, err = writer.GetWriting(ctx, uid+1, start.TaskID); err != ai.ErrNotFound {
		t.Fatal("他人不可读取任务", err)
	}
	g.trialReply = `{"question":"如何整理文件","outline":["按用途分类"],"references":[]}`
	step := func(rev uint64) dto.WritingTask {
		result, err := writer.StepWriting(ctx, uid, start.TaskID, rev, "continue", 0)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := step(1); got.Stage != "create" {
		t.Fatalf("策划失败 %+v", got)
	}
	if _, err = writer.StepWriting(ctx, uid, start.TaskID, 1, "continue", 0); err != ai.ErrConflict {
		t.Fatal("旧版本推进", err)
	}
	g.trialReply = `{"article_title":"文件整理方法","blocks":[{"id":"B1","kind":"paragraph","text":"按用途分类归档。"}],"changes":[],"issues":[]}`
	if got := step(3); got.Stage != "review" {
		t.Fatalf("创作失败 %+v", got)
	}
	g.after = func() {
		g.trialReply = sampleReviewReply(t, g.calls[len(g.calls)-1].User)
	}
	if got := step(5); got.Stage != "seo" || !got.BodyApproved || len(got.Checks) != 2 ||
		got.Checks[0].Ref != "H1" || got.Checks[0].Quote != "文件整理方法" ||
		got.Checks[1].Ref != "B1.S1" || got.Checks[1].Quote != "按用途分类归档。" {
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
	proof, err := writer.VerifyWriting(ctx, uid, start.TaskID, 9, []string{"body"})
	if err != nil {
		t.Fatal(err)
	}
	page := dto.UpdatePageRequest{
		AIAdoption: &proof,
		Title:      result.ArticleTitle,
		Content:    "<p>夹带了别的内容。</p>",
		Status:     "draft",
		PageType:   "default",
		Slug:       "writing-adoption",
	}
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("未拒绝替换正文", err)
	}
	page.Content = "<p><strong>按用途分类归档。</strong></p>"
	// 模拟长时间校对后凭证已过期、原任务仍在。复验只换凭证，不能重跑模型。
	now = now.Add(16 * time.Minute)
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("过期凭证仍然可用", err)
	}
	renewed, err := writer.VerifyWriting(ctx, uid, start.TaskID, 9, proof.Fields)
	if err != nil || renewed.AdoptionRevision == proof.AdoptionRevision || len(g.calls) != 5 {
		t.Fatal("复验没有换发凭证或重复调用模型", err, len(g.calls))
	}
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("换发后仍接受旧凭证", err)
	}
	page.AIAdoption = &renewed
	// 新写不绑定优化技能，但在保存前仍要核对后续可能用到的修订技能。
	if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key='writing-revise'").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrDisabled {
		t.Fatal("修订技能缺失仍允许采用", err)
	}
	if err := tx.Exec("UPDATE ai_skills SET active_version=1 WHERE skill_key='writing-revise'").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key='writing-optimize'").Error; err != nil {
		t.Fatal(err)
	}
	// 在引用写入后注入错误，验证正文与引用一同回滚，原凭证仍能重试。
	failure := errors.New("模拟写入引用后失败")
	// callback 只用于这一轮采用事务。
	const callback = "test:reject_writing_reference"
	var rejectedID uint64
	if err := tx.Callback().Create().After("gorm:create").Register(callback, func(q *gorm.DB) {
		if q.Statement.Table == "page_policy_refs" {
			refs := q.Statement.Dest.(*[]model.PagePolicyRef)
			rejectedID = (*refs)[0].PageID
			q.AddError(failure)
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, err = writer.SaveWritingPage(ctx, uid, 0, page)
	if removeErr := tx.Callback().Create().Remove(callback); removeErr != nil {
		t.Fatal(removeErr)
	}
	if !errors.Is(err, failure) || rejectedID == 0 {
		t.Fatal("未触发引用写入故障", err)
	}
	var remaining int64
	if err := tx.Unscoped().Model(&model.Page{}).Where("id=?", rejectedID).Count(&remaining).Error; err != nil || remaining != 0 {
		t.Fatal("引用写入失败后页面未回滚", remaining, err)
	}
	if err := tx.Model(&model.PagePolicyRef{}).Where("page_id=?", rejectedID).Count(&remaining).Error; err != nil || remaining != 0 {
		t.Fatal("失败的采用事务残留引用", remaining, err)
	}
	saved, err := writer.SaveWritingPage(ctx, uid, 0, page)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("UPDATE ai_skills SET active_version=1 WHERE skill_key='writing-optimize'").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("重复采用", err)
	}
	check := func(stale bool) {
		var ref model.PagePolicyRef
		if err := tx.Where("page_id=?", saved.ID).Take(&ref).Error; err != nil || ref.PolicyID != 0 || ref.BodyDigest != fmt.Sprintf("%x", saved.BodyDigest()) || ref.Stale != stale {
			t.Fatal("无政策记录或已失效标记错误", err, ref)
		}
	}
	check(false)
	// 已打开的旧稿即便尚未扣费，原表单被他人修改后也必须停止。
	base, err := writer.WritingPageRevision(ctx, uid, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	existing := dto.WritingInput{
		Mode:            "optimize",
		Scene:           "seo-page",
		ClientRequestID: uuid.NewString(),
		Budget:          6,
		PageID:          saved.ID,
		BaseRevision:    base["base_revision"].(string),
		Subject:         saved.Title,
		Blocks: []dto.WritingBlock{{
			ID:   "W1.1",
			Kind: "paragraph",
			Text: "按用途分类归档。",
		}},
	}
	stale, err := writer.StartWriting(ctx, uid, existing)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&model.User{}).Where("id=?", uid).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := writer.GetWriting(ctx, uid, stale.TaskID); err != writing.ErrDenied {
		t.Fatal("停用账号仍可读取", err)
	}
	if err := tx.Model(&model.User{}).Where("id=?", uid).Update("status", 1).Error; err != nil {
		t.Fatal(err)
	}
	pages := pagesvc.New(repo.Page, repo.Nav, repo.PublicVersion)
	if err = pages.UpdateStatus(saved.ID, dto.UpdatePageStatusRequest{
		Status:       "published",
		BaseRevision: existing.BaseRevision,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.StepWriting(ctx, uid, stale.TaskID, 1, "continue", 0); err != ai.ErrConflict {
		t.Fatal("旧稿版本未阻断", err)
	}
	check(false)
	latest, err := writer.WritingPageRevision(ctx, uid, saved.ID)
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
	start, err = writer.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := step(1); got.State != "waiting" || got.ResumeAt == nil || got.Calls != 0 {
		t.Fatalf("未按分钟窗口暂停 %+v", got)
	}
	if _, err = writer.CancelWriting(ctx, uid, start.TaskID, 3); err != nil {
		t.Fatal(err)
	}
	s.limits = ai.Limits{} // 模拟下一分钟，日额度不得重置
	in.ClientRequestID = uuid.NewString()
	start, err = writer.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := step(1); got.State != "failed" || got.Calls != 0 || len(g.calls) != 5 || !strings.Contains(got.Reason, "今日额度") {
		t.Fatalf("超日额度仍发送 %+v", got)
	}
}

func TestAICategoryPreviewMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	s := New(repository.New(tx).AI, config.Load())
	cat := model.ProjectCategory{
		Name:   "材料示例",
		Slug:   "preview-sample",
		Status: "draft",
	}
	if err := tx.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	preview := func(user uint64) ai.CategoryPreview {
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
		p := model.Project{
			Name:   fmt.Sprintf("示例项目%d", i),
			Slug:   fmt.Sprintf("material-sample-%d", i),
			Status: 1,
		}
		if i == 2 {
			p.Tagline = "请联系 demo@example.com"
		}
		if err := tx.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		m := model.ProjectCategoryMembership{
			CategoryID: cat.ID,
			ProjectID:  p.ID,
			SortOrder:  int32(i),
		}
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

// TestSEOAdoptionScopeMySQL 验证编辑器仅采用 SEO 的三种字段选择及模型调用期间的技能变化。
func TestSEOAdoptionScopeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	models := New(repos.AI, &config.Config{})
	rbac := identity.NewRBACService(repos.RBAC, repos.User)
	writer := writing.New(WritingDependencies(repos, models, rbac.EffectivePermissions, time.Now))
	configured, _ := officialTestGateway(t, repos.Policies)
	models.vault = configured.vault
	gateway := &fakeAI{Client: aigateway.NewClient("", "")}
	models.gateway = gateway
	ctx := t.Context()
	editor := model.User{
		Username: "seo-adoption",
		Role:     "admin",
		Status:   1,
	}
	if err := tx.Create(&editor).Error; err != nil {
		t.Fatal(err)
	}
	for i, fields := range [][]string{{"title"}, {"description"}, {"title", "description"}, nil} {
		page := model.Page{
			Slug:            fmt.Sprintf("seo-adoption-%d", i),
			PageType:        "default",
			Title:           "海岬计划材料核对指南",
			Content:         "<p>本页介绍如何核对在职证明和工资记录。</p><p>申请费用另见其他专题。</p>",
			MetaTitle:       "海岬计划指南",
			MetaDescription: "查看相关信息。",
			Template:        "default",
			Status:          "draft",
		}
		if err := tx.Create(&page).Error; err != nil {
			t.Fatal(err)
		}
		before, err := repos.Page.WritingPage(ctx, page.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		ref := model.PagePolicyRef{
			PageID:      page.ID,
			SavedDigest: fmt.Sprintf("%x", before.ReviewDigest()),
			BodyDigest:  fmt.Sprintf("%x", before.BodyDigest()),
		}
		if err := tx.Create(&ref).Error; err != nil {
			t.Fatal(err)
		}
		input := dto.WritingInput{
			ClientRequestID: uuid.NewString(),
			PageID:          page.ID,
			BaseRevision:    snapshot.Page(before),
			Scene:           "seo-page",
			Mode:            "seo",
			Budget:          1,
			Subject:         page.Title,
			SEO: dto.WritingSEO{
				Title:       page.MetaTitle,
				Description: page.MetaDescription,
				Excerpt:     "本页介绍如何核对在职证明和工资记录。\n申请费用另见其他专题。",
			},
		}
		task, err := writer.StartWriting(ctx, editor.ID, input)
		if err != nil {
			t.Fatal(i, err)
		}
		// 第一轮停用无关创作技能，最后一轮停用本次调用所用的 SEO 技能。
		if i == 0 || fields == nil {
			gateway.after = func() {
				key := "writing-create"
				if fields == nil {
					key = "writing-seo"
				}
				if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key=?", key).Error; err != nil {
					t.Fatal(err)
				}
			}
		}
		result, err := writer.StepWriting(ctx, editor.ID, task.TaskID, 1, "continue", 0)
		if fields == nil {
			if err != ai.ErrDisabled || result.SEO != nil || len(gateway.calls) != 4 {
				t.Fatal("停用后仍返回旧建议或额外扣费", err, result, len(gateway.calls))
			}
			continue
		}
		if err != nil || result.State != "done" || result.BodyApproved || result.SEO == nil || result.SEO.Suggestion == nil {
			t.Fatal(i, err, result)
		}
		proof, err := writer.VerifyWriting(ctx, editor.ID, task.TaskID, 3, fields)
		if err != nil {
			t.Fatal(fields, err, result.SEO.Apply)
		}
		req := dto.UpdatePageRequest{
			AIAdoption:      &proof,
			Slug:            page.Slug,
			Title:           page.Title,
			Content:         page.Content,
			PageType:        page.PageType,
			Template:        page.Template,
			Status:          page.Status,
			MetaTitle:       page.MetaTitle,
			MetaDescription: page.MetaDescription,
		}
		if slices.Contains(fields, "title") {
			req.MetaTitle = result.SEO.Suggestion.Title
		}
		if slices.Contains(fields, "description") {
			req.MetaDescription = result.SEO.Suggestion.Description
		}
		saved, err := writer.SaveWritingPage(ctx, editor.ID, page.ID, req)
		if err != nil || saved.BodyDigest() != before.BodyDigest() || saved.MetaTitle != req.MetaTitle || saved.MetaDescription != req.MetaDescription {
			t.Fatal(fields, err, saved)
		}
		var current model.PagePolicyRef
		if err := tx.First(&current, ref.ID).Error; err != nil || !current.Stale || current.SavedDigest != ref.SavedDigest || current.BodyDigest != ref.BodyDigest {
			t.Fatal("单独 SEO 改写审核记录", err, current)
		}
	}
}
