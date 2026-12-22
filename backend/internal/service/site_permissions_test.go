//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证网站设置分组的授权、投影和局部合并
//
//  Date: 2026-12-22
//  Author: mixlinker

package service

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// TestSiteFieldRoundTrip 以 DTO 的实际标签核对每个读写目标，防止字段指针错接或新增字段漏分组。
func TestSiteFieldRoundTrip(t *testing.T) {
	// fields 按 HTTP 层使用的 JSON 键取值，便于验证结构体与后台投影一致。
	fields := func(value any) map[string]json.RawMessage {
		t.Helper()
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	data := fields(SiteConfig{})
	delete(data, "revision")
	for key := range data {
		data[key] = json.RawMessage(`"` + key + `"`)
	}
	data["same_as"] = json.RawMessage(`["first","second"]`)
	data["notification_email"] = json.RawMessage(`"ops@example.com"`)
	data["ga_tracking_id"] = json.RawMessage(`"G-X1234"`)
	data["baidu_tongji_id"] = json.RawMessage(`"X1234"`)
	writers := []string{"settings:write", "seo:write", "integration:write", "notification:write", "canonical:write"}
	patch, err := ParseSitePatch(data, writers)
	if err != nil {
		t.Fatal(err)
	}
	patch.Values.Revision = 8
	before := DefaultSiteConfig()
	before.SameAs = []string{"old"}
	merged := patch.merged(before)
	if before.SameAs[0] != "old" {
		t.Fatal("合并改变了审计使用的原始快照")
	}
	data["revision"] = json.RawMessage("8")
	if !reflect.DeepEqual(fields(merged), data) {
		t.Fatal("字段与实际 DTO 标签不匹配")
	}
	readers := []string{"settings:read", "seo:read", "integration:read", "notification:read", "canonical:read"}
	if !reflect.DeepEqual(fields(merged.readableSiteFields(readers)), data) {
		t.Fatal("完整读取投影与保存值不符")
	}
	if values := merged.readableSiteFields(writers); len(values) != 1 || values["revision"] != uint64(8) {
		t.Fatal("写权限不能包含读取权限")
	}
}

// TestSitePatchPermissions 校验受限键、大小写、显式空值以及旧表单中的空链接列表。
func TestSitePatchPermissions(t *testing.T) {
	permissions := []string{"seo:write", "settings:read", "notification:read"}
	// parse 只传递网站配置业务字段，版本由处理器独立读取。
	parse := func(raw string) (*SitePatch, error) {
		t.Helper()
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			t.Fatal(err)
		}
		return ParseSitePatch(fields, permissions)
	}
	for _, input := range []string{
		`{"seo_title":"ok","site_name":"bad"}`,
		`{"notification_email":""}`,
		`{"custom_body_code":"bad"}`,
		`{"seo_title":null,"canonical_base":"bad"}`,
	} {
		if _, err := parse(input); !errors.Is(err, ErrSiteForbidden) {
			t.Fatal(input, err)
		}
	}
	for _, input := range []string{
		`{}`, `{"SEO_TITLE":"bad"}`, `{"seo_title ":"bad"}`, `{"updated_by":1}`, `{"seo_title":null}`,
		`{"seo_keywords":1}`, `{"same_as":[null]}`, `{"same_as":"bad"}`, `{"same_as":["valid",42]}`,
	} {
		if _, err := parse(input); !errors.Is(err, ErrSiteFields) {
			t.Fatal(input, err)
		}
	}
	before := DefaultSiteConfig()
	before.SeoTitle = "旧标题"
	before.NotificationEmail = "private@example.com"
	before.SameAs = []string{"original"}
	for _, raw := range []string{"null", "[]"} {
		patch, err := parse(`{"seo_title":"","seo_description":" 原值 ","same_as":` + raw + `}`)
		if err != nil {
			t.Fatal(err)
		}
		after := patch.merged(before)
		if after.SeoTitle != "" || after.SeoDescription != " 原值 " || after.NotificationEmail != before.NotificationEmail ||
			after.SiteName != before.SiteName || len(after.SameAs) != 0 || (after.SameAs == nil) != (raw == "null") {
			t.Fatal("局部更新未按原值保留其他配置或显式空值")
		}
	}
}
