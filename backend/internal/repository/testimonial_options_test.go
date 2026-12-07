//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证评价选项的关联项目查询、筛选与分页。
//
//  Date: 2026-12-04
//  Author: mixlinker

package repository

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/model"
)

// TestTestimonialOptionsSQL 验证项目名称来自左连接且分页沿用评价排序。
func TestTestimonialOptionsSQL(t *testing.T) {
	db, recorder := newDryRunDB(t)
	repo := &TestimonialRepo{
		db: db,
	}
	if _, _, err := repo.FindOptions(TestimonialFilter{
		Nickname: "客户",
		Page:     2,
		PerPage:  20,
	}); err != nil {
		t.Fatal(err)
	}
	query := lastSQL(t, recorder)
	for _, fragment := range []string{
		"left join projects on projects.id = testimonials.project_id and projects.deleted_at is null",
		"coalesce(projects.name, '') as project_name",
		"nickname like '%客户%'",
		"order by testimonials.sort_order asc, testimonials.id asc",
		"limit 20 offset 20",
	} {
		if !strings.Contains(query, fragment) {
			t.Fatalf("评价选项 SQL 缺少 %q: %s", fragment, query)
		}
	}
}

// TestTestimonialOptionsMySQL 验证真实查询返回项目名称，并保留未关联项目的评价。
func TestTestimonialOptionsMySQL(t *testing.T) {
	db, err := database.InitMySQL(repositoryTestConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	prefix := fmt.Sprintf("testimonial_options_%d", time.Now().UnixNano())
	project := model.Project{
		Name: "评价关联项目",
		Slug: prefix,
	}
	if err := tx.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	items := []model.Testimonial{
		{
			ProjectID: &project.ID,
			Nickname:  prefix,
			Rating:    5,
			SortOrder: 1,
		},
		{
			Nickname:  prefix,
			Rating:    4,
			SortOrder: 2,
		},
	}
	if err := tx.Create(&items).Error; err != nil {
		t.Fatal(err)
	}
	repo := &TestimonialRepo{
		db: tx,
	}
	first, total, err := repo.FindOptions(TestimonialFilter{
		Nickname: prefix,
		Page:     1,
		PerPage:  1,
	})
	if err != nil || total != 2 || len(first) != 1 || first[0].ProjectName != project.Name {
		t.Fatalf("项目名称或分页结果不正确: items=%#v total=%d err=%v", first, total, err)
	}
	second, total, err := repo.FindOptions(TestimonialFilter{
		Nickname: prefix,
		Page:     2,
		PerPage:  1,
	})
	if err != nil || total != 2 || len(second) != 1 || second[0].ID != items[1].ID || second[0].ProjectName != "" {
		t.Fatalf("未关联项目的评价未正确保留: items=%#v total=%d err=%v", second, total, err)
	}
}
