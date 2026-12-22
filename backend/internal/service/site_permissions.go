//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  限定后台网站设置各权限可读取和更新的字段
//
//  Date: 2026-12-22
//  Author: mixlinker

package service

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
)

// ErrSiteForbidden 表示请求包含当前账号无权修改的设置。
var ErrSiteForbidden = errors.New("无权修改所提交的网站设置")

// ErrSiteFields 表示没有提交可更新的字段，或字段名、类型不符合网站配置契约。
var ErrSiteFields = errors.New("网站设置字段或类型无效")

// siteFields 同时定义读取投影和写入目标。新字段未明确分组前不会进入后台读写范围。
func (c *SiteConfig) siteFields() map[string]map[string]any {
	return map[string]map[string]any{
		"settings": {
			"site_name":            &c.SiteName,
			"site_logo":            &c.SiteLogo,
			"site_favicon":         &c.SiteFavicon,
			"hero_title":           &c.HeroTitle,
			"contact_phone":        &c.ContactPhone,
			"contact_phone_2":      &c.ContactPhone2,
			"contact_email":        &c.ContactEmail,
			"contact_address":      &c.ContactAddress,
			"contact_wechat":       &c.ContactWechat,
			"contact_wechat_mp":    &c.ContactWechatMP,
			"contact_wechat_video": &c.ContactWechatVideo,
			"copyright_text":       &c.CopyrightText,
			"icp_number":           &c.ICPNumber,
			"footer_tagline":       &c.FooterTagline,
		},
		"seo": {
			"seo_title":                &c.SeoTitle,
			"seo_description":          &c.SeoDescription,
			"seo_keywords":             &c.SeoKeywords,
			"og_image":                 &c.OgImage,
			"organization_name":        &c.OrganizationName,
			"organization_description": &c.OrganizationDescription,
			"organization_logo":        &c.OrganizationLogo,
			"organization_url":         &c.OrganizationURL,
			"same_as":                  &c.SameAs,
		},
		"integration": {
			"ga_tracking_id":   &c.GATrackingID,
			"baidu_tongji_id":  &c.BaiduTongjiID,
			"custom_head_code": &c.CustomHeadCode,
			"custom_body_code": &c.CustomBodyCode,
		},
		"notification": {
			"notification_email": &c.NotificationEmail,
		},
		"canonical": {
			"canonical_base": &c.CanonicalBase,
		},
	}
}

// GetAdminSiteConfig 只投影具备读权限的字段，分组共用当前网站修订号。
func (s *HomeConfigService) GetAdminSiteConfig(permissions []string) (map[string]any, error) {
	cfg, err := s.GetSiteConfig()
	if err != nil {
		return nil, err
	}
	return cfg.readableSiteFields(permissions), nil
}

// readableSiteFields 保留可读字段的显式空值，权限不足时整个键都不返回。
func (c *SiteConfig) readableSiteFields(permissions []string) map[string]any {
	out := map[string]any{
		"revision": c.Revision,
	}
	for module, fields := range c.siteFields() {
		if slices.Contains(permissions, module+":read") {
			maps.Copy(out, fields)
		}
	}
	return out
}

// SitePatch 保留已授权的提交值和原始字段集合，区分未提交与主动清空。
type SitePatch struct {
	// Values 仅包含本次填写的值，供请求入口校验邮箱和统计标识。
	Values SiteConfig
	// modules 记录提交的字段名及其分组，字段值相同时也要校验权限。
	modules map[string]string
}

// ParseSitePatch 先按精确字段名授权整批，再解码，避免大小写别名或旧表单覆盖受限字段。
func ParseSitePatch(fields map[string]json.RawMessage, permissions []string) (*SitePatch, error) {
	patch := &SitePatch{
		modules: make(map[string]string, len(fields)),
	}
	groups := patch.Values.siteFields()
	for module, targets := range groups {
		for key := range targets {
			if _, exists := fields[key]; !exists {
				continue
			}
			if !slices.Contains(permissions, module+":write") {
				return nil, ErrSiteForbidden
			}
			patch.modules[key] = module
		}
	}
	if len(fields) == 0 || len(patch.modules) != len(fields) {
		return nil, ErrSiteFields
	}
	for key, raw := range fields {
		if key != "same_as" {
			if string(raw) == "null" || json.Unmarshal(raw, groups[patch.modules[key]][key]) != nil {
				return nil, ErrSiteFields
			}
			continue
		}
		// 旧版表单可能原样提交未配置的 null，数组内部则只允许字符串。
		var urls []*string
		if json.Unmarshal(raw, &urls) != nil || slices.Contains(urls, nil) {
			return nil, ErrSiteFields
		}
		if urls != nil {
			patch.Values.SameAs = make([]string, len(urls))
			for i, url := range urls {
				patch.Values.SameAs[i] = *url
			}
		}
	}
	return patch, nil
}

// merged 在当前配置的副本上替换提交字段，未提交字段与原始审计快照均保持不变。
func (p *SitePatch) merged(current *SiteConfig) *SiteConfig {
	input := *current
	input.Revision = p.Values.Revision
	from, to := p.Values.siteFields(), input.siteFields()
	for key, module := range p.modules {
		if key == "same_as" {
			input.SameAs = p.Values.SameAs
		} else {
			*to[module][key].(*string) = *from[module][key].(*string)
		}
	}
	return &input
}

// PatchSiteConfig 按读取时的完整快照提交一次局部修改，冲突时整批拒绝。
func (s *HomeConfigService) PatchSiteConfig(patch *SitePatch, actor uint64) (uint64, error) {
	current, row, err := s.readSite()
	if err != nil {
		return 0, err
	}
	input := patch.merged(current)
	if err := s.saveSiteConfig(input, current, row, actor); err != nil {
		return 0, err
	}
	return input.Revision, nil
}
