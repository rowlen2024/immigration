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
  suggestion?: SeoFields;
  apply?: Record<SeoAction, { allowed: boolean; reason: string }>;
}

const maxExcerpt = 1200;
const lengthOf = (value: string) => Array.from(value).length;
const clean = (text: string) => text.replace(/\p{Cf}/gu, '').replace(/\s+/g, ' ').trim();
const secret = /(?:sk|rk|pk|api|ghp|gho|glpat)[_-][\w-]{8,}|(?:token|api[_-]?key|密码|密钥|授权码)[:=]\S|bearer[\w.+-]{5,}|eyJ[\w-]+\.[\w-]+\.[\w-]+|-----BEGIN[A-Z]*PRIVATEKEY-----/i;
const identity = /(?:姓名|联系人|住址|家庭地址|收件地址|身份证号?|护照号?|证件号|客户编号)[:=]\S|(?:区|县|镇|市)\p{Script=Han}{1,16}(?:路|街|巷|村)\d+号|(?:客户|申请人|当事人)\p{Script=Han}{1,4}(?:先生|女士|小姐|同学)|(?:先生|女士)的?(?:个案|案例|申请|护照|电话)|\b\d{17}[\dX]\b|\b[A-Z]{1,2}\d{6,9}\b/iu;

// 归一化仅用于检测。不能可靠删除姓名、证件或密钥时，停止整个请求。
function sensitive(text: string) {
  const normalized = clean(text).normalize('NFKC').replace(/\s/g, '');
  return secret.test(normalized) || identity.test(normalized.replace(/[-()·]/g, ''));
}

function unmaskedContact(text: string) {
  const value = text.normalize('NFKC').replace(/[\s()·-]/g, '');
  return /[\w.+%]@[\w.]+\.[a-z]{2,}|1[3-9]\d{9}|\+\d{8,15}|(?:微信号?|QQ号?|联系(?:方式|电话)|电话|手机号?)[:=]?[\w+@.]{4,}/i.test(value);
}

function redact(text: string) {
  return clean(text)
    .replace(/(?:https?:\/\/|www\.)[^\s，。；！？、]+/gi, '')
    .replace(/[\w.+%-]{1,100}\s*[@＠]\s*[\w.-]+\.[a-z]{2,}/gi, '')
    .replace(/(?:\+?86[\s-]?)?1[3-9]\d[\s-]?\d{4}[\s-]?\d{4}|0\d{2,3}[-\s]?\d{7,8}|\+\d[\d ()-]{7,18}\d/g, '')
    .replace(/(?:微信号?|wx|QQ号?|电话|手机号?|邮箱)\s*[:：]?\s*[\w.+@-]{5,}/gi, '')
    .replace(/\s+/g, ' ').trim();
}

// 只在脱离文档的 template 中读取文字。图片、外链目标和嵌入内容均不加载。
function readBlocks(html: string) {
  const template = document.createElement('template');
  template.innerHTML = html;
  const content = template.content;
  const ignored = 'script,style,noscript,template,iframe,object,embed,img,svg,audio,video,form,nav,footer,aside,pre,code,[inert],[hidden],[aria-hidden="true"]';
  content.querySelectorAll(ignored).forEach(node => node.remove());
  for (const node of content.querySelectorAll<HTMLElement>('[style]')) {
    if (node.style.display === 'none' || node.style.visibility === 'hidden' || node.style.opacity === '0') node.remove();
  }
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
    } else if (/^(UL|OL|DL|TABLE)$/.test(node.nodeName)) {
      // 列表和表格作为整体入选，防止只带金额不带行标题或附注。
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

function selectExcerpt(blocks: ReturnType<typeof readBlocks>, subject: string) {
  const headings: string[] = [];
  const groups: { heading: string; body: string }[] = [];
  let previous = '';
  for (const block of blocks) {
    const text = redact(block.text).split(/(?<=[。！？!?])/).filter(sentence => !redirectOnly.test(sentence.trim())).join('').trim();
    if (block.level) {
      headings.length = block.level - 1;
      headings.push(text);
      previous = '';
      continue;
    }
    if (!text || !/[\p{L}\p{N}]/u.test(text)) continue;
    const prev = groups.at(-1);
    if (previous && prev && (qualification.test(text) || /[：:]$/.test(previous)
      || (qualification.test(previous) && fact.test(text)))) {
      prev.body += ' ' + text;
    } else {
      groups.push({ heading: headings.filter(Boolean).join(' › '), body: text });
    }
    previous = text;
  }
  // 首段优先，然后是各小标题的首个有效段落。同级按与主题重合的双字词数排序。
  const terms = [...new Set(Array.from(subject.matchAll(/(?=([\p{L}\p{N}]{2}))/gu), match => match[1]))];
  const seen = new Set<string>();
  const sections = new Set<string>();
  const ranked = groups.flatMap(({ heading, body }, index) => {
    const text = heading ? heading + '　' + body : body;
    if (seen.has(text)) return [];
    seen.add(text);
    const first = !!heading && !sections.has(heading);
    sections.add(heading);
    const score = terms.reduce((n, term) => n + Number(text.includes(term)), 0);
    return [{ index, text, rank: index === 0 ? 0 : first ? 1 : 2, score }];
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
  return { excerpt, partial: selected.length < ranked.length };
}

/** 预览和发送使用同一个白名单对象。关掉摘录时调用方传空 content。 */
export function prepareSeoInput(draft: SeoDraft) {
  const category = draft.kind === 'category';
  const payload: SeoInput = { subject: '', title: '', description: '', excerpt: '' };
  if (!category) payload.page_type = draft.pageType === 'news' ? 'news' : 'default';
  const fields = ['subject', 'title', 'description'] as const;
  const blocks = draft.content ? readBlocks(draft.content) : [];
  if (fields.some(key => sensitive(draft[key])) || blocks.some(block => sensitive(block.text))) {
    return { payload, partial: false, error: '发现可能的个人信息或密钥，请删除后重试，或关闭含敏感信息的摘录。' };
  }
  for (const key of fields) payload[key] = redact(draft[key]);
  if (lengthOf(payload.subject) > (category ? 128 : 255) || lengthOf(payload.title) > 128 || lengthOf(payload.description) > 512) {
    return { payload, partial: false, error: '标题或描述超出建议接口的长度限制，请先精简原稿。' };
  }
  const { excerpt, partial } = selectExcerpt(blocks, payload.subject || payload.title);
  payload.excerpt = excerpt;
  if (Object.values(payload).some(unmaskedContact)) {
    return { payload, partial, error: '请移除剩余的联系方式后重试。' };
  }
  const error = Object.values(payload).some(text => /<\/?[a-z][^>]*>/i.test(text))
    ? '请使用纯文本填写标题和描述。'
    : !(payload.subject || payload.title || payload.description || excerpt) ? '请先填写主题、文案或正文。' : '';
  return { payload, partial, error };
}
