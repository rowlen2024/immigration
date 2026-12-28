"""将已定位的政策改句映射回离线原稿，保留所有标签和未改文本的原始写法。

仅用于原始 HTML 字符串的离线导出，不作网页渲染或 HTML 清洗。
"""
import re
from difflib import SequenceMatcher
from hashlib import sha256
from html import escape, unescape
from html.parser import HTMLParser


# 与 Go 预检保持一致。历史源文中的 U+001E 是损坏字符，不能当作空白丢弃。
SPACE = re.compile(r'[^\S\x1c-\x1f]')
MASK = re.compile(r'【(?:网址已隐藏|联系方式已隐藏|空表头|字符损坏)】|[\x00-\x1f\ufffd\ud800-\udfff]')
CONTACT = re.compile(
    r'[\w.+%-]+\s*[@＠]\s*(?:[\w-]+\.)+[a-z]{2,}'
    r'|(?:\+?86[ -]?)?1[3-9]\d[ -]?\d{4}[ -]?\d{4}|0\d{2,3}[ -]?\d{7,8}'
    r'|\d{3}[- ‑]\d{3,4}[- ‑]\d{4}'
    r'|(?:电话|热线|手机|微信号?|QQ号?|客服|致电|拨打|联系方式)[ :：]*[+()（）a-z0-9_-]{5,}', re.I | re.ASCII)
HIDDEN = {'script', 'style', 'noscript', 'head'}
BOUNDARY = set('p div section h1 h2 h3 h4 h5 h6 li td th tr table br hr img video a'.split()) | HIDDEN


def compact(text):
    return SPACE.sub('', text)


def preserve_spaces(original, quote, fix):
    """提取纯文字时可能折叠间隔。保留改句中仍然相同的文字在原稿中的空白。"""
    # 内部空白映射到前一实字结束后，下一实字从对应的 HTML 字符开始。
    positions = iter(i for i, c in enumerate(original) if not SPACE.match(c))
    edges = []
    current = -1
    for c in quote:
        if not SPACE.match(c):
            current = next(positions)
            edges.append(current)
        else:
            edges.append(current + 1)
    edges.append(len(original))
    return ''.join(original[edges[i]:edges[j]] if kind == 'equal' else fix[a:b]
                   for kind, i, j, a, b in SequenceMatcher(None, quote, fix, autojunk=False).get_opcodes())


class Original(HTMLParser):
    """可见字符与原始字节串解码后的字符区间一一对应。实体引用可占多个字符。"""

    def __init__(self, html):
        super().__init__(convert_charrefs=False)
        self.html = html
        self.lines = [0] + [m.end() for m in re.finditer('\n', html)]
        self.hidden = []
        self.section = 0
        self.parts = []
        self.spans = []
        self.fixed = []
        self.cursor = 0
        try:
            self.feed(html)
            self.close()
        except AssertionError as exc:
            raise ValueError('无法可靠解析原始标签') from exc
        self.text = ''.join(self.parts)
        self.markup = ''.join(self.fixed) + html[self.cursor:]
        self.visible = [i for i, c in enumerate(self.text) if not SPACE.match(c)]

    def handle_starttag(self, tag, attrs):
        if tag in HIDDEN:
            self.hidden.append(tag)
        if tag in BOUNDARY:
            self.section += 1

    def handle_endtag(self, tag):
        if self.hidden and self.hidden[-1] == tag:
            self.hidden.pop()
        if tag in BOUNDARY:
            self.section += 1

    def source_offset(self):
        row, column = self.getpos()
        return self.lines[row - 1] + column

    def handle_data(self, data):
        if not self.hidden:
            self.append(data, data)

    def handle_charref(self, name):
        self.handle_entityref('#' + name)

    def handle_entityref(self, name):
        if not self.hidden:
            raw = '&' + name
            if self.html.startswith(';', self.source_offset() + len(raw)):
                raw += ';'
            self.append(raw, unescape(raw))

    def append(self, raw, decoded):
        start = self.source_offset()
        if start < self.cursor or not self.html.startswith(raw, start):
            raise ValueError('原始文本节点位置异常')
        self.fixed.append(self.html[self.cursor:start])
        self.cursor = start + len(raw)
        self.parts.append(decoded)
        if raw == decoded:
            self.spans.extend((i, i + 1, self.section) for i in range(start, self.cursor))
        else:
            self.spans.extend([(start, self.cursor, self.section)] * len(decoded))

    def changes(self, start, end, fix):
        """仅写入发生变化的文本节点。相邻内联标签保留，单元格、链接等边界不可跨写。"""
        matcher = SequenceMatcher(None, self.text[start:end], fix, autojunk=False)
        for kind, i, j, a, b in matcher.get_opcodes():
            if kind == 'equal':
                continue
            lo, hi = start + i, start + j
            for edge in (lo, hi):
                if 0 < edge < len(self.spans) and self.spans[edge - 1] == self.spans[edge]:
                    raise ValueError('不允许拆开同一 HTML 实体')
            if lo == hi:
                if i and hi < end and self.spans[lo - 1][2] != self.spans[hi][2]:
                    raise ValueError('插入位置处于结构分界，无法确认目标节点')
                pos = self.spans[lo][0] if not i else self.spans[lo - 1][1]
                yield pos, pos, escape(fix[a:b], quote=False)
                continue
            if self.spans[lo][2] != self.spans[hi - 1][2]:
                raise ValueError('改写跨越段落、表格、媒体或链接，无法保持原结构')

            # 在内联样式边界按原文长度分摊连续替换，不把标签本身写入改句。
            left, head = lo, a
            for right in range(lo + 1, hi + 1):
                if right == hi or self.spans[right - 1][1] < self.spans[right][0]:
                    tail = a + round((b - a) * (right - lo) / (hi - lo))
                    yield self.spans[left][0], self.spans[right - 1][1], escape(fix[head:tail], quote=False)
                    left, head = right, tail


