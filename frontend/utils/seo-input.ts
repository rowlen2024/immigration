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
  excerpt: string;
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

export const enhancedLimit = 4000;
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
  const ignored = 'script,style,noscript,template,iframe,object,embed,img,svg,audio,video,form,nav,footer,aside,pre,code,[inert],[hidden],[aria-hidden="true"]';
  content.querySelectorAll(ignored).forEach(node => node.remove());
  for (const node of content.querySelectorAll<HTMLElement>('[style]')) {
    if (node.style.display === 'none' || node.style.visibility === 'hidden' || node.style.opacity === '0') node.remove();
  }
  return content;
}

function readBlocks(html: string) {
  const content = visibleContent(html);
  const blocks: { text: string; level: number }[] = [];
  let buffered = '';
  const flush = () => {
    for (const line of buffered.split(/\r?\n/)) {
      if (clean(line)) blocks.push({ text: clean(line), level: 0 });
    }
    buffered = '';
  };
  const visit = (node: Node) => {
    if (node.nodeType === Node.TEXT_NODE) {
      buffered += node.textContent;
      return;
    }
    const block = /^(P|DIV|BR|SECTION|ARTICLE|UL|OL|DL|TABLE|BLOCKQUOTE|H[1-6])$/.test(node.nodeName);
    if (block) flush();
    if (/^H[1-6]$/.test(node.nodeName)) {
      blocks.push({ text: clean(node.textContent || ''), level: Number(node.nodeName[1]) });
    } else if (node.nodeName === 'TABLE') {
      // 无法辨认表头、含合并单元格或另有附注时，宁可整表略过也不孤立选入金额。
      const table = node as HTMLTableElement;
      const rows = Array.from(table.rows).map(row => Array.from(row.cells, cell => clean(cell.textContent || '')).join(' / '));
      const header = rows[0];
      if (header && table.rows[0]?.querySelector('th') && !table.querySelector('[rowspan]:not([rowspan="1"]),[colspan]:not([colspan="1"]),tfoot,caption')
        && rows.length > 1 && !rows.some(row => /注[：:]|另计|除外|仅限/.test(row))) {
        for (const row of rows.slice(1)) blocks.push({ text: header + ' ｜ ' + row, level: 0 });
      } else {
        blocks.push({ text: clean(table.caption?.textContent || '') + ' ' + rows.join(' ｜ '), level: 0 });
      }
    } else if (/^(UL|OL|DL)$/.test(node.nodeName)) {
      (node as Element).querySelectorAll('li,dd,dt,td,th').forEach(cell => cell.append(' '));
      blocks.push({ text: clean(node.textContent || ''), level: 0 });
    } else {
      node.childNodes.forEach(visit);
    }
    if (block) flush();
  };
  visit(content);
  flush();
  return blocks;
}

const redirectOnly = /^(?:.{0,42}(?:详见|请参阅|请参考|请点击|点击查看|点击了解|移步|另见|参见).{0,32}|(?:相关(?:新闻|阅读)|推荐阅读|上一篇|下一篇|了解更多|立即咨询|添加微信|联系我们).*)$/;
const qualification = /仅(?:限|适用|针对)|不含|另计|另收|除外|前提|条件是|不适用|无需|此前|但[是，,]|除非|^注[：:]|[：:]$/;
const fact = /\d|[一二三四五六七八九十百千万]+[元天日周月年]/;

/** 按小节合并同一问答和相邻限制条件。手选时保留段内所有句子，自动摘录沿用跳转语过滤。 */
function excerptGroups(blocks: ReturnType<typeof readBlocks>, manual: boolean) {
  const headings: string[] = [];
  const groups: { heading: string; body: string }[] = [];
  let previous = '';
  for (const block of blocks) {
    /** 先脱敏，再决定是否排除跳转语。 */
    const plain = redact(block.text);
    const text = manual ? plain : plain.split(/(?<=[。！？!?])/).filter(sentence => !redirectOnly.test(sentence.trim())).join('').trim();
    if (block.level) {
      headings.length = block.level - 1;
      headings.push(text);
      previous = '';
      continue;
    }
    if (!text || !/[\p{L}\p{N}]/u.test(text)) continue;
    const prev = groups.at(-1);
    const answer = /^(?:答|A)\s*[:：]/i.test(text) || (/^(?:问|Q)\s*[:：]/i.test(previous) && !/^(?:问|Q)\s*[:：]/i.test(text));
    if (previous && prev && (answer || qualification.test(text) || /[：:]$/.test(previous)
      || (qualification.test(previous) && fact.test(text)))) {
      prev.body += ' ' + text;
    } else {
      groups.push({ heading: headings.filter(Boolean).join(' › '), body: text });
    }
    previous = text;
  }
  return groups;
}

