package correctionengine

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/seo"
)

// 受政府管理的域名后缀与单独登记的学校、国际组织、主管机关分开。
// 不授权整个 .org、.edu 或多租户存储域；新增来源须同时核对主管机构。
var governmentDomains = strings.Fields(`gov gov.hk gov.cn gov.uk gob.pa gov.st gov.mo gov.gr gov.dm gov.tr
    gov.au govt.nz canada.ca gov.sg gov.pt gov.mt gov.cy gob.es gov.vu gov.ae gov.my gov.hu gov.ag gov.kn go.jp`)

var authorities = strings.Fields(`www.mpfa.org.hk www.ha.org.hk www.jupas.edu.hk www.hkcaavq.edu.hk www.hkeaa.edu.hk
    hkic.org.hk www.hkic.org.hk www.ucop.edu ucop.edu mitadmissions.org college.harvard.edu hls.harvard.edu
    www.oecd.org eur-lex.europa.eu www.boe.es www.jnu.edu.cn zsb.jnu.edu.cn www.un.org imagrenada.gd
    ministerio.financas.st calendar.ar.hkbu.edu.hk www.arch.hku.hk canada.ca diariodarepublica.pt
    home-affairs.ec.europa.eu www.uta.edu med.stanford.edu drexel.edu ir.mit.edu medicine.yale.edu
    registrar.berkeley.edu oira.harvard.edu apply.westpoint.edu registrar.ucla.edu www.calstate.edu
    admission.princeton.edu ir.princeton.edu admissions.hkmu.edu.hk www.gs.cuhk.edu.hk juris.curia.europa.eu
    legislation.mt aa.stanford.edu students-residents.aamc.org www.irishimmigration.ie data.consilium.europa.eu
    www.consilium.europa.eu employment-social-affairs.ec.europa.eu iss.washington.edu global.upenn.edu ois.usc.edu`)

func official(host string) bool {
	for _, suffix := range governmentDomains {
		if strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	for _, exact := range authorities {
		if host == exact {
			return true
		}
	}
	return false
}

// 限于已知只读入口。保留文号等有业务语义的参数，禁止凭证、任意跳转和搜索词。
var queryRules = map[string]*regexp.Regexp{
	"icp.gov.ae":           regexp.MustCompile(`^/en/services-details/\?serviceid=[0-9a-f]{24}$`),
	"www.migracion.gob.pa": regexp.MustCompile(`^/\?jet_download=[0-9a-f]{40}$`),
	"www.boe.es":           regexp.MustCompile(`^/buscar/(?:act|doc)\.php\?id=BOE-[A-Z]-[0-9]{4}-[0-9]{1,8}$`),
	"eur-lex.europa.eu":    regexp.MustCompile(`^/legal-content/[A-Z]{2}/(?:TXT|TXT/PDF)/\?uri=CELEX(?::|%3A)[0-9A-Z()_-]{6,36}$`),
	"duyuru.enerji.gov.tr": regexp.MustCompile(`^/haber-detay\?id=[0-9]{1,9}$`),
	"www.mevzuat.gov.tr":   regexp.MustCompile(`^/anasayfa/MevzuatFihristDetayIframe\?MevzuatNo=\d{1,8}&MevzuatTertip=\d{1,4}&MevzuatTur=\d{1,4}$`),
	"cdn.gib.gov.tr":       regexp.MustCompile(`^/api/gibportal-file/file/getFile\?objectKey=PAGE(?:%2F[A-Za-z0-9_-]+){1,8}\.pdf$`),
	"uscode.house.gov":     regexp.MustCompile(`^/view\.xhtml\?req=granuleid(?::|%3A)USC-(?:prelim|\d{4})-title[0-9]{1,3}-section[0-9]{1,5}[a-z0-9-]*(?:&num=\d{1,3})?(?:&edition=(?:prelim|\d{4}))?$`),
}
var tracking = regexp.MustCompile(`^(?:utm_[a-zA-Z0-9_]+=[\w.%+-]{0,180}|trk=article-ssr-frontend-pulse_little-text-block)$`)
var mark = regexp.MustCompile(`^(?:s=\d{1,10}|from=singlemessage|isappinstalled=0|fontSize=[1-3]|pubDate=\d{8})$`)
var riskPath = regexp.MustCompile(`(?i)(?:@|/(?:login|logout|redirect|signin|callback|downloadtoken|account|user|api-key|session)(?:/|$)|(?:^|[/_.-])1[3-9][0-9]{9}(?:$|[./_-]))`)

func approved(raw string) string {
	if len(raw) > 1500 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "\r\n\t\\") {
		return ""
	}
	clean, _, _ := strings.Cut(raw, "#")
	base, q, _ := strings.Cut(clean, "?")
	u, err := url.Parse(base)
	if err != nil || u.User != nil || !official(u.Host) || riskPath.MatchString(u.Path) || seo.HasCredential(u.Path) {
		return ""
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.Host = strings.ToLower(u.Host)
	target := policyfetch.ResourceURL(u.String())
	if target == "" {
		return ""
	}
	var parts []string
	for _, param := range strings.Split(q, "&") {
		if param == "" || tracking.MatchString(param) {
			continue
		}
		if mark.MatchString(param) && (u.Host == "www.immd.gov.hk" || u.Host == "www.info.gov.hk" || u.Host == "travel.state.gov") {
			continue
		}
		parts = append(parts, param)
	}
	if len(parts) == 0 {
		return target
	}
	query := strings.Join(parts, "&")
	rule := queryRules[u.Host]
	if rule == nil || !rule.MatchString(u.EscapedPath()+"?"+query) {
		return ""
	}
	return target + "?" + query
}

type readPage func(context.Context, string) (policyfetch.Document, error)

// fetch 从经授权的官网入口直连读取一份政策原文。
func fetch(ctx context.Context, target string) (policyfetch.Document, error) {
	if target == "" || approved(target) != target {
		return policyfetch.Document{}, policyfetch.Unapproved
	}
	// 普通原文和带文号的只读入口共用同一套直连限制，禁止跟随跳转。
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return policyfetch.Document{}, policyfetch.Unapproved
	}
	req.Header.Set("Accept", "text/html, application/pdf, text/plain")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "MyGo-PolicyCorrection/1.0")
	resp, err := aigateway.PolicyTransport().RoundTrip(req)
	if err != nil {
		return policyfetch.Document{}, err
	}
	defer resp.Body.Close()
	return sourceDocument(ctx, target, resp)
}

