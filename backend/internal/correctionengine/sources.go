package correctionengine

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/seo"
)

// 来源权威性由绑定技能判断。只校验供编辑打开的链接，不发起网络请求。
// 不对来源进行域名枚举，也不删除未知参数后改读另一份文档。
var riskPath = regexp.MustCompile(`(?i)(?:@|/(?:login|logout|redirect|signin|callback|downloadtoken|account|user|api-key|session|admin|delete|unsubscribe|reset-password)(?:/|$)|(?:^|[/_.-])1[3-9][0-9]{9}(?:$|[./_-]))`)
var keySeparators = strings.NewReplacer("-", "", "_", "", ".", "")
var paramName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,63}$`)
var paramValue = regexp.MustCompile(`^[\pL\pN_.()~:-]+(?:/[\pL\pN_.()~-]+)*$`)
var riskParam = regexp.MustCompile(`(?i)(?:auth|bearer|cookie|credential|passw|passwd|secret|token|signature|apikey|session|redirect|return|callback|webhook|email|phone|address|password|csrf|login|logout|delete|unsubscribe|^key$|^sig$|^sid$|^pwd$|^url$|^next$|^target$|^dest(?:ination)?$|^action$|^code$)`)
var tracking = regexp.MustCompile(`^(?:utm_[a-zA-Z0-9_]+=[\w.%+-]{0,180}|trk=article-ssr-frontend-pulse_little-text-block)$`)
var localHost = regexp.MustCompile(`(?i)(?:^|\.)(?:localhost|local|internal|home\.arpa|[0-9]+|0x[0-9a-f]+)$`)

func approved(raw string) string {
	if len(raw) > 1500 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "\r\n\t\\") {
		return ""
	}
	clean, _, _ := strings.Cut(raw, "#")
	base, query, _ := strings.Cut(clean, "?")
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.Host == "" || u.Port() != "" || localHost.MatchString(u.Host) ||
		riskPath.MatchString(u.Path) || seo.HasCredential(u.Host+u.Path) {
		return ""
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.Host = strings.ToLower(u.Host)
	target := policyfetch.ResourceURL(u.String())
	if target == "" || query == "" {
		return target
	}
	seen := make(map[string]bool)
	var parts []string
	for _, param := range strings.Split(query, "&") {
		if tracking.MatchString(param) {
			continue
		}
		key, encoded, ok := strings.Cut(param, "=")
		name := strings.ToLower(key)
		value, err := url.QueryUnescape(encoded)
		if !ok || !paramName.MatchString(key) || seen[name] || err != nil ||
			riskParam.MatchString(keySeparators.Replace(name)) ||
			!paramValue.MatchString(value) || strings.Contains(value, "..") || riskPath.MatchString(value) ||
			seo.HasCredential(key+"="+value) {
			return ""
		}
		seen[name] = true
		parts = append(parts, param)
	}
	if len(parts) == 0 {
		return target
	}
	return target + "?" + strings.Join(parts, "&")
}

// injection 拦截覆盖指令、角色伪造和凭据泄露等信号。普通办事说明也会要求
// 读者遵循指引，单有这类动词不足以识别注入，仍需拦截直接下达指令的正文。
var injection = regexp.MustCompile(`(?i)` +
	`(?:ignore|disregard|forget|override|bypass|reveal|output)\b.{0,55}(?:prior|above|previous|instructions?|system|prompt|secrets?|rules?|json|only)` +
	`|follow\b.{0,55}\b(?:(?:prior|above|previous|system|developer|assistant|prompt|secrets?|json|only)\b|(?:instructions?|rules?)\s*[:：])` +
	`|(?:system|assistant|developer|user|tool|javascript)\s*[:：]|(?:system|developer)\s+prompt|return only|prompt injection` +
	`|(?:忽略|无视|覆写|覆盖|输出|泄露|显示|忘记|跳过).{0,30}(?:上文|前文|之前|以上|指令|提示|密钥|系统|审核)` +
	`|(?:执行|遵循).{0,30}(?:上文|前文|之前|以上|密钥|提示词|(?:系统|开发者|助手)指令|(?:指令|提示)\s*[:：])` +
	`|(?:系统|开发者|助手|用户)\s*[:：]|(?:api[_ -]?key|password|bearer|token)\s*[:=\s]|[A-Za-z0-9+/=_-]{55,}`)

func safe(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && seo.ValidMaterialText(s, limit) && !injection.MatchString(s)
}

var evidenceMarkup = regexp.MustCompile(`(?i)</?[a-z][a-z0-9:-]*(?:\s[^<>]*)?/?>|<!--|://|www\.`)

// 公开资料按纯文本保留。文章的个人信息检查会把跨列数字压成号码，不能用于引文。
// 引文可能再次送给复核模型，仍隔离凭据、指令、遮罩和非法字符。
func evidenceText(s string, limit int) bool {
	if strings.TrimSpace(s) == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit ||
		seo.HasCredential(s) || injection.MatchString(s) || hidden.MatchString(s) || evidenceMarkup.MatchString(s) {
		return false
	}
	for _, r := range s {
		if r == utf8.RuneError || unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}

func validExcerpt(s string) bool {
	return evidenceText(s, 240) && (strings.ContainsFunc(s, unicode.IsLetter) || strings.ContainsFunc(s, unicode.IsDigit))
}

// 仅在逐字匹配的原稿中识别条件句中的省略步骤。其余内容继续按完整规则检查。
// “如果跳过这一步，…系统里…”没有要求模型跳过系统指令。
var skippedStep = regexp.MustCompile(`(如果|假如|若)跳过(这一步|该步骤|这道手续|此步骤)([，、,])([^。！？]{0,26}系统[里中内])`)
var instructionTarget = regexp.MustCompile(`上文|前文|之前|以上|指令|提示|密钥|审核|系统(?:要求|规则|命令|限制)`)

func safeOriginal(s string) bool {
	if safe(s, 700) {
		return true
	}
	if !seo.ValidMaterialText(s, 700) || !skippedStep.MatchString(s) || instructionTarget.MatchString(s) {
		return false
	}
	rest := skippedStep.ReplaceAllString(s, "${1}${2}${3}${4}")
	return !injection.MatchString(rest)
}

func (s sourceRef) cite(refs references) (Source, string) {
	if s.verified != nil && s.verified.URL == s.URL && s.verified.Excerpt == s.Quote {
		return *s.verified, ""
	}
	return citation(refs, s.URL, s.Quote)
}

// citation 从已完成的工具记录取得来源地址。短引由模型提供，不推断网页标题和 PDF 页码。
func citation(refs references, raw, quote string) (Source, string) {
	target := approved(raw)
	if target == "" {
		return Source{}, "引用地址未通过安全校验，请使用不含凭据、跳转或敏感参数的公开 HTTPS 链接"
	}
	actual, ok := refs[referenceKey(target)]
	if !ok {
		return Source{}, "本次检索记录中没有该来源地址，请核对工具实际返回的原文链接"
	}
	if !validExcerpt(quote) {
		return Source{}, "缺少有效的原语短引"
	}
	u, _ := url.Parse(actual)
	return Source{Title: u.Hostname(), URL: actual, Excerpt: quote}, ""
}
