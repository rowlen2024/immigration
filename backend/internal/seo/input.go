// Package seo 只处理本次请求中的脱敏文字，不读取业务记录或访问模型。
package seo

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Input struct {
	PageType    string `json:"page_type,omitempty"`
	Subject     string `json:"subject"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Excerpt     string `json:"excerpt,omitempty"`
	// 仅由后端装配已鉴权的项目和政策资料，不允许试跑请求伪造。
	Extra *Materials `json:"-"`
}

var errFormat = errors.New("SEO 文案数据格式无效")

// decodeObject 只接受指定字段的精确拼写，避免 encoding/json 的大小写兼容、重复键覆盖及 null 零值。
func decodeObject(raw []byte, fields map[string]any) error {
	if !utf8.Valid(raw) {
		return errFormat
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return errFormat
	}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		dest := fields[name]
		if err != nil || !ok || dest == nil {
			return errFormat
		}
		delete(fields, name)
		var value json.RawMessage
		if dec.Decode(&value) != nil || bytes.Equal(value, []byte("null")) || json.Unmarshal(value, dest) != nil {
			return errFormat
		}
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return errFormat
	}
	if _, err := dec.Token(); err != io.EOF {
		return errFormat
	}
	return nil
}

func (in *Input) UnmarshalJSON(raw []byte) error {
	var v Input
	fields := map[string]any{
		"page_type": &v.PageType, "subject": &v.Subject, "title": &v.Title,
		"description": &v.Description, "excerpt": &v.Excerpt,
	}
	if decodeObject(raw, fields) != nil || (fields["page_type"] == nil && v.PageType == "") {
		return errFormat
	}
	*in = v
	return nil
}

var (
	markup          = regexp.MustCompile(`(?i)<\s*(?:[a-z!/?]|[^<>]*>)|(?:https?|ftp)://|www\.|\]\s*\(\s*[^)]*\)`)
	secret          = regexp.MustCompile(`(?i)(?:sk|rk|pk|api|ghp|gho|glpat)[_-][a-z\d_-]{8,}|bearer[\w+/_~.=-]{5,}|(?:api[_-]?key|access[_-]?token|token|密钥|密码|授权码)[:=]\S+|eyJ[\w-]+\.[\w-]+\.[\w-]+|-----BEGIN[A-Z]*PRIVATEKEY-----`)
	contact         = regexp.MustCompile(`(?i)[\w.+%-]+@[\w.-]+\.[a-z]{2,}|\+\d{8,15}|(?:微信号?|QQ号?|wx|电话|手机)[a-z\d_-]{5,}|(?:^|\D)(?:\d{17}[\dx]|\d{11,19}|0\d{9})(?:$|\D)|(?:^|[^a-z\d])[a-z]{1,2}\d{6,9}(?:$|[^a-z\d])`)
	personal        = regexp.MustCompile(`(?i)(?:微信号?|手机号?|联系(?:人|电话|方式)|电话|QQ号?|wx|护照(?:号码?)?|身份证(?:号码?)?|证件号码?|客户编号|姓名|住址|地址|账号|帐号|账户|银行卡号|用户名|登录名|支付宝|收款人|account|username)[:=][\p{Han}\w+@.-]{2,}|(?:客户|申请人|当事人)[\p{Han}]{1,4}(?:先生|女士|小姐|同学)|[\p{Han}]{1,3}(?:先生|女士)的?(?:个案|案例|申请|护照|电话)`)
	address         = regexp.MustCompile(`[\p{Han}]{2,16}(?:路|街|巷|村|大道|胡同|弄)\d+号|\d+(?:栋|幢|单元)\d+(?:室|号|单元)`)
	phoneSeparators = strings.NewReplacer("-", "", "(", "", ")", "", "·", "")
	generic         = regexp.MustCompile(`^(?:移民资讯|移民新闻|最新消息|通知|资讯|最新资讯|了解更多|点击了解更多|详情请咨询|点击查看|敬请期待|查看更多|详情|待补充|无|暂无|更多|关于我们|[[:punct:]。，！？…、])+$`)
	referral        = regexp.MustCompile(`(?:参阅|另见|详见|请见|请看|请点击|点击查看|参见|另文|另一篇|跳转至|见下方链接|查看链接)`)
)

// compact 仅用于检查，不改写原文、数值、金额或时间单位。
func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		if r >= '！' && r <= '～' {
			r -= 0xfee0
		}
		switch r {
		case '–', '—', '−', '－', '~', '〜':
			return '-'
		}
		return r
	}, s)
}

// 避免压缩空白时把 FAQ 小标题和中文问题的 Q：误拼为 QQ 联系方式。
var faqQuestion = regexp.MustCompile(`(?im)(^|[\n\r›])[\s　]*FAQ[\s　]+Q[：:][\t 　]*([\p{Han}])`)

// Sensitive 检查个人资料及凭据特征，含带空格、连字符和全角符号的写法。
// 检测到风险时拦截，不把命中的片段放入错误或日志。
func Sensitive(text string) bool {
	value := compact(faqQuestion.ReplaceAllString(html.UnescapeString(text), "${1}FAQ。Q:${2}"))
	if secret.MatchString(value) {
		return true
	}
	return personal.MatchString(value) || address.MatchString(value) || contact.MatchString(phoneSeparators.Replace(value))
}

func plain(s string, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || markup.MatchString(compact(html.UnescapeString(s))) {
		return false
	}
	for _, r := range s {
		if r == utf8.RuneError || unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t') {
			return false
		}
	}
	return true
}

// Validate 对编辑生成和技能试跑执行同一套检查。场景必须由调用端按路由确定。
func Validate(in Input, scene string) (invalid string, unsafe bool) {
	subjectLimit, excerptLimit := 255, 4000
	switch scene {
	case "seo-page":
		if in.PageType != "default" {
			return "普通页面类型无效", false
		}
	case "seo-news":
		if in.PageType != "news" {
			return "新闻页面类型无效", false
		}
	case "seo-category":
		if in.PageType != "" {
			return "类目不接受页面类型", false
		}
		subjectLimit, excerptLimit = 128, 1200
	default:
		return "不支持的文案场景", false
	}
	for _, f := range []struct {
		name, text string
		limit      int
	}{
		{"主题", in.Subject, subjectLimit}, {"标题", in.Title, 128}, {"描述", in.Description, 512}, {"摘录", in.Excerpt, excerptLimit},
	} {
		if !plain(f.text, f.limit) {
			return f.name + "超长或含非纯文本内容", false
		}
		if Sensitive(f.text) {
			return "请先移除个人资料、联系方式或疑似密钥", true
		}
	}
	return "", false
}

// Empty 只拦截明显空白、引流或仅有跳转的输入。含义不明的材料由技能进一步判断。
func Empty(in Input) bool {
	for _, s := range []string{in.Excerpt, in.Description, in.Title} {
		for _, part := range sentences(s) {
			value := compact(part)
			if value != "" && !generic.MatchString(value) && !referral.MatchString(value) {
				return false
			}
		}
	}
	// 只给主题时可据完整的问题优化。若摘录只有跳转，不能把跳转指引当作本页答案。
	subject := compact(in.Subject)
	return referral.MatchString(in.Excerpt) || subject == "" || generic.MatchString(subject) || referral.MatchString(subject)
}

func sentences(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return strings.ContainsRune("。！？!?；;\n\r", r)
	})
}