// sourceDocument 仅将完整的受支持响应交给原文解析器，调用方负责关闭响应体。
func sourceDocument(ctx context.Context, target string, resp *http.Response) (policyfetch.Document, error) {
	h := resp.Header
	ct, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil || resp.StatusCode != http.StatusOK || len(h.Values("Content-Type")) != 1 ||
		len(h.Values("Content-Encoding")) != 0 || h.Get("Content-Range") != "" || strings.HasSuffix(strings.ToLower(target), ".xml.gz") ||
		params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
		return policyfetch.Document{}, policyfetch.Unapproved
	}
	limit := int64(policyfetch.HTMLBytes)
	if ct == "application/pdf" {
		limit = policyfetch.PDFBytes
	} else if ct != "text/html" && ct != "text/plain" {
		return policyfetch.Document{}, policyfetch.Unapproved
	}
	if resp.ContentLength > limit {
		return policyfetch.Document{}, policyfetch.Unapproved
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(body)) > limit || resp.ContentLength >= 0 && int64(len(body)) != resp.ContentLength {
		return policyfetch.Document{}, policyfetch.Unapproved
	}
	return policyfetch.Parse(ctx, target, ct, body)
}

type library map[string]policyfetch.Document

// 单篇请求缓存，按真实工具给出的顺序选取。最多并发 3，不把页面正文写入日志或长期缓存。
func (lib library) load(ctx context.Context, targets []string, read readPage) {
	ctx, cancel := context.WithTimeout(ctx, 32*time.Second)
	defer cancel()
	pending := []string{}
	for _, target := range targets {
		if _, ok := lib[target]; ok || len(lib) >= 18 {
			continue
		}
		lib[target] = policyfetch.Document{}
		pending = append(pending, target)
	}
	docs := make([]policyfetch.Document, len(pending))
	queue := make(chan int, len(pending))
	for i := range pending {
		queue <- i
	}
	close(queue)
	var group sync.WaitGroup
	for range min(3, len(pending)) {
		group.Go(func() {
			for i := range queue {
				if ctx.Err() != nil {
					return
				}
				d := 10 * time.Second
				if strings.Contains(strings.ToLower(pending[i]), ".pdf") || strings.Contains(pending[i], "jet_download=") {
					d = 17 * time.Second
				}
				callCtx, stop := context.WithTimeout(ctx, d)
				doc, err := read(callCtx, pending[i])
				stop()
				if err == nil {
					docs[i] = doc
				}
			}
		})
	}
	group.Wait()
	for i, doc := range docs {
		lib[pending[i]] = doc
	}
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

func fold(r rune) rune {
	if r >= '！' && r <= '～' {
		r -= 0xfee0
	}
	switch r {
	case '‘', '’':
		return '\''
	case '“', '”':
		return '"'
	case '‐', '‑', '–', '−':
		return '-'
	}
	return unicode.ToLower(r)
}

func normalize(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '\u00ad' {
			return -1
		}
		return fold(r)
	}, value)
}

