//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  官网卡片字段白名单对照
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"encoding/json"
	"strings"
	"testing"
)

// AssertCardFields 校验卡片输出字段与白名单完全一致。
func AssertCardFields(t *testing.T, item any, fields string) {
	t.Helper()
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range strings.Fields(fields) {
		if _, ok := got[key]; !ok {
			t.Errorf("missing %q in %s", key, raw)
		}
		delete(got, key)
	}
	if len(got) != 0 {
		t.Errorf("unexpected fields %v in %s", got, raw)
	}
}

// CasePreviewFields 定义案例预览的公开字段。
const CasePreviewFields = "id slug name country_from photo_url photo_variants"
