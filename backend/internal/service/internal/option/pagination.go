//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  选择器分页与项目回显字段
//
//  Date: 2026-12-23
//  Author: mixlinker

package option

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// defaultOptionsPerPage 沿用选择器接口未传每页数量时的返回上限。
const defaultOptionsPerPage = 500

// maxOptionsPerPage 限制单页可返回的选项数量。
const maxOptionsPerPage = 500

// Project 将项目转换为选择器和关联回显所需的最小字段。
func Project(p *model.Project) dto.ProjectOption {
	return dto.ProjectOption{
		ID:   p.ID,
		Slug: p.Slug,
		Name: p.Name,
	}
}

// Pagination 按选择器约定处理页码和每页数量。
func Pagination(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = defaultOptionsPerPage
	}
	if perPage > maxOptionsPerPage {
		perPage = maxOptionsPerPage
	}
	return page, perPage
}