// 将短引映射回原始字节范围。只记录当前匹配的位置，避免为整份 PDF 建字符索引。
func quoteRange(text, needle string) (int, int, bool) {
	offset := strings.Index(normalize(text), needle)
	if offset < 0 {
		return 0, 0, false
	}
	lo, size := -1, 0
	for i, r := range text {
		if unicode.IsSpace(r) || r == '\u00ad' {
			continue
		}
		if size == offset {
			lo = i
		}
		size += utf8.RuneLen(fold(r))
		if size == offset+len(needle) {
			return lo, i + utf8.RuneLen(r), true
		}
	}
	return 0, 0, false
}

func word(r rune) bool {
	return unicode.IsDigit(r) || unicode.Is(unicode.Latin, r) ||
		unicode.Is(unicode.Greek, r) || unicode.Is(unicode.Cyrillic, r) || unicode.IsMark(r)
}

// 在每侧约 radius 字内，优先选取包含短引的完整句。长句边界至少保留完整单词。
func excerpt(text string, lo, hi, radius int) string {
	left, right := lo, hi
	for n := 0; left > 0 && n < radius; n++ {
		_, w := utf8.DecodeLastRuneInString(text[:left])
		left -= w
	}
	for n := 0; right < len(text) && n < radius; n++ {
		_, w := utf8.DecodeRuneInString(text[right:])
		right += w
	}
	for left > 0 {
		a, w := utf8.DecodeLastRuneInString(text[:left])
		b, _ := utf8.DecodeRuneInString(text[left:])
		if !word(a) || !word(b) {
			break
		}
		left -= w
	}
	for right < len(text) {
		a, _ := utf8.DecodeLastRuneInString(text[:right])
		b, w := utf8.DecodeRuneInString(text[right:])
		if !word(a) || !word(b) {
			break
		}
		right += w
	}
	if radius > 0 {
		// 可在预算内向内收至句号，不能越过实际命中的短引。
		if left > 0 {
			for i, r := range text[left:lo] {
				end := left + i + utf8.RuneLen(r)
				if strings.ContainsRune("。！？", r) || r == '.' && text[end] == ' ' {
					left = end
					break
				}
			}
		}
		if right < len(text) {
			for i, r := range text[hi:right] {
				end := hi + i + utf8.RuneLen(r)
				if strings.ContainsRune("。！？", r) || r == '.' && text[end] == ' ' {
					right = end
				}
			}
		}
	}
	return strings.TrimSpace(text[left:right])
}

// 只在真实页面上定位短引。提取的上下文不能混入其他网页、PDF 页或模型自行填写的标题。
func evidence(doc policyfetch.Document, target, quote string) (Source, bool) {
	needle := normalize(quote)
	if len(needle) < 15 || !safe(quote, 240) || !strings.ContainsFunc(needle, unicode.IsLetter) {
		return Source{}, false
	}
	pages := doc.Pages
	if len(pages) == 0 {
		pages = []string{doc.Text}
	}
	for page, raw := range pages {
		text := strings.Join(strings.Fields(raw), " ")
		lo, hi, found := quoteRange(text, needle)
		if !found {
			continue
		}
		title := strings.Join(strings.Fields(doc.Title), " ")
		if !safe(title, 160) {
			u, _ := url.Parse(target)
			title = u.Host
		}
		for _, radius := range []int{130, 50, 0} {
			context := excerpt(text, lo, hi, radius)
			if !safe(context, 420) {
				continue
			}
			s := Source{Title: title, URL: target, Excerpt: context}
			if len(doc.Pages) > 0 {
				s.Page = page + 1
			}
			return s, true
		}
	}
	return Source{}, false
}
