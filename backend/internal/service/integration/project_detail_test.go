//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  公开项目详情、评价响应与查询列回归
//
//  Date: 2026-12-29
//  Author: mixlinker

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/servicetest"
)

// detailQueries 仅在公开查询期间记录实际执行的语句。
type detailQueries struct {
	// Interface 复用原有日志级别和非查询日志方法。
	logger.Interface
	// t 用于报告加载了整行数据的语句。
	t *testing.T
}

// Trace 核对真实预加载查询，计数查询的 COUNT(*) 不会读取整行。
func (q detailQueries) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	if strings.Contains(strings.ReplaceAll(strings.ToUpper(sql), "COUNT(*)", ""), "*") {
		q.t.Errorf("公开详情或评价未明确选列：%s", sql)
	}
}

// checkPublicKeys 按序列化后的实际键集合核对公开字段白名单。
func checkPublicKeys(t *testing.T, value any, names string) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(names)
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(object)); !slices.Equal(got, want) {
		t.Fatalf("%T 的公开字段为 %v，期望 %v", value, got, want)
	}
}

// TestPublicDetailFieldsMySQL 验证主表、全部子项、空关联及评价的两种排序。
func TestPublicDetailFieldsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	slug := fmt.Sprintf("detail-%d", time.Now().UnixNano())
	peer := model.Project{
		Name: "空关联",
		Slug: slug + "-peer",
	}
	if err := tx.Create(&peer).Error; err != nil {
		t.Fatal(err)
	}
	amount := 120.5
	p := model.Project{
		Name:            "完整详情",
		Slug:            slug,
		PolicyText:      "政策正文",
		InvestmentValue: &amount,
		Requirements: []model.Requirement{
			{Label: "甲"},
			{Label: "乙"},
		},
		CostItems: []model.CostItem{{
			Name:        "费用",
			AmountValue: &amount,
			Note:        "备注",
		}},
		TimelinePhases: []model.TimelinePhase{
			{Title: "先"},
			{Title: "后"},
		},
		Milestones: []model.Milestone{{Title: "历史节点"}},
		Advantages: []model.ProjectAdvantage{{Title: "优势"}},
		FAQs: []model.FAQ{{
			Question: "问题",
			Answer:   "答案",
		}},
		Cases: []model.Case{{
			Name:    "案例",
			Slug:    slug + "-case",
			Content: "<p>摘要</p>",
		}},
		Testimonials: []model.Testimonial{
			{
				Nickname: "第一位",
				Content:  "评价一",
			},
			{
				Nickname: "第二位",
				Content:  "评价二",
			},
		},
		News: []model.Page{{
			Slug:   slug + "-news",
			Title:  "资讯",
			Status: "published",
		}},
		CompareConfig: &model.CompareConfig{
			CompareWith:   []byte(fmt.Sprintf(`["%s","%s"]`, slug, peer.Slug)),
			CompareFields: []byte(`["country"]`),
		},
	}
	if err := tx.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	db := tx.Session(&gorm.Session{Logger: detailQueries{
		Interface: tx.Logger,
		t:         t,
	}})
	svc := service.New(repository.New(db), &config.Config{})
	// mainFields 是无图片变体和关联时的主表字段。
	const mainFields = "id name slug country flag_emoji tagline investment_amount investment_value investment_currency processing_period target_crowd overview_title overview_text policy_title policy_text costs_total costs_note cta_text hero_title hero_desc hero_gradient cover_image sort_order is_pinned status created_at updated_at"
	empty, err := svc.Project.GetBySlug(peer.Slug)
	if err != nil {
		t.Fatal(err)
	}
	checkPublicKeys(t, empty, mainFields)
	detail, err := svc.Project.GetBySlug(slug)
	if err != nil {
		t.Fatal(err)
	}
	checkPublicKeys(t, detail, mainFields+" requirements cost_items timeline_phases milestones advantages faqs cases testimonials news compare_config")
	// common 是带排序值的子项公共字段。
	const common = "id project_id sort_order created_at updated_at "
	// review 是详情与列表共用的无头像变体评价字段。
	const review = common + "avatar_url nickname rating content"
	checkPublicKeys(t, detail.Requirements[0], common+"label is_required")
	checkPublicKeys(t, detail.CostItems[0], common+"name amount amount_value amount_currency note")
	checkPublicKeys(t, detail.TimelinePhases[0], common+"phase_number phase_name duration title description")
	checkPublicKeys(t, detail.Milestones[0], common+"title description")
	checkPublicKeys(t, detail.Advantages[0], common+"icon icon_type title description")
	checkPublicKeys(t, detail.FAQs[0], common+"question answer is_global")
	checkPublicKeys(t, detail.Cases[0], "id slug name country_from photo_url summary investment_amount processing_period")
	checkPublicKeys(t, detail.Testimonials[0], review)
	checkPublicKeys(t, detail.News[0], "id title slug cover_image created_at")
	checkPublicKeys(t, detail.CompareConfig, "id project_id compare_with compare_fields created_at updated_at")
	if detail.PolicyText != p.PolicyText || detail.InvestmentValue == nil || *detail.InvestmentValue != amount ||
		detail.CostItems[0].AmountValue == nil || *detail.CostItems[0].AmountValue != amount || detail.CostItems[0].Note != "备注" ||
		detail.Requirements[0].Label != "乙" || detail.TimelinePhases[0].Title != "先" || detail.Milestones[0].Title != "历史节点" ||
		detail.Advantages[0].Title != "优势" || detail.FAQs[0].Answer != "答案" || detail.Cases[0].Summary != "摘要" ||
		detail.Testimonials[0].Nickname != "第二位" || detail.News[0].Title != "资讯" || detail.CompareConfig.ProjectID != p.ID {
		t.Fatalf("公开详情字段或同序排列有误：%+v", detail)
	}
	reviews, total, err := svc.Testimonial.ListPublic(dto.TestimonialListRequest{
		ProjectID: &p.ID,
		PaginationRequest: dto.PaginationRequest{
			Page:    1,
			PerPage: 1,
		},
	})
	if err != nil || total != 2 || len(reviews) != 1 || reviews[0].Content != "评价一" || reviews[0].CreatedAt.IsZero() {
		t.Fatalf("公开评价分页有误：%v %d %v", reviews, total, err)
	}
	checkPublicKeys(t, reviews[0], review)
}
