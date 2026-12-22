//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策有效期、适用范围与官方来源校验
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"net/url"
	"regexp"
	"strings"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

var policyKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)
var policyHostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`)
var hkPressReleasePath = regexp.MustCompile(`^/gia/general/([0-9]{6})/([0-9]{2})/P([0-9]{8})[0-9]{5}p?\.htm$`)

// ValidKey 检查政策编号是否满足持久化和导入规则。
func ValidKey(key string) bool { return policyKeyPattern.MatchString(key) }

// Day 按政策业务使用的东八区日历取日期。
func Day(t time.Time) string {
	return t.In(time.FixedZone("UTC+8", 8*3600)).Format(time.DateOnly)
}

// Date 检查日期格式并排除零年份。
func Date(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Year() > 0
}

// Text 保留政策输入和证据检查使用的纯文字契约。
func Text(s string, max int) bool { return seo.ValidMaterialText(s, max) }

// OfficialSource 确认链接可作为官方来源展示，不向编辑提交的链接发起网络请求。
func OfficialSource(raw string) bool {
	if len(raw) > 1500 || strings.ContainsAny(raw, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() != u.Host || !policyHostPattern.MatchString(u.Hostname()) || u.RawQuery != "" || u.ForceQuery {
		return false
	}
	if !Text(u.Fragment, 300) || strings.ContainsAny(u.Path+u.Fragment, "\\\r\n\t") || strings.ContainsAny(raw+u.Fragment, " ") {
		return false
	}
	// 政府公报的长编号包含日期前缀，需避免误判为电话号码。
	if u.Host == "www.info.gov.hk" {
		if m := hkPressReleasePath.FindStringSubmatch(u.Path); m != nil && m[1]+m[2] == m[3] {
			return true
		}
	}
	if !Text(u.Path, 1500) {
		return false
	}
	// 仅允许已核准的计划页面完整路径。
	switch raw {
	case "https://calendar.ar.hkbu.edu.hk/2026-2027/fees-and-charges/tuition-fees/undergraduate-studies",
		"https://www.arch.hku.hk/programmes/arch/master-of-architecture/admissions/":
		return true
	}
	// 仅信任逐一核对的主管机关主机，不将同一国家的其他站点或下级域名一并放行。
	// 核验依据见 docs/plans/policy-seeds/README.md。
	switch u.Hostname() {
	case "www.moj.go.jp", "oif.gov.hu", "www.invest.gov.tr", "residencymalta.gov.mt",
		"icp.gov.ae", "www.hasil.gov.my", "imagrenada.gd", "cip.gov.ag",
		"parliament.gov.vu", "cip.gov.st":
		return true
	}
	for _, suffix := range []string{"gov.hk", "gov", "gov.gr", "gob.es", "gov.dm", "gov.kn", "govt.lc", "go.th", "gob.pa", "gov.cn", "gov.uk", "canada.ca", "gov.au", "govt.nz", "gov.sg", "gov.mo", "gov.pt", "gov.cy", "jupas.edu.hk", "mpfa.org.hk"} {
		if u.Hostname() == suffix || strings.HasSuffix(u.Hostname(), "."+suffix) {
			return true
		}
	}
	return false
}

// ScopeOK 按必填状态检查范围字段的长度和内容。
func ScopeOK(s policy.Scope, required bool) bool {
	for v, field := range []string{s.Jurisdiction, s.Program, s.Topic, s.SubjectType, s.EventType} {
		if (required && field == "") || strings.TrimSpace(field) != field || strings.ContainsAny(field, "\n\r\t") || !Text(field, []int{40, 80, 80, 80, 60}[v]) {
			return false
		}
	}
	return true
}

// Invalid 创建政策输入不符合业务规则的错误。
func Invalid(message string) error {
	return &ai.Error{
		Code:    422,
		Message: message,
	}
}

// Validate 按当前核对日期检查草稿或可发布政策。
func Validate(d *policy.Rule, ready bool, today string) error {
	return ValidateAt(d, ready, today, today)
}

// 只有已封存的历史区间才按事件日核对当时的证据期限，核验日始终不能晚于今天。
func ValidateAt(d *policy.Rule, ready bool, today, reviewDay string) error {
	if d == nil || !ScopeOK(d.Scope, ready) || !Text(d.Title, 120) || strings.TrimSpace(d.Title) == "" {
		return Invalid("请填写完整的政策标题、适用范围和触发事件")
	}
	for _, v := range []string{d.Conclusion, d.Conditions, d.Exceptions, d.Example, d.Counterexample} {
		if !Text(v, 500) || (ready && strings.TrimSpace(v) == "") {
			return Invalid("请检查结论、条件、例外和正反例，每项不超过 500 字。无例外请明确填写“无”")
		}
	}
	for _, date := range []string{d.CheckedAt, d.ReviewDueAt, d.EffectiveOn, d.ValidFrom, d.ValidUntil} {
		if date != "" && !Date(date) {
			return Invalid("日期格式应为 YYYY-MM-DD")
		}
	}
	if d.ValidFrom != "" && d.ValidFrom < d.EffectiveOn {
		return Invalid("适用起日不能早于官方生效日")
	}
	if (d.ValidUntil != "" && d.ValidUntil <= d.ValidFrom) || d.CheckedAt > today ||
		(d.ReviewDueAt != "" && d.ReviewDueAt <= d.CheckedAt) {
		return Invalid("请检查适用区间、核验日期和复核期限")
	}
	if ready && (d.ValidFrom == "" || d.CheckedAt == "" || d.ReviewDueAt <= reviewDay) {
		return Invalid("请提供适用起日、核验日及尚未到期的复核期限")
	}
	if len(d.Sources) > 3 || (ready && len(d.Sources) == 0) {
		return Invalid("请提供 1–3 个官方来源")
	}
	if d.Sources == nil {
		d.Sources = []policy.Source{}
	}
	for _, s := range d.Sources {
		if (ready || s.URL != "") && !OfficialSource(s.URL) {
			return Invalid("来源须为受认可的官方 HTTPS 链接，请移除登录信息和查询参数")
		}
		if s.IssuedOn != "" && (!Date(s.IssuedOn) || s.IssuedOn > today || d.CheckedAt != "" && s.IssuedOn > d.CheckedAt) {
			return Invalid("请检查来源发布日期和核验日")
		}
		for i, v := range []string{s.Title, s.Authority, s.Section, s.Quote, s.Language} {
			if !Text(v, []int{180, 120, 120, 280, 40}[i]) || (ready && strings.TrimSpace(v) == "") {
				return Invalid("请检查来源标题、主管机构、原文语言、出处小节和短引")
			}
		}
	}
	return nil
}
