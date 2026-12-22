package service

import (
	"encoding/json"
	"fmt"

	"mygo-immigration/backend/internal/service/homepage"
)

// ErrInvalidHomeSection 供 HTTP 处理器识别区块输入错误。
var ErrInvalidHomeSection = homepage.ErrInvalidHomeSection

// Update 只提交已通过整批校验的首页区块。
func (s *HomeConfigService) Update(configs map[string]json.RawMessage) error {
	sections, err := homepage.Prepare(configs, s.checkFeaturedIDs)
	if err != nil {
		return err
	}
	return s.repo.SaveHomeSections(sections)
}

// checkFeaturedIDs 在后台可选范围内按类型检查精选引用。
func (s *HomeConfigService) checkFeaturedIDs(kind string, ids []uint64) error {
	// 后台允许保留下架项目。仓储用主键 IN 查询，每个 ID 最多命中一行。
	var count int
	switch kind {
	case "project":
		rows, err := s.projectRepo.FindByIDsLight(ids)
		if err != nil {
			return err
		}
		count = len(rows)
	case "case":
		rows, err := s.caseRepo.FindByIDs(ids, false)
		if err != nil {
			return err
		}
		count = len(rows)
	case "testimonial":
		rows, err := s.testimonialRepo.FindByIDs(ids)
		if err != nil {
			return err
		}
		count = len(rows)
	}
	if count != len(ids) {
		return fmt.Errorf("%w，所选内容不存在或已删除", ErrInvalidHomeSection)
	}
	return nil
}
