// Package seo 只处理本次请求中的脱敏文字，不读取业务记录或访问模型。
package seo

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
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
	contact         = regexp.MustCompile(`(?i)[\w.+%-]+@[\w.-]+\.[a-z]{2,}|\+\d{8,15}|(?:微信号?|QQ号?|wx|电话|手机)[a-z\d_-]{5,}|\d{11,}|0\d{9}`)
	localPhone      = regexp.MustCompile(`\(?\d{3}\)?[.-]?\d{3}[.-]?\d{4}`)
	documentNumber  = regexp.MustCompile(`(?i)(?:^|[^a-z\d])[a-z]{1,2}\d{6,9}(?:$|[^a-z\d])`)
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
		case '‐', '‑', '‒', '–', '—', '―', '−', '－', '~', '〜':
			return '-'
		}
		return r
	}, s)
}

// 避免压缩空白时把 FAQ 小标题和中文问题的 Q：误拼为 QQ 联系方式。
var faqQuestion = regexp.MustCompile(`(?im)(^|[\n\r›])[\s　]*FAQ[\s　]+Q[：:][\t 　]*((?:[A-Z]{1,5}(?:-\d{1,2})?|\d{1,2}年)?[\p{Han}])`)

// 文章小标题也会以“地址”“账户”等结尾。只在后接明确的办事说明、政策
// 判断或材料建议时，消除个人资料标签的歧义。其余内容仍走原有逐项检查。
var articleLabel = regexp.MustCompile(`(?:护照[:=](?:只能永居|彻底绝版|多为一次性|不放弃|真正的|资产分置|资产隔离|特殊旅行证件|20\d{2}年新政)|身份证:(?:用于证明|\d{1,3}天是期限)|地址:(?:建议提供|应与|重点[是看]|先看|能够说明|证明实际|自己的香港房产|商用实体|自雇创业|仅提供收信|\d{1,2}年印花租约)|账户:(?:跨境资产|分红留在|尽量保持)|超级联系人:内地企业)`)

func personalMaterial(value string) bool {
	if !personal.MatchString(value) {
		return false
	}
	return personal.MatchString(articleLabel.ReplaceAllStringFunc(value, func(label string) string {
		return strings.ReplaceAll(strings.ReplaceAll(label, ":", "。"), "=", "。")
	}))
}

// 机构与文种须紧邻文号。未写文种时要求日期、发文动作、文号年份和引述语同时成立。
// 只在证件号检测副本中标记，不能作为真实性或政策适用性的证明。
var (
	publicDocument  = regexp.MustCompile(`(?:[A-Z]{3,12}|[\p{Han}]{2,16}(?:政府|委员会|局|厅|部|署|法院))(?:(?:政策)?(?:警示|公告|通知|公报|通告|指引|备忘录)(?:文号|编号)?|[于在]?((?:19|20)\d{2}年\d{1,2}月\d{1,2}日)(?:生效|发布|公布|施行)的)([A-Z]{1,2}-((?:19|20)\d{2})-\d{2,3})($|中明确|中规定|中指出|[，。；、：）！？\r\n])`)
	privateDocument = regexp.MustCompile(`护照|证件|客户编号|身份证|账户|账号|银行卡|登录名|用户名`)
	uscisMemo       = regexp.MustCompile(`(?:\bUSCIS|美国公民及移民服务局(?:（USCIS）)?)发布(?:的)?政策备忘录[ \t]*(PM-\d{3}-\d{4})($|[，。；、：）！？\r\n])`)
	uscisAlert      = regexp.MustCompile(`\bUSCIS于((?:19|20)\d{2})年(?:[1-9]|1[0-2])月发布的(PA-((?:19|20)\d{2})-\d{2})(?:重申|中明确|中规定|中指出)`)
)

