package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

var ErrInvalidHomeSection = errors.New("首页区块配置无效")

// 与公开首页版本查询共用。不能从请求或 home_configs 表推导授权范围。
var homeSectionKeys = []string{
	"hero_slides", "advantage_items", "advantage_section", "hero_trust",
	"project_showcase", "case_showcase", "testimonial_showcase",
}

func (s *HomeConfigService) Update(configs map[string]json.RawMessage) error {
	if len(configs) == 0 {
		return ErrInvalidHomeSection
	}
	for key := range configs {
		if !slices.Contains(homeSectionKeys, key) {
			return ErrInvalidHomeSection
		}
	}
	sections := make(map[string]json.RawMessage, len(configs))
	for _, key := range homeSectionKeys {
		raw, ok := configs[key]
		if !ok {
			continue
		}
		value, err := s.homeSection(key, raw)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		sections[key] = value
	}
	return s.repo.SaveHomeSections(sections)
}

func decodeSection(raw json.RawMessage, out any) error {
	if !json.Valid(raw) || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return ErrInvalidHomeSection
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return ErrInvalidHomeSection
	}
	return nil
}

// 允许清空数组。null 元素不能被静默转成空白卡片。
func homeItems[T any](raw json.RawMessage, prepare func(*T)) (json.RawMessage, error) {
	var items []*T
	if err := decodeSection(raw, &items); err != nil {
		return nil, err
	}
	for _, item := range items {
		if item == nil {
			return nil, ErrInvalidHomeSection
		}
		if prepare != nil {
			prepare(item)
		}
	}
	return json.Marshal(items)
}

func (s *HomeConfigService) homeSection(key string, raw json.RawMessage) (json.RawMessage, error) {
	switch key {
	case "hero_slides":
		return homeItems(raw, func(slide *HeroSlide) { slide.ImageVariants = nil })
	case "advantage_items":
		return homeItems[AdvantageItem](raw, nil)
	case "hero_trust":
		return homeItems[TrustItem](raw, nil)
	case "advantage_section":
		var section AdvantageSectionConfig
		if err := decodeSection(raw, &section); err != nil {
			return nil, err
		}
		section.ImageVariants = nil
		return json.Marshal(section)
	case "project_showcase":
		return s.showcase(raw, "project")
	case "case_showcase":
		return s.showcase(raw, "case")
	case "testimonial_showcase":
		return s.showcase(raw, "testimonial")
	default:
		return nil, ErrInvalidHomeSection
	}
}

// 展示区只保存标题与有序 ID。兼容旧表单回传的展示对象及旧版项目 slug。
func (s *HomeConfigService) showcase(raw json.RawMessage, kind string) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, ErrInvalidHomeSection
	}
	idKey := "featured_" + kind + "_ids"
	delete(fields, "featured_"+kind+"s")
	if kind == "project" {
		delete(fields, "featured_slugs")
	}
	var ids []uint64
	if err := decodeSection(fields[idKey], &ids); err != nil {
		return nil, err
	}
	for key, value := range fields {
		if key == idKey {
			continue
		}
		var text string
		if (key != "section_title" && key != "section_subtitle") || decodeSection(value, &text) != nil {
			return nil, ErrInvalidHomeSection
		}
	}
	seen := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			return nil, ErrInvalidHomeSection
		}
		seen[id] = true
	}
	if len(ids) > 0 {
		if err := s.checkFeaturedIDs(kind, ids); err != nil {
			return nil, err
		}
	}
	return json.Marshal(fields)
}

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
