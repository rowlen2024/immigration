//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证首页写入范围、派生数据剔除和精选顺序
//
//  Date: 2026-12-22
//  Author: mixlinker

package homepage

import (
	"encoding/json"
	"slices"
	"testing"
)

// TestPrepareSections 校验版本查询键与允许写入范围一致，并保留精选顺序。
func TestPrepareSections(t *testing.T) {
	keys := Keys()
	keys[0] = "site"
	// check 确认只检查后台提交的主键，忽略展示对象。
	check := func(kind string, ids []uint64) error {
		if kind != "case" || !slices.Equal(ids, []uint64{7, 2}) {
			t.Fatal(kind, ids)
		}
		return nil
	}
	sections, err := Prepare(map[string]json.RawMessage{
		"hero_slides":   json.RawMessage("[]"),
		"case_showcase": json.RawMessage(`{"featured_case_ids":[7,2],"featured_cases":[{"id":9}]}`),
	}, check)
	if err != nil || len(sections) != 2 || string(sections["case_showcase"]) != `{"featured_case_ids":[7,2]}` {
		t.Fatal(sections, err)
	}
	if _, err := Prepare(map[string]json.RawMessage{
		"site": json.RawMessage("{}"),
	}, check); err != ErrInvalidHomeSection {
		t.Fatal("公开版本调用方改写了可存储范围", err)
	}
}
