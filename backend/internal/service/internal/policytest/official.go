//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  官方公告提取和自动维护回归共用的合成材料
//
//  Date: 2026-12-22
//  Author: mixlinker

package policytest

const (
	// OfficialURL 是合成公告的原件地址。
	OfficialURL = "https://river.gov/testing/fee.pdf"
	// OfficialDay 是模型核验时的业务日期。
	OfficialDay = "2031-01-02"
	// OfficialQuote 包含收费金额及例外。
	OfficialQuote = "首次报名每人 1,200 元，补报名免收。"
	// OfficialText 包含两页带日期和条款的原始材料。
	OfficialText = "【第 1 页】\n河岸署培训报名公告\n2030年12月1日发布。\n【第 2 页】\n收费范围\n自2031年2月1日至2031年12月31日（含）生效。\n" + OfficialQuote
	// OfficialCreate 是与原件内容一致的首轮提取结果。
	OfficialCreate = `{"action":"create","jurisdiction":"河岸","program":"培训","topic":"报名费","subject_type":"学员","event_type":"报名日","title":"培训报名","conditions":"首次报名","exceptions":"补报名免收","conclusion":"首次报名每人 1,200 元，补报名免收。","example":"首次报名付费","counterexample":"补报名免收","effective_on":"2031-02-01","valid_from":"2031-02-01","valid_until":"2032-01-01","sources":[{"authority":"河岸署","title":"培训报名公告","section":"收费范围","quote":"首次报名每人 1,200 元，补报名免收。","language":"中文","issued_on":"2030-12-01"}]}`
	// OfficialVerify 是确认首轮事实的独立核验结果。
	OfficialVerify = `{"action":"create","scope":true,"conditions":true,"numbers":true,"dates":true,"citations":true,"period":"bounded","parameters":"none","gap":""}`
)
