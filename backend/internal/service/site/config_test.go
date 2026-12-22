//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证网站设置的未保存状态、历史快照及修订号一致性
//
//  Date: 2026-12-22
//  Author: mixlinker

package site

import (
	"encoding/json"
	"testing"

	"mygo-immigration/backend/internal/model"
)

// TestSiteSnapshotRevision 验证启动检查和运行期共用的快照解析规则。
func TestSiteSnapshotRevision(t *testing.T) {
	row := &model.SiteSettings{ID: 1}
	if cfg, err := parseSiteSettings(row); err != nil || cfg.SiteName != DefaultConfig().SiteName {
		t.Fatal("首次保存前未返回默认站名", cfg, err)
	}
	row.ConfigValue = json.RawMessage(`{"site_name":"","notification_email":"ops@example.com"}`)
	if cfg, err := parseSiteSettings(row); err != nil || cfg.SiteName != "" || cfg.NotificationEmail != "ops@example.com" || cfg.Revision != 0 {
		t.Fatal("无修订号的历史快照应原样保留已保存字段", cfg, err)
	}
	row.Revision = 1
	for _, raw := range []json.RawMessage{
		nil,
		json.RawMessage(`null`),
		json.RawMessage(`{}`),
		json.RawMessage(`{"revision":null}`),
		json.RawMessage(`{"revision":"1"}`),
		json.RawMessage(`{"revision":2}`),
	} {
		row.ConfigValue = raw
		if cfg, err := parseSiteSettings(row); err == nil || cfg != nil {
			t.Fatalf("有修订号的行不应接受损坏或错版的快照 %s", raw)
		}
	}
	row.ConfigValue = json.RawMessage(`{"revision":1,"seo_title":"已保存"}`)
	if cfg, err := parseSiteSettings(row); err != nil || cfg.SeoTitle != "已保存" || cfg.Revision != row.Revision {
		t.Fatal("有效快照解析失败", cfg, err)
	}
}
