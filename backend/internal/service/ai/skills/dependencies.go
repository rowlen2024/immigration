//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  定义写作和政策场景实际依赖的技能集合
//
//  Date: 2026-12-22
//  Author: mixlinker

package skills

// Common 为写作和政策场景共同依赖的通用技能键。
const Common = "writing-common"

// Writing 按已通过入口校验的任务模式绑定全流程需要的版本，包括尚未进入的修订和 SEO 阶段。
func Writing(mode string) []string {
	if mode == "seo" {
		return []string{Common, "writing-seo"}
	}
	if mode == "review" {
		// 手改稿复用旧稿策划，只审核提交内容，不执行自动修订。
		return []string{Common, "writing-optimize", "writing-review", "writing-seo"}
	}
	return []string{Common, "writing-" + mode, "writing-review", "writing-revise", "writing-seo"}
}

// Policy 的两项版本用于检查规则可用性和记录用量，政策提示词由提取及独立核验流程固定提供。
func Policy() []string {
	return []string{Common, "writing-review"}
}