def replace(text, edits):
    chunks = []
    cursor = 0
    for start, end, value in edits:
        if not cursor <= start <= end <= len(text):
            raise ValueError('定位重叠或越界')
        chunks.extend((text[cursor:start], value))
        cursor = end
    return ''.join(chunks) + text[cursor:]


def apply(article, html, edits):
    """返回 (标题, 原结构 HTML)。任何核对失败都拒绝导出该篇，绝不回退到模糊搜索。"""
    if (not isinstance(article, dict) or not isinstance(article.get('title'), str)
            or not isinstance(article.get('lines'), list)
            or not all(isinstance(line, str) for line in article['lines'])):
        raise ValueError('原稿标题或正文格式有误')
    if not isinstance(html, str) or sha256(html.encode()).hexdigest() != article.get('sha'):
        raise ValueError('原始 HTML 指纹不一致')
    source = Original(html)
    lines = [article['title'], *article['lines']]
    if compact(''.join(lines[1:])) != compact(source.text):
        raise ValueError('样本全文与原始 HTML 不符')
    grouped = [[] for _ in lines]
    for edit in edits:
        if not isinstance(edit, dict):
            raise ValueError('改句格式有误')
        line, quote, fix = (edit.get(k) for k in ('line', 'quote', 'fix'))
        if (type(line) is not int or not 0 <= line < len(lines)
                or not isinstance(quote, str) or not quote or quote != quote.strip()
                or not isinstance(fix, str) or not fix.strip() or MASK.search(fix) or MASK.search(quote)):
            raise ValueError('改句位置、内容或占位符有误')
        start = lines[line].find(quote)
        if start < 0 or start != lines[line].rfind(quote):
            raise ValueError('引用缺失或在指定行中不唯一')
        grouped[line].append((start, start + len(quote), fix))

    patched, text_edits, html_edits = [], [], []
    offset = 0
    for line, (raw, changes) in enumerate(zip(lines, grouped)):
        changes.sort()
        after = replace(raw, changes)
        if changes and CONTACT.findall(raw) != CONTACT.findall(after):
            raise ValueError('改句影响联系方式')
        patched.append(after)
        if not line:
            continue
        for start, end, fix in changes:
            first = offset + len(compact(raw[:start]))
            last = offset + len(compact(raw[:end])) - 1
            lo, hi = source.visible[first], source.visible[last] + 1
            quote = raw[start:end]
            if source.text[lo:hi] != quote:
                short, body = compact(quote), compact(raw)
                if body.find(short) != body.rfind(short):
                    raise ValueError('忽略空白后同一行内原句有歧义')
                fix = preserve_spaces(source.text[lo:hi], quote, fix)
            text_edits.append((lo, hi, fix))
            html_edits.extend(source.changes(lo, hi, fix))
        offset += len(compact(raw))

    result = replace(html, html_edits)
    expected = replace(source.text, text_edits)
    check = Original(result)
    if (check.markup != source.markup or check.text != expected
            or compact(check.text) != compact(''.join(patched[1:]))):
        raise ValueError('导出后结构或可见全文不一致')
    if CONTACT.findall(source.text) != CONTACT.findall(check.text):
        raise ValueError('改句影响原始 HTML 中的联系方式')
    return patched[0], result
