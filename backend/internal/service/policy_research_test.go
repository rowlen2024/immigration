package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

func TestPolicyResearchExcerpt(t *testing.T) {
	scope := examplePolicy().Scope
	if policyModelExcerpt("第 111 页", "11", scope) != "" {
		t.Fatal("重叠定位词不能确定章节")
	}
	if policyModelExcerpt("联络 contact@example.org\n网站导航", "", scope) != "" {
		t.Fatal("无关段落不能作为默认候选")
	}
	for _, raw := range []string{
		"第一章 申请条件\n第二章 申请条件",
		"申请条件和申请条件分别列示",
		strings.Repeat("说明文字", sourceCharacters) + "\n申请条件与申请条件",
		"官方联络 contact@example.org 申请条件\n申请条件",
		"申请  条件\n申请\t条件",
	} {
		anchor := "申请条件"
		if strings.Contains(raw, "\t") {
			anchor = "申请 条件"
		}
		if policyModelExcerpt(raw, anchor, scope) != "" {
			t.Fatal("重复定位词不能确定章节")
		}
	}
	material := policyModelExcerpt("联络 contact@example.org\n申请\t条件\n申请人须提交材料。", "申请 条件", scope)
	if !strings.Contains(material, "提交材料") || strings.Contains(material, "@") {
		t.Fatal("无法安全定位表格正文")
	}
}

func TestPolicyResearchCannotUseOnlyTitle(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	now := time.Now()
	row := model.PolicySource{ID: 1, Title: "申请延期指南", Enabled: true, Revision: 2, URL: testPolicyURL,
		Status: "baseline", AttemptedAt: &now, CheckedAt: &now, IntervalHours: 24, Material: "首页\n申请延期指南\n其他内容"}
	terms := []string{"申请", "延期"}
	if id, _, _ := envPolicySettings().researchMatch(terms, []model.PolicySource{row}, now); id != 0 {
		t.Fatal("标题或导航不能单独支持正文")
	}
	other := row
	other.Material = "EB-50 和 PROPER 手册"
	if id, _, _ := envPolicySettings().researchMatch([]string{"EB5", "PR"}, []model.PolicySource{other}, now); id != 0 {
		t.Fatal("型号或单词内部字母不应匹配")
	}
	row.Material += "\n延期申请应当提交证明。"
	id, rev, excerpt := envPolicySettings().researchMatch(terms, []model.PolicySource{row}, now)
	if id != row.ID || rev != row.Revision || excerpt != "延期申请应当提交证明。" {
		t.Fatal("未选中实际匹配的段落")
	}
	if id, _, _ := envPolicySettings().researchMatch(terms, []model.PolicySource{row}, now.Add(30*24*time.Hour)); id != 0 {
		t.Fatal("过时来源在候选中")
	}
	row.Enabled = false
	if id, _, _ := envPolicySettings().researchMatch(terms, []model.PolicySource{row}, now); id != 0 {
		t.Fatal("停用来源在候选中")
	}
}

// 串行复现检索与写入间来源被修改或重建的时序，确认旧任务不重建旧摘录。
func TestPolicyResearchMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx).Policies
	svc := NewPolicyService(repo)
	ctx := t.Context()
	now := time.Now().UTC().Add(-time.Minute)
	src := model.PolicySource{URL: testPolicyURL + "research-proof", Enabled: true, Revision: 1, Title: "公开指引",
		IntervalHours: 24, AttemptedAt: &now, CheckedAt: &now, NextCheckAt: now, Material: "延期申请应当提交证明。", Status: "baseline"}
	t.Setenv("AI_POLICY_SOURCE_URLS", src.URL)
	if err := repo.AddSource(&src); err != nil {
		t.Fatal(err)
	}
	fingerprint := uuid.NewString()
	note := func() error {
		return repo.NoteResearch(&model.PolicyResearch{SourceID: src.ID, SourceRevision: 1, Excerpt: src.Material,
			Fingerprint: fingerprint, Question: "申请 · 延期", Occurrences: 1, UpdatedAt: now})
	}
	for i := 0; i < 2; i++ {
		if err := note(); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.Research(ctx, 1, 20)
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("待补队列长度 %d %v", len(list.Items), err)
	}
	if board, err := svc.Knowledge(ctx, "", 1, 20); err != nil || int64(board.Missing) != list.Total {
		t.Fatalf("缺证汇总 %d 与队列总数 %d 不符，错误 %v", board.Missing, list.Total, err)
	}
	got := list.Items[0]
	if got.SourceID != src.ID || got.SourceTitle != src.Title || got.Excerpt != src.Material || got.Occurrences != 2 {
		t.Fatal("没有正确关联核验材料", got)
	}
	stale := now.Add(-30 * 24 * time.Hour)
	if err := tx.Model(&src).Updates(map[string]any{"attempted_at": stale, "checked_at": stale}).Error; err != nil {
		t.Fatal(err)
	}
	list, err = svc.Research(ctx, 1, 20)
	if err != nil || len(list.Items) != 1 || list.Items[0].Excerpt != "" || list.Items[0].SourceID != 0 {
		t.Fatal("失效材料仍可供提取", err)
	}
	if err := tx.Model(&src).Update("revision", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err := note(); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("旧修订未被拒绝", err)
	}
	if err := svc.ResolveResearch(ctx, got.ID, got.Occurrences); err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&src).Error; err != nil {
		t.Fatal(err)
	}
	if err := note(); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("旧来源未被拒绝", err)
	}
	list, err = svc.Research(ctx, 1, 20)
	if err != nil || list.Total != 0 {
		t.Fatal("旧待办被重新打开", err)
	}
	if board, err := svc.Knowledge(ctx, "", 1, 20); err != nil || board.Missing != 0 {
		t.Fatalf("已解决的缺证仍被统计，数量 %d，错误 %v", board.Missing, err)
	}
}
