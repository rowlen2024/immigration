//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 调用额度、采用核验及页面事务集成测试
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

// TestCorrectionAndSEOQuotaMySQL 核对两项功能共享的调用限额和 SEO 采用凭证。
func TestCorrectionAndSEOQuotaMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repo := repository.New(tx)
	models, g := seoTestGateway(t, repo.AI)
	rbac := identity.NewRBACService(repo.RBAC, repo.User)
	// 只推进采用凭证时间，任务时钟和模型额度保持真实运行状态。
	now := time.Now()
	writer := writing.New(WritingDependencies(repo, models, rbac.EffectivePermissions, func() time.Time { return now }))
	ctx := t.Context()
	// uid 是本次测试共享模型额度的账号。
	const uid = uint64(72941)
	if err := tx.Create(&model.User{
		ID:       uid,
		Username: "writing-editor",
		Role:     "admin",
		Status:   1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	in := dto.WritingInput{
		Mode:            "seo",
		Scene:           "seo-page",
		Subject:         "海岬计划材料核对指南",
		ClientRequestID: uuid.NewString(),
		Budget:          1,
		SEO: dto.WritingSEO{
			Body: "本页介绍如何核对在职证明和工资记录。\n申请费用另见其他专题。",
		},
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
	// step 使用当前任务编号推进一次 SEO 调用。
	step := func(rev uint64) dto.WritingTask {
		result, err := writer.StepWriting(ctx, uid, start.TaskID, rev, "continue", 0)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	result := step(1)
	if result.State != "done" || result.Calls != 1 || result.SEO == nil || result.SEO.Suggestion == nil ||
		len(g.calls) != 1 || g.calls[0].PolicyOutput || !strings.Contains(g.calls[0].User, "申请费用另见其他专题") {
		t.Fatalf("生成 SEO 建议失败 %+v", result)
	}
	if _, err = writer.StepWriting(ctx, uid, start.TaskID, 1, "continue", 0); err != ai.ErrConflict {
		t.Fatal("旧版本推进", err)
	}
	proof, err := writer.VerifyWriting(ctx, uid, start.TaskID, 3, []string{"title", "description"})
	if err != nil {
		t.Fatal(err)
	}
	page := dto.UpdatePageRequest{
		AIAdoption:      &proof,
		Title:           in.Subject,
		Content:         "<p>本页介绍如何核对在职证明和工资记录。</p><p>申请费用另见其他专题。</p>",
		MetaTitle:       result.SEO.Suggestion.Title,
		MetaDescription: "不一致的搜索描述",
		Status:          "draft",
		PageType:        "default",
		Slug:            "writing-adoption",
	}
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("未拒绝替换搜索描述", err)
	}
	page.MetaDescription = result.SEO.Suggestion.Description
	// 模拟长时间校对后凭证已过期、原任务仍在。复验只换凭证，不能重跑模型。
	now = now.Add(16 * time.Minute)
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("过期凭证仍然可用", err)
	}
	renewed, err := writer.VerifyWriting(ctx, uid, start.TaskID, 3, proof.Fields)
	if err != nil || renewed.AdoptionRevision == proof.AdoptionRevision || len(g.calls) != 1 {
		t.Fatal("复验没有换发凭证或重复调用模型", err, len(g.calls))
	}
	if _, err := writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("换发后仍接受旧凭证", err)
	}
	page.AIAdoption = &renewed
	saved, err := writer.SaveWritingPage(ctx, uid, 0, page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.SaveWritingPage(ctx, uid, 0, page); err != ai.ErrConflict {
		t.Fatal("重复采用", err)
	}
	// 已打开的旧稿即便尚未扣费，原表单被他人修改后也必须停止。
	base, err := writer.WritingPageRevision(ctx, uid, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	existing := in
	existing.ClientRequestID = uuid.NewString()
	existing.PageID = saved.ID
	existing.BaseRevision = base["base_revision"].(string)
	existing.SEO.Title = saved.MetaTitle
	existing.SEO.Description = saved.MetaDescription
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
	// 纠错用同一账号占完余下的三次额度，后续 SEO 调用应先等待，再受日额度限制。
	cfg, err := models.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, _, err := models.CorrectionCall(ctx, uid, cfg.Version, "纠错", "普通文本", false, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.calls) != 4 || !g.calls[3].PolicyOutput {
		t.Fatal("纠错未使用对应的请求上限", len(g.calls))
	}
	for _, req := range g.calls {
		if req.Timeout != 120*time.Second {
			t.Fatal("模型时限错误")
		}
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
	models.limits = ai.Limits{} // 模拟下一分钟，日额度不得重置
	in.ClientRequestID = uuid.NewString()
	start, err = writer.StartWriting(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := step(1); got.State != "failed" || got.Calls != 0 || len(g.calls) != 4 || !strings.Contains(got.Reason, "今日额度") {
		t.Fatalf("超日额度仍发送 %+v", got)
	}
	// 纠错先占任务预算，再申请共享日额度。日额度已满时网关不应收到请求。
	reserved := 0
	_, tokens, err := models.CorrectionCall(ctx, uid, cfg.Version, "纠错", "普通文本", true, func() error {
		reserved++
		return nil
	})
	if !errors.Is(err, ai.ErrRateLimited) || reserved != 1 || tokens != 0 || len(g.calls) != 4 {
		t.Fatal("日额度耗尽时的任务预算或实际调用不符", reserved, tokens, len(g.calls), err)
	}
}

// TestCorrectionWithoutSEOSkillsMySQL 验证政策纠错只依赖模型配置和调用额度。
func TestCorrectionWithoutSEOSkillsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	models, gateway := seoTestGateway(t, repository.New(tx).AI)
	ctx := t.Context()
	cfg, err := models.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 使两项技能均无可用版本，两类纠错调用仍应使用纠错流程自己的提示词。
	if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key IN ?", writingSkillOrder).Error; err != nil {
		t.Fatal(err)
	}
	var reserved int
	// reserve 模拟纠错流程在每次外发前预占任务预算。
	reserve := func() error {
		reserved++
		return nil
	}
	for _, web := range []bool{true, false} {
		_, tokens, err := models.CorrectionCall(ctx, 72943, cfg.Version, "政策核查", "材料", web, reserve)
		if err != nil || web && tokens != 12 || !web && tokens != 0 {
			t.Fatalf("纠错网关调用失败 web=%v tokens=%d err=%v", web, tokens, err)
		}
	}
	if len(gateway.calls) != 2 || reserved != 2 {
		t.Fatal("纠错模型调用和任务计量不符", len(gateway.calls), reserved)
	}
	for _, req := range gateway.calls {
		if !req.PolicyOutput || req.System != "政策核查" || req.User != "材料" {
			t.Fatal("纠错请求混入了 SEO 技能")
		}
	}
}

func TestAICategoryPreviewMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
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
	repos := repository.New(tx)
	models, gateway := seoTestGateway(t, repos.AI)
	rbac := identity.NewRBACService(repos.RBAC, repos.User)
	writer := writing.New(WritingDependencies(repos, models, rbac.EffectivePermissions, time.Now))
	ctx := t.Context()
	editor := model.User{
		Username: "seo-adoption",
		Role:     "admin",
		Status:   1,
	}
	if err := tx.Create(&editor).Error; err != nil {
		t.Fatal(err)
	}
	var reads, locks int
	var lockErr error
	// 仅统计底稿查询，模型配置、权限和技能仍需各自复验。
	if err := tx.Callback().Query().Before("gorm:query").Register("test:adoption_read", func(q *gorm.DB) {
		if q.Statement.Table != "pages" {
			return
		}
		reads++
		if _, ok := q.Statement.Clauses["FOR"]; ok {
			locks++
			if lockErr != nil {
				q.AddError(lockErr)
			}
		}
	}); err != nil {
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
		// 只采用标题时，描述中未发送给模型的网址必须保留原值。
		previewDescription := page.MetaDescription
		if i == 0 {
			page.MetaDescription += " https://example.org/guide"
		}
		if err := tx.Create(&page).Error; err != nil {
			t.Fatal(err)
		}
		before, err := repos.Page.FindByID(page.ID)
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
			BaseRevision:    snapshot.Page(*before),
			Scene:           "seo-page",
			Mode:            "seo",
			Budget:          1,
			Subject:         page.Title,
			SEO: dto.WritingSEO{
				Title:       page.MetaTitle,
				Description: previewDescription,
				Body:        "本页介绍如何核对在职证明和工资记录。\n申请费用另见其他专题。",
			},
		}
		task, err := writer.StartWriting(ctx, editor.ID, input)
		if err != nil {
			t.Fatal(i, err)
		}
		// 最后一轮在模型调用期间停用 SEO 技能，返回的建议必须失效。
		if fields == nil {
			gateway.after = func() {
				if err := tx.Exec("UPDATE ai_skills SET active_version=0 WHERE skill_key='writing-seo'").Error; err != nil {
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
		if err != nil || result.State != "done" || result.SEO == nil || result.SEO.Suggestion == nil {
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
		if i == 0 {
			lockErr = errors.New("模拟页面加锁失败")
			if _, err := writer.SaveWritingPage(ctx, editor.ID, page.ID, req); !errors.Is(err, lockErr) {
				t.Fatal("行锁读取故障未原样返回", err)
			}
			lockErr = nil
			// 即使脱敏后相同，替换未采用的原始网址也应回滚页面和政策引用。
			changed := req
			changed.MetaDescription += "-other"
			if _, err := writer.SaveWritingPage(ctx, editor.ID, page.ID, changed); err != ai.ErrConflict {
				t.Fatal("未拒绝对原始网址的篡改", err)
			}
			current, err := repos.Page.FindByID(page.ID)
			if err != nil || snapshot.Page(*current) != input.BaseRevision {
				t.Fatal("采用失败后未回滚页面", err)
			}
			var unchanged model.PagePolicyRef
			if err := tx.First(&unchanged, ref.ID).Error; err != nil || unchanged.Stale {
				t.Fatal("采用失败后政策引用被标记过期", err)
			}
		}
		reads, locks = 0, 0
		saved, err := writer.SaveWritingPage(ctx, editor.ID, page.ID, req)
		if err != nil || saved.Title != before.Title || saved.Content != before.Content || saved.BodyDigest() != before.BodyDigest() ||
			saved.MetaTitle != req.MetaTitle || saved.MetaDescription != req.MetaDescription {
			t.Fatal(fields, err, saved)
		}
		if reads != 1 || locks != 1 {
			t.Fatalf("采用保存应只锁定读取一次页面，实际读取 %d 次，加锁 %d 次", reads, locks)
		}
		var current model.PagePolicyRef
		if err := tx.First(&current, ref.ID).Error; err != nil || !current.Stale || current.SavedDigest != ref.SavedDigest || current.BodyDigest != ref.BodyDigest {
			t.Fatal("采用 SEO 后应仅标记历史政策引用过期，保留原摘要", err, current)
		}
	}
}
