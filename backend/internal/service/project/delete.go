//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目级联删除事务及首页引用收集
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
)

// deleteProject 在删除关联对象前读取首页引用，只有提交成功后调用方才能清理首页。
func deleteProject(repo *repository.Repository, id uint64) (homepage.DeletedFeaturedRefs, error) {
	deleted := homepage.DeletedFeaturedRefs{ProjectID: id}
	err := repo.Tx(func(tx *repository.Repository) error {
		cases, _, err := tx.Case.FindAll(repository.CaseFilter{ProjectID: &id})
		if err != nil {
			return err
		}
		for _, c := range cases {
			deleted.CaseIDs = append(deleted.CaseIDs, c.ID)
		}
		testimonials, _, err := tx.Testimonial.FindAll(repository.TestimonialFilter{ProjectID: &id})
		if err != nil {
			return err
		}
		for _, item := range testimonials {
			deleted.TestimonialIDs = append(deleted.TestimonialIDs, item.ID)
		}
		if err := cascadeDeleteResources(tx, id); err != nil {
			return err
		}
		return tx.Project.Delete(id)
	})
	return deleted, err
}

// cascadeDeleteResources 在项目删除事务中按原顺序清理项目关联。
func cascadeDeleteResources(repo *repository.Repository, id uint64) error {
	for _, remove := range []func(uint64) error{
		repo.Requirement.DeleteByProjectID,
		repo.CostItem.DeleteByProjectID,
		repo.TimelinePhase.DeleteByProjectID,
		repo.Milestone.DeleteByProjectID,
		repo.ProjectAdvantage.DeleteByProjectID,
		repo.CompareConfig.DeleteByProjectID,
		repo.Project.DeleteNewsByProjectID,
		repo.Case.DeleteByProjectID,
		repo.Testimonial.DeleteByProjectID,
		repo.FAQ.DeleteByProjectID,
	} {
		if err := remove(id); err != nil {
			return err
		}
	}
	return nil
}
