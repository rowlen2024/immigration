package service

import (
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

var policyKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)
var policyHostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`)
var hkPressReleasePath = regexp.MustCompile(`^/gia/general/([0-9]{6})/([0-9]{2})/P([0-9]{8})[0-9]{5}p?\.htm$`)

func policyDay(t time.Time) string {
	return t.In(time.FixedZone("UTC+8", 8*3600)).Format(time.DateOnly)
}

func policyDate(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Year() > 0
}

func policyText(s string, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || strings.ContainsAny(s, "<>") || seo.Sensitive(s) {
		return false
	}
	if strings.Contains(strings.ToLower(s), "://") || strings.Contains(strings.ToLower(s), "www.") {
		return false
	}
	for _, ch := range s {
		if (unicode.IsControl(ch) && ch != '\n' && ch != '\t' && ch != '\r') || unicode.Is(unicode.Cf, ch) || ch == utf8.RuneError {
			return false
		}
	}
	return true
}

// Source display only. The server never fetches an operator-supplied URL.
func officialSource(raw string) bool {
	if len(raw) > 1500 || strings.ContainsAny(raw, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() != u.Host || !policyHostPattern.MatchString(u.Hostname()) || u.RawQuery != "" || u.ForceQuery {
		return false
	}
	if !policyText(u.Fragment, 300) || strings.ContainsAny(u.Path+u.Fragment, "\\\r\n\t") || strings.ContainsAny(raw+u.Fragment, " ") {
		return false
	}
	// Government bulletin numbers include a long date-prefixed identifier,
	// which would otherwise be mistaken for a phone number.
	if u.Host == "www.info.gov.hk" {
		if m := hkPressReleasePath.FindStringSubmatch(u.Path); m != nil && m[1]+m[2] == m[3] {
			return true
		}
	}
	if !policyText(u.Path, 1500) {
		return false
	}
	// Only the reviewed programme pages, including their exact paths.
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

func policyScopeOK(s policy.Scope, required bool) bool {
	for v, field := range []string{s.Jurisdiction, s.Program, s.Topic, s.SubjectType, s.EventType} {
		if (required && field == "") || strings.TrimSpace(field) != field || strings.ContainsAny(field, "\n\r\t") || !policyText(field, []int{40, 80, 80, 80, 60}[v]) {
			return false
		}
	}
	return true
}

func policyInvalid(message string) error { return &AIError{422, message} }

func validatePolicy(d *policy.Rule, ready bool, today string) error {
	return validatePolicyAt(d, ready, today, today)
}

// 只有已封存的历史区间才按事件日核对当时的证据期限，核验日始终不能晚于今天。
func validatePolicyAt(d *policy.Rule, ready bool, today, reviewDay string) error {
	if d == nil || !policyScopeOK(d.Scope, ready) || !policyText(d.Title, 120) || strings.TrimSpace(d.Title) == "" {
		return policyInvalid("请填写完整的政策标题、适用范围和触发事件")
	}
	for _, v := range []string{d.Conclusion, d.Conditions, d.Exceptions, d.Example, d.Counterexample} {
		if !policyText(v, 500) || (ready && strings.TrimSpace(v) == "") {
			return policyInvalid("请检查结论、条件、例外和正反例，每项不超过 500 字。无例外请明确填写“无”")
		}
	}
	for _, date := range []string{d.CheckedAt, d.ReviewDueAt, d.EffectiveOn, d.ValidFrom, d.ValidUntil} {
		if date != "" && !policyDate(date) {
			return policyInvalid("日期格式应为 YYYY-MM-DD")
		}
	}
	if d.ValidFrom != "" && d.ValidFrom < d.EffectiveOn {
		return policyInvalid("适用起日不能早于官方生效日")
	}
	if (d.ValidUntil != "" && d.ValidUntil <= d.ValidFrom) || d.CheckedAt > today ||
		(d.ReviewDueAt != "" && d.ReviewDueAt <= d.CheckedAt) {
		return policyInvalid("请检查适用区间、核验日期和复核期限")
	}
	if ready && (d.ValidFrom == "" || d.CheckedAt == "" || d.ReviewDueAt <= reviewDay) {
		return policyInvalid("请提供适用起日、核验日及尚未到期的复核期限")
	}
	if len(d.Sources) > 3 || (ready && len(d.Sources) == 0) {
		return policyInvalid("请提供 1–3 个官方来源")
	}
	if d.Sources == nil {
		d.Sources = []policy.Source{}
	}
	for _, s := range d.Sources {
		if (ready || s.URL != "") && !officialSource(s.URL) {
			return policyInvalid("来源须为受认可的官方 HTTPS 链接，请移除登录信息和查询参数")
		}
		if s.IssuedOn != "" && (!policyDate(s.IssuedOn) || s.IssuedOn > today || d.CheckedAt != "" && s.IssuedOn > d.CheckedAt) {
			return policyInvalid("请检查来源发布日期和核验日")
		}
		for i, v := range []string{s.Title, s.Authority, s.Section, s.Quote, s.Language} {
			if !policyText(v, []int{180, 120, 120, 280, 40}[i]) || (ready && strings.TrimSpace(v) == "") {
				return policyInvalid("请检查来源标题、主管机构、原文语言、出处小节和短引")
			}
		}
	}
	return nil
}
