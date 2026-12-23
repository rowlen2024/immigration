//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  导航仓储测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"mygo-immigration/backend/internal/model"
)

// NavigationRepo 模拟导航仓储，供多个模块的关联行为测试使用。
type NavigationRepo struct {
	// Items 保存导航测试数据。
	Items []model.Navigation
}

// FindAllActiveByPosition 模拟按位置读取已启用的导航。
func (f NavigationRepo) FindAllActiveByPosition(string) ([]model.Navigation, error) {
	return append([]model.Navigation(nil), f.Items...), nil
}

// FindAll 返回后台导航列表副本。
func (f NavigationRepo) FindAll() ([]model.Navigation, error) {
	return append([]model.Navigation(nil), f.Items...), nil
}

// CountByProjectID 模拟统计项目对应的导航引用。
func (NavigationRepo) CountByProjectID(uint64) (int64, error) { return 0, nil }

// CountByPageID 模拟统计页面对应的导航引用。
func (NavigationRepo) CountByPageID(uint64) (int64, error) { return 0, nil }

// FindAllActive 禁止按位置读取导航的测试回退到全量查询。
func (NavigationRepo) FindAllActive() ([]model.Navigation, error) {
	panic("不应查询所有启用的导航")
}

// FindByID 禁止导航树在遍历期间逐个查询节点。
func (NavigationRepo) FindByID(uint64) (*model.Navigation, error) {
	panic("不应单独查询导航项")
}

// FindByParentID 禁止按父节点重新查询已有导航树。
func (NavigationRepo) FindByParentID(uint64) ([]model.Navigation, error) {
	panic("不应按父节点重新查询导航项")
}

// HasChildren 禁止只读场景发出删除前检查。
func (NavigationRepo) HasChildren(uint64) (bool, error) {
	panic("不应检查删除条件")
}

// Create 禁止只读用例新增导航。
func (NavigationRepo) Create(*model.Navigation) error {
	panic("不应新增导航项")
}

// Update 禁止只读用例修改导航。
func (NavigationRepo) Update(*model.Navigation) error {
	panic("不应修改导航项")
}

// Delete 禁止只读用例删除导航。
func (NavigationRepo) Delete(uint64) error {
	panic("不应删除导航项")
}
