//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  解码和保留写作审核中的未决意见
//
//  Date: 2026-12-22
//  Author: mixlinker

package review

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

// SafeNotes 同时检查意见数量和每条意见的纯文本约束。
func SafeNotes(notes []string) bool {
	return len(notes) <= 24 && !slices.ContainsFunc(notes, func(s string) bool { return !seo.ValidMaterialText(s, 500) || strings.TrimSpace(s) == "" })
}

// issues 是内部模型输出。编辑端始终接收可读字符串，任何未决项均须保留。
// 对象仅作意见，不能提供核验结论、选择证据或授予通过资格。
type Issues []string

// UnmarshalJSON 兼容旧版字符串意见及带定位信息的对象意见。
func (out *Issues) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		*out = nil
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(b, &items) != nil || len(items) > 24 {
		return ai.ErrBadRequest
	}
	notes := make([]string, 0, len(items))
	for _, item := range items {
		var note string
		if json.Unmarshal(item, &note) != nil {
			var fields map[string]any
			if json.Unmarshal(item, &fields) != nil || len(fields) == 0 || len(fields) > 12 {
				return ai.ErrBadRequest
			}
			var details []string
			keys := make([]string, 0, len(fields))
			for k := range fields {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				if !seo.ValidMaterialText(k, 40) || strings.TrimSpace(k) == "" {
					return ai.ErrBadRequest
				}
				var value string
				switch v := fields[k].(type) {
				case string:
					value = strings.TrimSpace(v)
				case bool:
					if v {
						value = "是"
					} else {
						value = "否"
					}
				case []any:
					var refs []string
					for _, ref := range v {
						s, ok := ref.(string)
						if !ok || !seo.ValidMaterialText(s, 80) {
							return ai.ErrBadRequest
						}
						refs = append(refs, s)
					}
					value = strings.Join(refs, "、")
				default:
					return ai.ErrBadRequest
				}
				if !seo.ValidMaterialText(value, 500) {
					return ai.ErrBlocked
				}
				if value == "" {
					continue
				}
				if k == "reason" || k == "problem" || k == "issue" {
					if _, ok := fields[k].(string); !ok {
						return ai.ErrBadRequest
					}
					if note == "" {
						note = value
						continue
					}
				}
				label := k
				switch k {
				case "ref", "refs", "location":
					label = "位置"
				case "missing", "missing_evidence", "missing_materials", "required_materials":
					label = "需补"
				case "auto_fix", "can_auto_fix", "auto_fixable":
					label = "可自动修正"
				case "fix_scope":
					label = "修订范围"
				case "type":
					label = "类别"
				case "severity":
					label = "程度"
				}
				details = append(details, label+" "+value)
			}
			if note == "" {
				return ai.ErrBadRequest
			}
			if len(details) > 0 {
				note += "（" + strings.Join(details, "，") + "）"
			}
		}
		notes = append(notes, note)
	}
	if !SafeNotes(notes) {
		return ai.ErrBadRequest
	}
	*out = notes
	return nil
}
