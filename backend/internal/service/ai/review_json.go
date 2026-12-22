//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  共用正文审核与政策自动核验的响应键检查
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import (
	"encoding/json"
	"strings"
)

// UniqueReviewKeys 检查审核响应的各层对象，避免同名判定互相覆盖。
func UniqueReviewKeys(raw string) bool {
	return uniqueReviewKeys(json.NewDecoder(strings.NewReader(raw)), 0)
}

// Go 解码到结构体时会覆盖同名字段。审核回复不能用第二个空问题列表
// 或第二组判定覆盖第一组，嵌套对象也同样检查。
func uniqueReviewKeys(d *json.Decoder, depth int) bool {
	if depth > 8 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			name, err := d.Token()
			key, ok := name.(string)
			key = strings.ToLower(key)
			if err != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
		}
		if !uniqueReviewKeys(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
