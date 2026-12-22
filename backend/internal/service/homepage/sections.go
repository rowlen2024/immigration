//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  校验首页七区块并提取需要保存的原始配置
//
//  Date: 2026-12-22
//  Author: mixlinker

package homepage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"mygo-immigration/backend/internal/model"
)

// HeroSlide 表示首页轮播项。
type HeroSlide struct {
	// Title 是展示标题。
	Title string `json:"title"`
	// Desc 是轮播说明。
	Desc string `json:"desc"`
	// ProjectSlug 是关联项目的路径标识。
	ProjectSlug string `json:"project_slug"`
	// Gradient 是轮播背景渐变。
	Gradient string `json:"gradient"`
	// Image 是配置的原图地址。
	Image string `json:"image"`
	// Link 是跳转地址。
	Link string `json:"link"`

	// ImageVariants 是图片变体，仅供展示，不写入首页配置。
	ImageVariants map[string]model.ImageVariantInfo `json:"image_variants,omitempty"`
}

// TrustItem 表示首页信任数据。
type TrustItem struct {
	// Number 是展示的数字及其单位。
	Number string `json:"number"`
	// Label 是数字的含义。
	Label string `json:"label"`
}

// AdvantageItem 表示首页优势卡片。
type AdvantageItem struct {
	// Icon 是图标名称或旧版表情。
	Icon string `json:"icon"`
	// IconType 是图标类型，旧版表情保留空值。
	IconType string `json:"icon_type"`
	// Title 是展示标题。
	Title string `json:"title"`
	// Description 是优势说明。
	Description string `json:"description"`
}

// AdvantageSectionConfig 表示首页优势区的标题和图片。
type AdvantageSectionConfig struct {
	// SectionTitle 是区块标题。
	SectionTitle string `json:"section_title"`
	// SectionSubtitle 是区块副标题。
	SectionSubtitle string `json:"section_subtitle"`
	// Image 是配置的原图地址。
	Image string `json:"image"`

	// ImageVariants 是图片变体，仅供展示，不写入首页配置。
	ImageVariants map[string]model.ImageVariantInfo `json:"image_variants,omitempty"`
}

// ErrInvalidHomeSection 表示输入越过首页七区块范围或不符合区块格式。
var ErrInvalidHomeSection = errors.New("首页区块配置无效")

// 与公开首页版本查询共用。不能从请求或 home_configs 表推导授权范围。
var homeSectionKeys = []string{
	"hero_slides", "advantage_items", "advantage_section", "hero_trust",
	"project_showcase", "case_showcase", "testimonial_showcase",
}

// Keys 向公开版本查询返回相同的区块范围，调用方不能改写授权清单。
func Keys() []string { return slices.Clone(homeSectionKeys) }

// CheckFeatured 在当前仓储内核实所有指定的精选记录是否存在。
type CheckFeatured func(kind string, ids []uint64) error

// Prepare 在事务写入之前校验整批输入，剔除读取时派生的展示数据。
func Prepare(configs map[string]json.RawMessage, check CheckFeatured) (map[string]json.RawMessage, error) {
	if len(configs) == 0 {
		return nil, ErrInvalidHomeSection
	}
	for key := range configs {
		if !slices.Contains(homeSectionKeys, key) {
			return nil, ErrInvalidHomeSection
		}
	}
	sections := make(map[string]json.RawMessage, len(configs))
	for _, key := range homeSectionKeys {
		raw, ok := configs[key]
		if !ok {
			continue
		}
		value, err := homeSection(key, raw, check)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		sections[key] = value
	}
	return sections, nil
}

// decodeSection 检查首页允许保存的结构，拒绝未知字段和显式空值。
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

// DecodeItems 解析提交或已存的首页数组。允许清空，拒绝将 null 元素静默转成空白卡片。
func DecodeItems[T any](raw json.RawMessage) ([]T, error) {
	var entries []*T
	if err := decodeSection(raw, &entries); err != nil {
		return nil, err
	}
	items := make([]T, len(entries))
	for i, item := range entries {
		if item == nil {
			return nil, ErrInvalidHomeSection
		}
		items[i] = *item
	}
	return items, nil
}

// homeItems 保存已通过数组结构校验的卡片，并剔除只供展示的字段。
func homeItems[T any](raw json.RawMessage, prepare func(*T)) (json.RawMessage, error) {
	items, err := DecodeItems[T](raw)
	if err != nil {
		return nil, err
	}
	if prepare != nil {
		for i := range items {
			prepare(&items[i])
		}
	}
	return json.Marshal(items)
}

// DecodeAdvantageSection 读取优势区的可编辑字段，展示图片变体在读取时按当前图片派生。
func DecodeAdvantageSection(raw json.RawMessage) (*AdvantageSectionConfig, error) {
	var section AdvantageSectionConfig
	if err := decodeSection(raw, &section); err != nil {
		return nil, err
	}
	section.ImageVariants = nil
	return &section, nil
}

// homeSection 按已确认的键选择对应的输入类型。
func homeSection(key string, raw json.RawMessage, check CheckFeatured) (json.RawMessage, error) {
	switch key {
	case "hero_slides":
		return homeItems(raw, func(slide *HeroSlide) { slide.ImageVariants = nil })
	case "advantage_items":
		return homeItems[AdvantageItem](raw, nil)
	case "hero_trust":
		return homeItems[TrustItem](raw, nil)
	case "advantage_section":
		section, err := DecodeAdvantageSection(raw)
		if err != nil {
			return nil, err
		}
		return json.Marshal(section)
	case "project_showcase":
		return showcase(check, raw, "project")
	case "case_showcase":
		return showcase(check, raw, "case")
	case "testimonial_showcase":
		return showcase(check, raw, "testimonial")
	default:
		return nil, ErrInvalidHomeSection
	}
}

// 展示区只保存标题与有序 ID。兼容旧表单回传的展示对象及旧版项目 slug。
func showcase(check CheckFeatured, raw json.RawMessage, kind string) (json.RawMessage, error) {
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
	if err := json.Unmarshal(fields[idKey], &ids); err != nil {
		return nil, ErrInvalidHomeSection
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
	if err := ValidateFeaturedIDs(ids); err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		if err := check(kind, ids); err != nil {
			return nil, err
		}
	}
	return json.Marshal(fields)
}

// ValidateFeaturedIDs 按精选区块的存储格式检查有序 ID，区分明确清空的空数组和缺失或为空值的字段。
func ValidateFeaturedIDs(ids []uint64) error {
	if ids == nil {
		return ErrInvalidHomeSection
	}
	seen := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			return ErrInvalidHomeSection
		}
		seen[id] = true
	}
	return nil
}
