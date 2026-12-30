//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  全站检查的来源隔离、展示、跨类型查重和缓存回归
//
//  Date: 2026-12-29
//  Author: mixlinker

package workbenchseo

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
)

// TestCheckScopeAndRelations 验证同号记录可相互对照，筛选、翻页或权限收缩不混用结果。
func TestCheckScopeAndRelations(t *testing.T) {
	var cache Cache
	scope := repository.WorkbenchScope{
		Pages:    true,
		Projects: true,
	}
	site := Site{
		SiteName:       "青岚官网",
		SEODescription: "默认描述。",
	}
	// title 让同号新闻和项目标题重复，类目标题与二者相似。
	const title = "香港高才通2026年度申请条件详解"
	var sources []repository.WorkbenchSource
	for _, kind := range []string{"news", "category", "project"} {
		sources = append(sources, repository.WorkbenchSource{
			WorkbenchKey: dto.WorkbenchKey{
				Kind: kind,
				ID:   1,
			},
			Slug:        "a+b",
			Subject:     title,
			HasProjects: true,
		})
	}
	sources[0].Slug = "路径/a+b"
	sources[0].MetaDescription = "相同内容。"
	sources[1].Subject += "版"
	sources[1].Body = "相同内容"
	index := cache.check(site, scope, sources, false)
	if cache.check(site, scope, sources, false) != index || cache.check(site, scope, sources, true) == index {
		t.Fatal("筛选应复用检查，强制刷新应替换检查")
	}
	filter := repository.WorkbenchQuery{WorkbenchCheckFilter: dto.WorkbenchCheckFilter{
		Page:    9,
		PerPage: 1,
		FocusID: 1,
		Kinds:   []string{"page", "news"},
		Query:   "/pages/路径/a+b",
		Issues:  []string{"标题缺失", "标题重复"},
	}}
	result := index.Select(filter)
	if result.Total != 1 || result.Page != 1 || result.Summary.All != 3 ||
		result.Summary.Issues["标题重复"] != 2 || result.Summary.Issues["标题相似"] != 3 || result.Summary.Issues["描述重复"] != 2 {
		t.Fatal(result)
	}
	item := result.Items[0]
	if item.Path != "/pages/%E8%B7%AF%E5%BE%84/a%2Bb" || len(item.Related) != 2 ||
		item.Related[0].Kind != "category" || item.Related[1].Kind != "project" || item.Related[1].ID != item.ID {
		t.Fatal(item)
	}
	filter.FocusID, filter.Kinds, filter.Query, filter.Issues = 0, nil, "#1", nil
	last := index.Select(filter)
	if last.Total != 3 || last.Page != 3 || last.Items[0].Kind != "project" || !reflect.DeepEqual(last.Summary, result.Summary) {
		t.Fatal(last)
	}
	filter.FocusID = 1
	if got := index.Select(filter); got.Total != 1 || got.Items[0].Kind != "news" {
		t.Fatal(got)
	}
	restricted := cache.check(site, repository.WorkbenchScope{Pages: true}, sources[:1], false).Select(filter)
	if restricted.Summary.All != 1 || restricted.Summary.Issues["标题重复"] != 0 || len(restricted.Items[0].Related) != 0 {
		t.Fatal(restricted)
	}
	sources[1].HasProjects = false
	changed := cache.check(site, scope, sources, false).Select(filter)
	if changed.Summary.Issues["不收录"] != 1 || changed.Summary.Issues["标题相似"] != 0 || len(changed.Items[0].Related) != 1 {
		t.Fatal(changed)
	}
}

// TestCheckDisplayEdges 验证项目标题长度、概览截断、类目回退和首页缺失。
func TestCheckDisplayEdges(t *testing.T) {
	d := newDisplay(Site{SEODescription: "全站默认。"})
	src := repository.WorkbenchSource{
		WorkbenchKey: dto.WorkbenchKey{Kind: "project"},
		Subject:      strings.Repeat("字", 18) + "😀",
		Tagline:      "标语",
		Body:         "<p>" + strings.Repeat("甲", 121) + "</p>",
	}
	project := d.render(&src)
	if project.Title != src.Subject || project.Description != "标语。"+strings.Repeat("甲", 120)+"…" {
		t.Fatal(project)
	}
	src.Subject, src.Slug, src.Tagline, src.Body = "", "demo", "", ""
	if got := d.render(&src); got.Title != "demo" || !slices.Equal(got.Issues, []string{"描述缺失"}) {
		t.Fatal(got)
	}
	src.Kind, src.Subject, src.HasProjects = "category", "类目", true
	if got := d.render(&src); got.TitleSource != "类目名称" || got.DescriptionSource != "全站默认描述" ||
		!slices.Equal(got.Issues, []string{"全站回退", "内容回退"}) {
		t.Fatal(got)
	}
	home := newDisplay(Site{}).render(&repository.WorkbenchSource{
		WorkbenchKey: dto.WorkbenchKey{Kind: "home"},
	})
	if home.Subject != "首页" || !slices.Equal(home.Issues, []string{"标题缺失", "描述缺失"}) {
		t.Fatal(home)
	}
}
