//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  编辑底稿版本与任务事实摘要
//
//  Date: 2026-12-22
//  Author: mixlinker

package snapshot

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"mygo-immigration/backend/internal/model"
)

// Page 独立绑定整个编辑底稿，封面、状态和排序仍参与并发检查。
func Page(p model.Page) string {
	p.CoverImageVariants, p.Projects = nil, nil
	return fmt.Sprintf("%x", Digest(p))
}

// Digest 计算 SEO 任务、政策纠错和历史引用快照的内容摘要。
func Digest(v any) [32]byte {
	data, _ := json.Marshal(v)
	return sha256.Sum256(data)
}
