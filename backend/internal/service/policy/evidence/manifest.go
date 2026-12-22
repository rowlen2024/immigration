//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  已核验政策清单的读取和一致性检查
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
)

// 唯一已核对的数据清单。兼容 Git 在 Windows 上执行的换行转换。
// 调整清单须逐项核查证据和适用日期并重新固定摘要。
const ManifestSHA256 = "ad203b5481aa4ae2ddba1eabf6bc445b52c3455c14a54dbb6a4d4b16ec609b24"

// ReadManifest 读取并核对固定清单的摘要和政策内容。
func ReadManifest(path, today string) ([]dto.PolicyCreate, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 4<<20 {
		return nil, errors.New("政策清单过大")
	}
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if fmt.Sprintf("%x", sha256.Sum256(b)) != ManifestSHA256 {
		return nil, errors.New("清单摘要不符，请使用完整的已核验资料")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var rows []dto.PolicyCreate
	if err := dec.Decode(&rows); err != nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("清单格式不符")
	}
	if err := ValidateManifest(rows, today); err != nil {
		return nil, err
	}
	return rows, nil
}

// ValidateManifest 检查清单的时效、字段和范围冲突。
func ValidateManifest(rows []dto.PolicyCreate, today string) error {
	if len(rows) == 0 {
		return errors.New("政策清单为空")
	}
	seen := map[string]bool{}
	scopes := map[policy.Scope][]dto.PolicyCreate{}
	for _, item := range rows {
		if seen[item.Key] || !ValidKey(item.Key) {
			return fmt.Errorf("无效或重复的政策编号 %s", item.Key)
		}
		seen[item.Key] = true
		d := item.Draft
		if d == nil {
			return fmt.Errorf("%s 缺少政策内容", item.Key)
		}
		day := today
		if day == "" {
			day = d.CheckedAt
		} // 只在离线结构测试中按资料核验日校验。
		if err := Validate(d, true, day); err != nil {
			return fmt.Errorf("%s %w", item.Key, err)
		}
		if utf8.RuneCountInString(d.Conclusion) > 300 || !strings.Contains(d.Conclusion, d.Conditions) ||
			d.Exceptions != "无" && !strings.Contains(d.Conclusion, d.Exceptions) {
			return fmt.Errorf("%s 结论过长或缺少适用条件、例外", item.Key)
		}
		scope := ScopeIndex(d.Scope)
		for _, prior := range scopes[scope] {
			p := prior.Draft
			if (p.ValidUntil == "" || p.ValidUntil > d.ValidFrom) && (d.ValidUntil == "" || d.ValidUntil > p.ValidFrom) {
				return fmt.Errorf("政策适用区间重叠 %s 与 %s", item.Key, prior.Key)
			}
		}
		scopes[scope] = append(scopes[scope], item)
	}
	return nil
}