/** 检查分散在不同节点的个人资料与密钥，自动摘录及人工补证遵循相同限制。 */
function sensitiveBody(blocks: ReturnType<typeof readBlocks>) {
  return blocks.some(block => sensitive(block.text)) || sensitive(blocks.map(block => block.text).join('\n'));
}

/** 列出可手选的完整段落，未执行自动排序或字数裁剪。发现敏感正文时停止提供摘录。 */
export function seoEvidencePassages(html: string) {
  /** 仅从可见节点提取正文，不保留链接地址和嵌入媒体。 */
  const blocks = readBlocks(html);
  if (sensitiveBody(blocks)) return undefined;
  return [...new Set(excerptGroups(blocks, true).map(({ heading, body }) => heading ? heading + ' › ' + body : body))];
}

function selectExcerpt(blocks: ReturnType<typeof readBlocks>, topics: string, maxExcerpt: number) {
  /** 自动摘录继续使用过滤跳转语后的段落。 */
  const groups = excerptGroups(blocks, false);
  // 用当前两个 SEO 字段反查正文里的事实和限定，保留首段与同一问答对。
  const terms = [...new Set(Array.from(topics.matchAll(/(?=([\p{L}\p{N}]{2}))/gu), match => match[1]))];
  const seen = new Set<string>();
  const sections = new Set<string>();
  const ranked = groups.flatMap(({ heading, body }, index) => {
    const text = heading ? heading + ' › ' + body : body;
    if (seen.has(text)) return [];
    seen.add(text);
    const first = !!heading && !sections.has(heading);
    sections.add(heading);
    const overlap = terms.reduce((n, term) => n + Number(body.includes(term)), 0);
    const score = overlap + Number(first) * 3 + Number(fact.test(body) || qualification.test(body)) * 2
      - Number(/联系我们|选择北极星|为什么选择|添加微信|预约咨询/.test(text)) * 10;
    return [{ index, text, heading, rank: index === 0 ? 0 : 1, score }];
  });
  ranked.sort((a, b) => a.rank - b.rank || b.score - a.score || a.index - b.index);
  let remaining = maxExcerpt;
  const selected = ranked.filter(({ text }) => {
    const cost = lengthOf(text) + Number(remaining < maxExcerpt);
    if (cost > remaining) return false;
    remaining -= cost;
    return true;
  });
  const excerpt = selected.sort((a, b) => a.index - b.index).map(item => item.text).join('\n');
  const coverage = { included: selected.length, total: ranked.length,
    omitted: [...new Set(ranked.filter(row => !selected.includes(row)).map(row => row.heading || '未分节段落'))] };
  return { excerpt, partial: selected.length < ranked.length, coverage };
}

/** 预览和发送使用同一个白名单对象。关掉摘录时调用方传空 content。 */
export function prepareSeoInput(draft: SeoDraft, options: { enhanced?: boolean } = {}) {
  const category = draft.kind === 'category';
  const payload: SeoInput = { subject: '', title: '', description: '', excerpt: '' };
  if (!category) payload.page_type = draft.pageType === 'news' ? 'news' : 'default';
  const fields = ['subject', 'title', 'description'] as const;
  const blocks = draft.content ? readBlocks(draft.content) : [];
  const blank = { payload, partial: false, coverage: { included: 0, total: 0, omitted: [] as string[] } };
  if (fields.some(key => sensitive(draft[key])) || sensitiveBody(blocks)) {
    return { ...blank, error: '发现可能的个人信息或密钥，请删除后重试，或关闭含敏感信息的摘录。' };
  }
  for (const key of fields) payload[key] = redact(draft[key]);
  if (lengthOf(payload.subject) > (category ? 128 : 255) || lengthOf(payload.title) > 128 || lengthOf(payload.description) > 512) {
    return { ...blank, error: '标题或描述超出建议接口的长度限制，请先精简原稿。' };
  }
  const { excerpt, partial, coverage } = selectExcerpt(blocks, fields.map(key => payload[key]).join(' '),
    options.enhanced && !category ? enhancedLimit : 1200);
  payload.excerpt = excerpt;
  if (Object.values(payload).some(unmaskedContact)) {
    return { payload, partial, coverage, error: '请移除剩余的联系方式后重试。' };
  }
  const error = Object.values(payload).some(text => /<\/?[a-z][^>]*>/i.test(text))
    ? '请使用纯文本填写标题和描述。'
    : !(payload.subject || payload.title || payload.description || excerpt) ? '请先填写主题、文案或正文。' : '';
  return { payload, partial, coverage, error };
}
