//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  定义生成 SEO 建议和试跑使用的技能及顺序
//
//  Date: 2026-12-22
//  Author: mixlinker

package skills

// Common 是 SEO 文案共用的规范技能。
const Common = "writing-common"

// Optimization 是生成搜索标题和描述的专项技能。
const Optimization = "writing-seo"

// Correction 是政策事实核查和终审共同绑定的技能键。
const Correction = "policy-correction"

// SEO 返回生成与试跑共同依赖的技能，顺序与管理列表一致。
func SEO() []string {
	return []string{Common, Optimization}
}