func publicDocumentSpans(text string) [][2]int {
	if !strings.Contains(text, "-") || privateDocument.MatchString(text) {
		return nil
	}
	var spans [][2]int
	for _, loc := range uscisMemo.FindAllStringSubmatchIndex(text, -1) {
		spans = append(spans, [2]int{loc[2], loc[3]})
	}
	for _, loc := range uscisAlert.FindAllStringSubmatchIndex(text, -1) {
		if text[loc[2]:loc[3]] == text[loc[6]:loc[7]] {
			spans = append(spans, [2]int{loc[4], loc[5]})
		}
	}
	for _, loc := range publicDocument.FindAllStringSubmatchIndex(text, -1) {
		// 前置边界不占用相邻文号共用的标点，避免漏识别第二份公告。
		if loc[0] > 0 && strings.Contains("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", text[loc[0]-1:loc[0]]) {
			continue
		}
		if loc[2] >= 0 {
			date, year, suffix := text[loc[2]:loc[3]], text[loc[6]:loc[7]], text[loc[8]:loc[9]]
			if _, err := time.Parse("2006年1月2日", date); err != nil || date[:4] != year || !strings.HasPrefix(suffix, "中") {
				continue
			}
		}
		spans = append(spans, [2]int{loc[4], loc[5]})
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	return spans
}

func markPublicDocuments(text string) string {
	var out strings.Builder
	start := 0
	for _, span := range publicDocumentSpans(text) {
		out.WriteString(text[start:span[0]])
		out.WriteString("文号")
		start = span[1]
	}
	if start == 0 {
		return text
	}
	out.WriteString(text[start:])
	return out.String()
}

var quotedDocument = regexp.MustCompile(`\b(?:[A-Z]{1,2}-(?:19|20)\d{2}-\d{2,3}|PM-\d{3}-\d{4})\b`)

// 单词边界也会命中扩展编号的前半段。按敏感检查的同一规则还原分隔符后再判断。
func extendedDocumentNumber(before, after string) bool {
	left, right := compact(html.UnescapeString(before)), compact(html.UnescapeString(after))
	const separators = "-()·./"
	prev, _ := utf8.DecodeLastRuneInString(strings.TrimRight(left, separators))
	next, _ := utf8.DecodeRuneInString(strings.TrimLeft(right, separators))
	return unicode.IsDigit(prev) || unicode.IsDigit(next) ||
		strings.HasSuffix(left, "-") && prev <= unicode.MaxASCII && unicode.IsLetter(prev) ||
		strings.HasPrefix(right, "-") && next <= unicode.MaxASCII && unicode.IsLetter(next)
}

// RedactDocumentNote 只对模型的说明性文字消除歧义。裸编号必须逐字对应本批
// 原稿中有完整公文语境的编号。不得用于正文、依据编号、引用原句或授权判断。
func RedactDocumentNote(note, source string) string {
	if !quotedDocument.MatchString(note) || privateDocument.MatchString(note) ||
		utf8.RuneCountInString(note) > 500 || !Sensitive(note) {
		return note
	}
	// 不能用文号替换拆开凭据、邮箱、电话或个人资料。
	value := compact(html.UnescapeString(note))
	if secret.MatchString(value) || personal.MatchString(value) || address.MatchString(value) ||
		contact.MatchString(phoneSeparators.Replace(value)) || localPhone.MatchString(value) {
		return note
	}
	known := make(map[string]int)
	for _, span := range publicDocumentSpans(source) {
		id := source[span[0]:span[1]]
		if known[id] == 0 {
			known[id] = len(known) + 1
		}
	}
	if len(known) == 0 {
		return note
	}
	var out strings.Builder
	start := 0
	for _, loc := range quotedDocument.FindAllStringIndex(note, -1) {
		order := known[note[loc[0]:loc[1]]]
		if order == 0 || extendedDocumentNumber(note[:loc[0]], note[loc[1]:]) {
			return note
		}
		out.WriteString(note[start:loc[0]])
		out.WriteString("原文所引文件")
		// 不同文件的同类意见应当可区分，避免后续去重时合并。
		if len(known) > 1 {
			out.WriteString("（第" + strconv.Itoa(order) + "份）")
		}
		start = loc[1]
	}
	out.WriteString(note[start:])
	masked := out.String()
	if !ValidMaterialText(masked, 500) {
		return note
	}
	return masked
}

// 除了压紧空白的情况，也保留词边界检查，避免前一英文单词与证件号拼在一起。
func hasDocumentNumber(raw, numbers string) bool {
	return documentNumber.MatchString(numbers) || documentNumber.MatchString(phoneSeparators.Replace(raw))
}

// 压缩空白与括号会把相邻的公报卷期、发布日期或跨列财年和数值连成一个号码。
// 仅在明确格式内标出原有边界，不改写送审文字，分隔后仍须检查全部数字。
var (
	registerDate = regexp.MustCompile(`(\b(?:\d{1,3}[ \t]+FR[ \t]+\d{1,5}|Federal Register Vol\. \d{1,3}, No\. \d{1,3}))[ \t]*[（(]((?:19|20)\d\d-\d\d-\d\d)[）)]`)
	fiscalColumn = regexp.MustCompile(`\b(FY(?:19|20)\d{2}[）)]?)[ \t]*(?:\r?\n| / | ｜ )[ \t]*(\d{1,4}(?:\.\d{1,2})?[ \t]*(?:个月|天|宗|份|件|%|％))`)
	amountRange  = regexp.MustCompile(`(万元?[\p{Han}]{0,10})\+(\d{4})-(\d{4}万)`)
)

func separatePublicNumbers(text string) string {
	if strings.Contains(text, "FR ") || strings.Contains(text, "Federal Register") {
		text = registerDate.ReplaceAllStringFunc(text, func(ref string) string {
			parts := registerDate.FindStringSubmatch(ref)
			if _, err := time.Parse("2006-01-02", parts[2]); err != nil {
				return ref
			}
			return parts[1] + "。" + parts[2]
		})
	}
	if strings.Contains(text, "FY") {
		text = fiscalColumn.ReplaceAllString(text, "$1。$2")
	}
	return text
}

// HasCredential 在原文副本替换网址、联系方式前先检查凭据，避免误把密钥当成可隐藏的信息。
func HasCredential(text string) bool {
	return secret.MatchString(compact(html.UnescapeString(text)))
}

// Sensitive 检查个人资料及凭据特征，含带空格、连字符和全角符号的写法。
// 检测到风险时拦截，不把命中的片段放入错误或日志。
func Sensitive(text string) bool {
	source := faqQuestion.ReplaceAllString(html.UnescapeString(text), "${1}FAQ。Q:${2}")
	value := compact(source)
	if secret.MatchString(value) || personalMaterial(value) || address.MatchString(value) {
		return true
	}
	if separated := separatePublicNumbers(source); separated != source {
		source, value = separated, compact(separated)
	}
	if strings.Contains(value, "+") {
		value = amountRange.ReplaceAllString(value, "$1。$2。$3")
	}
	numbers := phoneSeparators.Replace(value)
	// 十位号码按常见的三、三、四分组识别，保留分隔位置，避免将两个五位数的区间当作电话。
	if contact.MatchString(numbers) || localPhone.MatchString(value) {
		return true
	}
	if !hasDocumentNumber(source, numbers) {
		return false
	}
	marked := markPublicDocuments(source)
	return marked == source || hasDocumentNumber(marked, phoneSeparators.Replace(compact(marked)))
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
