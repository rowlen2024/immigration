//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  首页、项目与导航共用的项目链接可见性
//
//  Date: 2026-12-23
//  Author: mixlinker

package projectlink

import (
	"net/url"
	"path"
	"strings"

	"mygo-immigration/backend/internal/model"
)

// Visible 判断项目能否出现在官网链接和展示卡片中。
func Visible(p *model.Project) bool {
	return p != nil && p.Status == 1 && !p.DeletedAt.Valid
}

// SlugReader 只读取核对公开项目路径所需的轻量记录。
type SlugReader interface {
	// FindBySlugsLight 按路径读取项目，包含尚未发布的项目。
	FindBySlugsLight(slugs []string) ([]model.Project, error)
}

// PublishedSlugs 按官网可见范围筛选地址，后台和咨询通知的底层查询仍可读取历史项目。
func PublishedSlugs(repo SlugReader, slugs []string) (map[string]bool, error) {
	visible := make(map[string]bool)
	if len(slugs) == 0 {
		return visible, nil
	}
	projects, err := repo.FindBySlugsLight(slugs)
	if err != nil {
		return nil, err
	}
	for i := range projects {
		if Visible(&projects[i]) {
			visible[projects[i].Slug] = true
		}
	}
	return visible, nil
}

// Slug 从自定义链接提取项目路径。首页轮播和自定义导航也可直接填写项目路径，类目与总览不对应单个项目。
func Slug(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	slug, ok := strings.CutPrefix(path.Clean(u.Path), "/projects/")
	if !ok || strings.Contains(slug, "/") {
		return ""
	}
	return slug
}
