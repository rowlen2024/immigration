export interface SeoDraft {
  kind: 'page' | 'category';
  pageType?: string;
  subject: string;
  title: string;
  description: string;
  content: string;
}

export interface SeoInput {
  page_type?: 'default' | 'news';
  subject: string;
  title: string;
  description: string;
  /** 依原文顺序提取并脱敏的完整正文或类目简介。 */
  body: string;
}

export type SeoFields = Pick<SeoInput, 'title' | 'description'>;
export type SeoAction = keyof SeoFields | 'both';
export interface SeoResult {
  request_id: string;
  status: 'suggested' | 'keep' | 'needs_input' | 'needs_review';
  focus: string;
  reason: string;
  warnings: string[];
  basis: { source: keyof Omit<SeoInput, 'page_type'>; quote: string }[];
  issues?: { code: string; field: string; segment: string; quote: string; reason: string; blocking: boolean }[];
  context_basis?: { ref: string; quote: string }[];
  suggestion?: SeoFields;
  apply?: Record<SeoAction, { allowed: boolean; reason: string }>;
}

/** 展示与回填时恢复原样返回的脱敏字段，保持请求材料和服务端原始结果不变。 */
export function restoreSeoFields(result: SeoResult, sent: SeoFields, original: SeoFields): SeoResult {
  if (!result.suggestion) return result;
  const suggestion = { ...result.suggestion };
  for (const field of ['title', 'description'] as const) {
    if (suggestion[field] === sent[field]) suggestion[field] = original[field];
  }
  return { ...result, suggestion };
}

const lengthOf = (value: string) => Array.from(value).length;
const clean = (text: string) => text.replace(/\p{Cf}/gu, '').replace(/\s+/g, ' ').trim();
const secret = /(?:sk|rk|pk|api|ghp|gho|glpat)[_-][\w-]{8,}|(?:token|api[_-]?key|密码|密钥|授权码)[:=]\S|bearer[\w.+-]{5,}|eyJ[\w-]+\.[\w-]+\.[\w-]+|-----BEGIN[A-Z]*PRIVATEKEY-----/i;
const identity = /(?:姓名|联系人|住址|家庭地址|收件地址|身份证号?|护照号?|证件号|客户编号)[:=]\S|(?:区|县|镇|市)\p{Script=Han}{1,16}(?:路|街|巷|村)\d+号|(?:客户|申请人|当事人)\p{Script=Han}{1,4}(?:先生|女士|小姐|同学)|(?:先生|女士)的?(?:个案|案例|申请|护照|电话)|\b\d{17}[\dX]\b|\b[A-Z]{1,2}\d{6,9}\b/iu;

const publicDocument = /(?<![a-zA-Z0-9])(?:[A-Z]{3,12}|[\p{Script=Han}]{2,16}(?:政府|委员会|局|厅|部|署|法院))(?:(?:政策)?(?:警示|公告|通知|公报|通告|指引|备忘录)(?:文号|编号)?|[于在]?((?:19|20)\d{2}年\d{1,2}月\d{1,2}日)(?:生效|发布|公布|施行)的)([A-Z]{1,2}-((?:19|20)\d{2})-\d{2,3})($|中明确|中规定|中指出|[，。；、：）！？\r\n])/gu;

// 与后端的 markPublicDocuments 同步。文号只在证件号检测副本中标记，不改变正文或发送材料。
function markPublicDocuments(text: string) {
  if (!text.includes('-') || /护照|证件|客户编号|身份证|账户|账号|银行卡|登录名|用户名/.test(text)) return text;
  return text.replace(publicDocument, (match, date: string, code: string, year: string, suffix: string) => {
    if (date) {
      const [, month, day] = date.split(/[年月日]/).map(Number);
      const parsed = new Date(Date.UTC(Number(year), month - 1, day));
      if (!date.startsWith(year) || !suffix.startsWith('中') || parsed.getUTCMonth() + 1 !== month || parsed.getUTCDate() !== day) return match;
    }
    return match.replace(code, '文号');
  });
}

const compactNumbers = (value: string) => value.normalize('NFKC').replace(/[\s()·‐‑‒–—―−~〜-]/g, '');
const adjacentCells = (value: string) => value.replace(/ (?:\/|｜) /g, '\n');

// 归一化仅用于检测。不能可靠删除姓名、证件或密钥时，停止整个请求。
export function sensitive(text: string) {
  const check = (source: string) => {
    const normalized = clean(source).normalize('NFKC');
    const risky = (value: string) => identity.test(compactNumbers(value)) || identity.test(value.replace(/[()·‐‑‒–—―−~〜-]/g, ''));
    if (secret.test(normalized.replace(/\s/g, ''))) return true;
    if (!risky(normalized)) return false;
    const marked = markPublicDocuments(source);
    return marked === source || risky(clean(marked).normalize('NFKC'));
  };
  const joined = adjacentCells(text);
  return check(text) || (joined !== text && check(joined));
}

