//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证审核意见的可读格式和模型输出边界
//
//  Date: 2026-12-22
//  Author: mixlinker

package review

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/service/ai"
)

// TestIssueDetails 验证不同对象键名的意见按稳定顺序展示细节，旧版文本保留原值。
func TestIssueDetails(t *testing.T) {
	raw := `[" 核实范围 ",{"severity":"高","issue":" 核实期限 ","refs":["B2","B3"],"can_auto_fix":true},{"required_materials":"原件","problem":"缺少凭证","fix_scope":"第二段"}]`
	var got Issues
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	want := Issues{
		" 核实范围 ",
		"核实期限（可自动修正 是，位置 B2、B3，程度 高）",
		"缺少凭证（修订范围 第二段，需补 原件）",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("审核意见为 %q，期望 %q", got, want)
	}
	if err := json.Unmarshal([]byte("null"), &got); err != nil || got != nil {
		t.Fatalf("空值未清除已有意见 %v，错误 %v", got, err)
	}
}

// TestInvalidIssues 区分结构错误和不安全的对象内容，整批失败时不接纳部分意见。
func TestInvalidIssues(t *testing.T) {
	for _, raw := range []string{
		`{"reason":"非数组"}`,
		`["首条有效"," "]`,
		`[{"refs":["B1"]}]`,
		`[{"issue":true}]`,
		`[{"reason":"待核对","refs":["B1",2]}]`,
		`[{"reason":"待核对","location":{"index":1}}]`,
		`["` + strings.Repeat("字", 501) + `"]`,
		`[` + strings.Repeat(`"待核对",`, 24) + `"最后一项"]`,
	} {
		var got Issues
		if err := json.Unmarshal([]byte(raw), &got); err != ai.ErrBadRequest || got != nil {
			t.Errorf("异常意见 %s 被解析为 %v，错误 %v", raw, got, err)
		}
	}
	var got Issues
	raw := `["首条有效",{"reason":"待核对","missing":"<b>凭证</b>"}]`
	if err := json.Unmarshal([]byte(raw), &got); err != ai.ErrBlocked || got != nil {
		t.Fatalf("未拦截含标记的意见 %v，错误 %v", got, err)
	}
}