export function unmaskedContact(text: string) {
  const check = (source: string) => {
    // 十位电话保留分隔符位置，不能把两个五位数的区间压成十位号码。
    const value = source.normalize('NFKC').replace(/[\s\p{Cf}]/gu, '').replace(/[‐‑‒–—―−~〜]/g, '-');
    return /\(?\d{3}\)?[.-]?\d{3}[.-]?\d{4}/.test(value)
      || /[\w.+%]@[\w.]+\.[a-z]{2,}|\d{11,}|0\d{9}|\+\d{8,15}|(?:微信号?|QQ号?|联系(?:方式|电话)|电话|手机号?)[:=]?[\w+@.]{4,}/i.test(compactNumbers(value));
  };
  const joined = adjacentCells(text);
  return check(text) || (joined !== text && check(joined));
}

export function redact(text: string) {
  return clean(text)
    .replace(/(?:https?:\/\/|www\.)[^\s，。；！？、]+/gi, '')
    .replace(/[\w.+%-]{1,100}\s*[@＠]\s*[\w.-]+\.[a-z]{2,}/gi, '')
    .replace(/(?:\+?86[\s-]?)?1[3-9]\d[\s-]?\d{4}[\s-]?\d{4}|0\d{2,3}[-\s]?\d{7,8}|\+\d[\d ()-]{7,18}\d|\b\d{3}[\s-]\d{3}[\s-]\d{4}\b/g, '')
    .replace(/(?:微信号?|wx|QQ号?|电话|手机号?|邮箱)\s*[:：]?\s*[\w.+@-]{5,}/gi, '')
    .replace(/\s+/g, ' ').trim();
}

// 只在脱离文档的 template 中读取文字。图片、外链目标和嵌入内容均不加载。
export function visibleContent(html: string) {
  const template = document.createElement('template');
  template.innerHTML = html;
  const content = template.content;
  /** 排除不参与正文显示的节点及嵌入内容，保留可见营销文案。 */
  const ignored = 'script,style,noscript,template,iframe,object,embed,img,svg,audio,video,form,[inert],[hidden],[aria-hidden="true"]';
  content.querySelectorAll(ignored).forEach(node => node.remove());
  for (const node of content.querySelectorAll<HTMLElement>('[style]')) {
    if (node.style.display === 'none' || node.style.visibility === 'hidden' || node.style.opacity === '0') node.remove();
  }
  return content;
}

/** 保留标题、列表、表格和重复段落在可见正文中的顺序。模型自行判断文案主旨。 */
function readBodyLines(html: string) {
  const content = visibleContent(html);
  // 先处理内层节点，保留单元格内的分段和各列边界。
  for (const node of Array.from(content.querySelectorAll('p,div,br,section,article,header,footer,nav,aside,pre,li,dt,dd,table,caption,tr,blockquote,h1,h2,h3,h4,h5,h6,figure,figcaption')).reverse()) {
    if (node instanceof HTMLTableRowElement) {
      node.textContent = Array.from(node.cells, cell => clean(cell.textContent || '')).join(' / ');
    }
    node.before('\n');
    node.after('\n');
  }
  return (content.textContent || '').split(/\r?\n/).map(clean).filter(Boolean);
}

/** 预览和发送共用同一份材料，保留全文，只处理外发隐私和纯文本要求。 */
export function prepareSeoInput(draft: SeoDraft) {
  const category = draft.kind === 'category';
  /** 预览与模型请求使用相同的纯文本字段。 */
  const payload: SeoInput = {
    subject: '',
    title: '',
    description: '',
    body: '',
  };
  if (!category) payload.page_type = draft.pageType === 'news' ? 'news' : 'default';
  const fields = ['subject', 'title', 'description'] as const;
  /** 所有正文段落按页面中的出现顺序保留。 */
  const lines = draft.content ? readBodyLines(draft.content) : [];
  // 既检查单段，也要识别被排版拆开的证件号和密钥。
  if (fields.some(key => sensitive(draft[key])) || lines.some(sensitive) || sensitive(lines.join('\n'))) {
    return { payload, error: '发现可能的个人信息或密钥，请删除后重试。' };
  }
  for (const key of fields) payload[key] = redact(draft[key]);
  if (lengthOf(payload.subject) > (category ? 128 : 255) || lengthOf(payload.title) > 128 || lengthOf(payload.description) > 512) {
    return { payload, error: '标题或描述超出建议接口的长度限制，请先精简原稿。' };
  }
  payload.body = lines.map(redact).filter(Boolean).join('\n');
  if (Object.values(payload).some(unmaskedContact)) {
    return { payload, error: '请移除剩余的联系方式后重试。' };
  }
  const error = Object.values(payload).some(text => /<\/?[a-z][^>]*>/i.test(text))
    ? '请使用纯文本填写标题、描述和正文。'
    : !(payload.subject || payload.title || payload.description || payload.body) ? '请先填写主题、文案或正文。' : '';
  return { payload, error };
}
