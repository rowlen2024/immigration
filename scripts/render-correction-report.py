#!/usr/bin/env python3
"""把政策纠错评测 JSON 渲染为独立的中文 HTML，输入仅来自本地文件。"""

import argparse
import html
import json
import re
from dataclasses import dataclass
from pathlib import Path
from urllib.parse import urlsplit


def esc(value):
    """外部文字只作为 HTML 文本或引号包围的属性值，不拼入 JS 或 CSS。"""
    return html.escape("" if value is None else str(value))


def link(label, raw):
    url = str(raw or "").strip()
    try:
        parsed = urlsplit(url)
        valid = (parsed.scheme in ("http", "https") and parsed.hostname
                 and not parsed.username and not parsed.password
                 and not re.search(r"[\s\\\x00-\x1f\x7f]", url))
    except ValueError:
        valid = False
    if not valid:
        return f'<span class="muted">{esc(label)}（链接无效）</span>'
    return (f'<a href="{esc(url)}" target="_blank" rel="noopener noreferrer" '
            f'referrerpolicy="no-referrer">{esc(label or parsed.hostname)} ↗</a>')


def citations(pairs):
    return "".join(link(label, url) for label, url in (pairs or []))


def list_html(values):
    return "<ul>" + "".join(f"<li>{esc(v)}</li>" for v in values if v) + "</ul>"


def numbered_refs(item, size):
    matched, partial = set(), set()
    for name, group in (("match", matched), ("partial", partial)):
        for idx in item.get(name) or []:
            if type(idx) is not int or not 1 <= idx <= size:
                raise ValueError(f"{name} 中的参考序号越界，应从 1 起算")
            group.add(idx)
    if not partial <= matched:
        raise ValueError("partial 应为 match 的子集")
    return matched, partial


@dataclass
class Comparison:
    article: dict
    full: set
    partial: set
    missing: set
    pending_refs: set

    @classmethod
    def from_article(cls, article):
        # 以旧条目为分母，一处可关联多条新建议。完整覆盖优先于部分，待核不计入。
        size = len(article["old"])
        matched, full, pending = set(), set(), set()
        for item in article["new"]:
            indexes, partial = numbered_refs(item, size)
            matched.update(indexes)
            full.update(indexes - partial)
        for item in article.get("pending") or []:
            pending.update(numbered_refs(item, size)[0])
        return cls(article, full, matched - full, set(range(1, size + 1)) - matched, pending)

    @property
    def filters(self):
        a = self.article
        result = ["new" if a["new"] else "empty"]
        if a.get("supplement"):
            result.append("supplement")
        if a.get("pending"):
            result.append("pending")
        if self.missing:
            result.append("missing")
        if self.partial:
            result.append("partial")
        if a.get("limits") or a.get("revoked"):
            result.append("limits")
        return " ".join(result)


def priority(item):
    label = item.get("priority") or ""
    colors = {"优先改": "red", "优先修改": "red", "时效更新": "amber", "补限定": "blue", "补充条件": "blue"}
    tone = colors.get(label, "soft")
    return f'<span class="tag {tone}">{esc(label)}</span>' if label else ""


def evidence(item):
    parts = []
    if item.get("basis"):
        parts.append(f'<p class="basis"><b>依据</b>{esc(item["basis"])}</p>')
    if item.get("sources"):
        parts.append(f'<div class="links">{citations(item["sources"])}</div>')
    if item.get("extra"):
        parts.append(f'<div class="links extra"><b>补充来源</b>{citations(item["extra"])}</div>')
    return "".join(parts)


def excerpt(item, current):
    quote = esc(item.get("quote"))
    fix = esc(item.get("fix"))
    copy = '<button type="button" class="copy">复制改句</button>' if current else ""
    label = '建议改为' if current else '原候选改句'
    if current and not fix.strip():
        copy = ''
        fix = '本条无替换文案。'
    original = f'<div class="original"><b>原文</b><blockquote>{quote}</blockquote></div>' if quote else ""
    change = f'<div class="change"><div><b>{label}</b>{copy}</div><p>{fix}</p></div>' if fix else ""
    return original + change


def past(item, index, kind):
    return f"""
    <section class="past">
      <div class="meta"><b>参考 {index}</b><span>{esc(kind)}</span>{priority(item)}<span>{esc(item.get('pos'))}</span></div>
      <h4>{esc(item.get('problem'))}</h4>
      {excerpt(item, False)}{evidence(item)}
    </section>"""


def finding(comparison, item, index, current=True):
    article = comparison.article
    matched, partial = numbered_refs(item, len(article["old"]))
    related = "".join(past(article["old"][n-1], n, "部分对应" if n in partial else "对应")
                      for n in sorted(matched))
    assessment = esc(item.get("assessment"))
    if related:
        label = f"查看上次对应的 {len(matched)} 条参考"
        if partial:
            label += f" · 含部分对应 {len(partial)} 条"
    else:
        label = "本轮独有 · 查看对照说明"
    comparison_html = ""
    if related or assessment:
        # 快捷入口只定位未被其他建议完整覆盖的条目。
        target = " has-partial" if partial & comparison.partial else ""
        comparison_html = f"""
        <details class="related{target}">
          <summary>{label}</summary>
          <p class="assessment">{assessment}</p>
          <div class="old-grid">{related}</div>
        </details>"""
    flag = esc(item.get("flag") or "")
    style = "suggestion" if current else "pending-item"
    mark = priority(item) if current else '<span class="tag amber">未确认 · 不建议采用</span>'
    title = '建议' if current else '候选'
    if not current:
        flag = '　'.join(v for v in (flag, esc(item.get("priority"))) if v)
    return f"""
    <section class="finding {style}">
      <div class="primary">
      <div class="meta"><b>{title} {index:02}</b>{mark}<span>{esc(item.get("pos"))}</span><span class="flag">{flag}</span></div>
      <h3>{esc(item.get("problem"))}</h3>
      {excerpt(item, current)}
      {evidence(item)}
      </div>{comparison_html}
    </section>"""


def fold(name, label, content):
    return f'<details class="fold {name}"><summary>{label}</summary>{content}</details>' if content else ""


def paragraph_preview(article):
    """edits 由上游合并本轮建议生成。展示层不从候选或参考结果拼接改文。"""
    if not article["new"]:
        return ""
    sections = []
    for edit in article.get("edits") or []:
        before, after = edit["before"], edit["after"]
        if not after.strip() or before == after:
            continue
        sections.append(f"""
          <section class="paragraph">
            <h3>{esc(edit["pos"])}</h3>
            <div class="original"><b>改前</b><blockquote>{esc(before)}</blockquote></div>
            <div class="change"><div><b>改后</b><button type="button" class="copy">复制改后段落</button></div>
              <p>{esc(after)}</p></div>
          </section>""")
    if not sections:
        return ""
    return fold("edits", f"查看改后段落 · {len(sections)} 段",
                '<p class="muted">仅合并本轮建议。预览和复制都在本地完成，不会更改线上文章。</p>' + "".join(sections))


def article_html(c):
    a = c.article
    pending = a.get("pending") or []
    limits = a.get("limits") or []
    revoked = a.get("revoked") or []
    notes = []
    if limits:
        notes.append(f'<h4>核查限制</h4>{list_html(limits)}')
    if revoked:
        notes.append(f'<h4>已撤回的判断</h4>{list_html(revoked)}')
    details = fold("limits", "研究限制与撤回记录", "".join(notes))
    detail_text = f"""
      <div class="score"><span>上次参考 <b>{len(a["old"])}</b></span>
      <span>完整对应 <b>{len(c.full)}</b></span><span>部分对应 <b>{len(c.partial)}</b></span>
      <span>未对应 <b>{len(c.missing)}</b></span></div>
      <p>{esc(a.get('case'))}</p>
      <p class="muted">{esc(a.get("usage"))}</p>"""
    detail = fold("case", "本篇对照统计与用量", detail_text)
    verdict = f'<p class="takeaway"><b>{esc(a.get("verdict"))}</b>　{esc(a.get("comment"))}</p>'
    corrections = "".join(
        f'<section class="finding"><div class="primary"><div class="meta"><b>对照后补充 · 不计入系统成绩</b>'
        f'<span>{esc(x["pos"])}</span></div><h3>{esc(x["problem"])}</h3>'
        f'{excerpt(x,True)}{evidence(x)}</div></section>' for x in a.get('supplement') or [])
    suggestions = "".join(finding(c, item, n) for n, item in enumerate(a["new"], 1))
    if not suggestions:
        suggestions = '<p class="blank">系统未列出可以直接使用的改句。未确认的内容保持原文。</p>'
    omitted = ""
    if c.missing:
        old = "".join(past(a["old"][i-1], i, "仅见于未确认候选" if i in c.pending_refs else "本轮建议未对应")
                      for i in sorted(c.missing))
        omitted = fold("missing", f"上次有、本轮建议未对应的参考项 · {len(c.missing)} 条",
                       f'<p class="muted">保留上次结果供对照，不作为本轮修改建议。</p><div class="old-grid">{old}</div>')
    waiting = ""
    if pending:
        items = "".join(finding(c, item, n, False) for n, item in enumerate(pending, 1))
        waiting = fold("pending", f"未确认的候选 · {len(pending)} 条",
                       f'<p class="muted">仅供检查调查过程。这些候选不计入建议，不提供复制改句操作。</p>{items}')
    flags = []
    for name, size, label in (("pending", len(pending), "未确认"), ("missing", len(c.missing), "参考未对应"),
                              ("partial", len(c.partial), "部分对应"), ("limits", len(limits)+len(revoked), "限制及撤回")):
        if size:
            flags.append(f'<button class="jump" data-to="{name}">{label} {size}</button>')
    source = link("线上原文", a["url"]) if a.get("url") else ""
    return f"""
    <article id="article-{a['id']}">
      <div class="meta"><b>#{a["id"]}</b><span>{esc(a.get('status'))}</span>{source}</div>
      <h2 tabindex="-1">{esc(a["title"])}</h2>
      {verdict}
      <div class="counts"><b>本轮建议 {len(a["new"])} 条</b>{"".join(flags)}</div>
      {paragraph_preview(a)}{detail}{details}
      {corrections}{suggestions}
      {waiting}{omitted}
    </article>"""


def directory(c):
    a = c.article
    return f"""
    <a class="row" href="#article-{a['id']}" data-groups="{c.filters}">
      <b>#{a["id"]}</b><span>{esc(a["title"])}</span><i>{len(a["new"])}</i>
    </a>"""


def render(data):
    articles = [Comparison.from_article(a) for a in data["articles"]]
    ids = [c.article["id"] for c in articles]
    if not ids or any(type(i) is not int or i <= 0 for i in ids) or len(set(ids)) != len(ids):
        raise ValueError("文章编号须为互不重复的正整数")
    total = len(ids)
    stats = [("系统建议保留", sum(len(c.article["new"]) for c in articles), "条"),
             ("对照后补充", sum(len(c.article.get("supplement") or []) for c in articles), "条"),
             ("暂不修改", sum(len(c.article.get("pending") or []) for c in articles), "条")]
    numbers = "".join(f'<div><small>{label}</small><strong>{n}</strong> {unit}</div>' for label, n, unit in stats)
    filters = [("all", "全部"), ("new", "有系统建议"), ("empty", "无系统建议"), ("supplement","对照后补充"), ("pending", "有未确认"),
               ("missing", "有遗漏"), ("partial", "部分对应"), ("limits", "限制及撤回")]
    choices = "".join(f'<option value="{v}">{label}</option>' for v, label in filters)
    counts = (sum(len(c.article["old"]) for c in articles), sum(len(c.full) for c in articles),
              sum(len(c.partial) for c in articles), sum(len(c.missing) for c in articles))
    return f"""<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>{total} 篇文章 · 政策纠错建议</title><style>{CSS}</style></head>
<body>
<header><div class="wrap mast">
  <div><div class="brand">北极星移民　/　内容校订</div><h1>政策纠错建议 <span>{total} 篇文章</span></h1></div>
  <div class="metrics">{numbers}</div>
  <p>{esc(data.get('summary'))}</p>
</div></header>
<div class="wrap">
  <details class="method"><summary>查看整体对照、统计口径与研究限制</summary>
    <p>上次共 {counts[0]} 条参考。本轮完整对应 {counts[1]} 条，部分对应 {counts[2]} 条，未对应 {counts[3]} 条。</p>
    <p>按上次参考项去重，同一条如有完整对应则不再计部分对应。未确认候选不计入结果。“有遗漏”指存在未对应参考项，不代表上次判断一定正确。配对数不能代替准确率。</p>
    <p>{esc(data.get("method"))}</p>{list_html(data.get("notes") or [])}
  </details>
  <div class="layout">
    <aside>
      <div class="search">
        <div class="tools"><h2>文章目录</h2><button id="reset">重置</button></div>
        <label><input id="query" type="search" aria-label="按文章编号或标题搜索" placeholder="搜索编号或标题"></label>
        <div class="tools"><select id="filter" aria-label="筛选文章">{choices}</select>
          <button id="toggle" aria-controls="list" aria-expanded="false">展开目录</button>
          <span id="total" aria-live="polite">{total} 篇</span>
        </div>
      </div>
      <nav id="list" aria-label="文章目录">{"".join(directory(c) for c in articles)}</nav>
    </aside>
    <main>
      <div class="tools pager">
        <span id="index" aria-live="polite"></span><span class="spacer"></span>
        <button id="prev">← 上一篇</button><button id="next">下一篇 →</button><button id="print">打印本篇</button>
      </div>
      <p class="blank" id="no-results" hidden>没有匹配的文章。请更换关键词或重置筛选。</p>
      {"".join(article_html(c) for c in articles)}
      <footer>仅展示审阅结果。复制改句不会更改已发布的文章。</footer>
    </main>
  </div>
</div>
<button id="back" hidden>回到顶部 ↑</button><div id="notice" role="status"></div>
<script>{JS}</script></body></html>"""


CSS = """
.takeaway{background:#edf6f2;color:#1c4944;padding:13px 15px;border-radius:8px;line-height:1.7}
:root {
  --ink:#173638; --soft:#536964; --teal:#00695d; --deep:#103c3a; --line:#d7e1dd;
  --paper:#f4f6f3; --pale:#ebf3ec; --rust:#973b28; --shadow:0 3px 12px #16272205;
}
* { box-sizing:border-box }
body { margin:0; font:15px/1.7 system-ui,"Microsoft YaHei","PingFang SC",sans-serif;
  color:var(--ink); background:var(--paper); font-variant-numeric:tabular-nums; overflow-wrap:anywhere }
html { scroll-padding-top:70px }
[hidden], p:empty, ul:empty, .flag:empty { display:none!important }
h1,h2,h3,h4,blockquote,p,ul { margin:0 }
h2,h3,h4 { line-height:1.5 }
p,blockquote { white-space:pre-line }
ul { padding-left:1.3em }
b,strong,h1,h2,h3,h4 { font-weight:660 }
a { color:var(--teal); text-underline-offset:4px; text-decoration-thickness:1px }
a:hover { color:var(--rust) }
button,input,select { font:inherit; color:inherit }
button,summary,select { cursor:pointer }
button { background:none; border:0; padding:2px 0; color:var(--teal); font-weight:620; font-size:13px }
button:hover:not(:disabled),summary:hover { color:#9a4c20 }
button:disabled { color:#81918e; cursor:default }
:focus-visible { outline:3px solid #cf9428; outline-offset:2px }
h2:focus { outline:0 }
.wrap { width:min(1248px,94%); margin:auto }
.muted,footer { color:var(--soft); font-size:13px }
header { background:var(--deep); border-top:4px solid #d6b16d; color:white }
.mast { padding:22px 0; display:grid; grid-template-columns:1fr auto; gap:10px; align-items:center }
.brand { color:#c9ded6; font-size:13px; letter-spacing:1.6px }
h1 { font-size:clamp(24px,3.1vw,34px); line-height:1.35; margin-top:5px }
h1 span { font-size:15px; color:#cee3db; vertical-align:middle; margin-left:7px; font-weight:500 }
.mast p { grid-column:1/-1; color:#e1f0e9; font-size:14px }
.metrics { display:flex; align-items:center; gap:28px }
.metrics div { font-size:13px; color:#bde0d6 }
.metrics strong { color:#fff; font-size:28px; line-height:1.33; margin-right:2px }
.metrics div:first-child strong { color:#ffdea2 }
.metrics small { display:block; font-size:13px; margin-bottom:2px }
.method { color:var(--soft); padding:12px 1px; font-size:13px }
.method summary, .fold summary, .related summary { width:fit-content; font-weight:610 }
.method p,.method ul { margin:6px 0 0 14px; max-width:1000px }
.layout { display:grid; grid-template-columns:304px minmax(0,1fr); gap:25px; align-items:start }
aside { position:sticky; top:12px; border:1px solid var(--line); border-radius:11px; overflow:hidden;
  background:white; box-shadow:var(--shadow); max-height:calc(100vh - 24px); display:flex; flex-direction:column }
.search { padding:13px 15px }
.tools,.meta,.counts,.links,.change>div,.score { display:flex; align-items:center; gap:10px; flex-wrap:wrap }
.tools { font-size:13px; justify-content:space-between; color:var(--soft) }
.tools h2 { font-size:16px; color:var(--ink) }
.search input,.search select { width:100%; border-radius:6px; padding:7px 10px; border:1px solid #c9d6d1;
  background:#f7faf7; font-size:14px; color:var(--ink) }
.search input { margin:10px 0 }
.search select { width:auto; min-width:128px; background:white }
nav { overflow:auto; scrollbar-width:thin; overscroll-behavior:contain; border-top:1px solid var(--line) }
.row { display:grid; grid-template-columns:42px 1fr 25px; align-items:start; gap:6px; color:var(--ink); text-decoration:none;
  border-bottom:1px solid #e7ebe7; font-size:13px; line-height:1.6; padding:12px 10px }
.row:focus-visible { outline-offset:-3px }
.row b { color:var(--teal); font-size:12px }
.row i { font-size:12px; text-align:center; font-style:normal; border-radius:5px; background:#edf1ee; color:var(--soft) }
.row:hover { background:#f6f8f4 }
.row[aria-current] { background:#e3f2eb; box-shadow:inset 4px 0 var(--teal) }
.row[aria-current] i { color:white; background:var(--teal) }
.row span { display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden }
#toggle { display:none }
main { min-width:0; container-type:inline-size }
.pager { display:none; position:sticky; top:0; z-index:3; margin-bottom:14px; padding:7px 0;
  background:var(--paper); border-bottom:1px solid var(--line); gap:12px }
.ready .pager { display:flex }
.spacer { flex:1 }
.pager button { padding:4px 8px }
.pager #print { background:white; border:1px solid var(--line); border-radius:6px; padding-inline:13px }
article > h2 { font-size:clamp(20px,2.25vw,25px); margin:6px 0 10px }
.meta { font-size:13px; color:var(--soft); gap:8px }
.meta b { color:var(--teal) }
article > .meta { gap:14px }
article > .meta b { font-size:15px }
article > .meta a { margin-left:auto }
.counts { gap:6px 12px; font-size:14px; margin:6px 0 }
.counts b { color:var(--teal) }
.jump { font-size:13px; color:var(--soft); text-decoration:underline; text-underline-offset:4px }
.fold { padding:5px 0; font-size:14px; color:var(--soft) }
.fold[open] { margin:10px 0; padding:12px 15px; border-radius:8px; background:#e8eee9 }
.fold[open]>summary { color:var(--ink); margin-bottom:10px }
.edits { color:var(--teal) }
.paragraph { margin-top:12px; padding:12px; background:#fff; border-radius:8px }
.paragraph h3 { font-size:15px; margin-bottom:8px }
.paragraph p,.paragraph blockquote { white-space:pre-wrap; font-size:15px }
.score { gap:4px 15px; font-size:13px; margin-bottom:7px }
.score b { color:var(--teal) }
.case p+p { margin-top:3px }
.case p b:empty { display:none }
.limits { color:#805322 }
.limits[open],.pending[open] { background:#fff5e1 }
.limits h4 { margin:6px 0 3px }
.finding,.past,.blank { border:1px solid var(--line); border-radius:10px; background:#fff;
  margin-top:14px; overflow:hidden; color:var(--ink); box-shadow:var(--shadow) }
.suggestion { border-top:3px solid #6fa794 }
.suggestion:has(>.primary .red) { border-top-color:#cc816d }
.pending-item { border-color:#e6d9ba }
.primary,.past,.blank { padding:17px 20px }
.blank { color:var(--soft); font-size:14px }
.primary h3 { font-size:18px; margin:9px 0 12px }
.tag { display:inline-block; font-size:12px; line-height:1.7; border-radius:5px; font-weight:660; padding:1px 8px }
.red { color:var(--rust); background:#ffede6 }
.amber { color:#754a06; background:#ffefcc }
.blue { color:#36557a; background:#e7f0fc }
.soft { color:var(--soft); background:#ebefea }
.flag { margin-left:auto; color:#785834 }
.original { padding:10px 14px; border-left:3px solid #dfb681; background:#fcf6ec; border-radius:0 5px 5px 0; color:#5a3f2d }
.original b,.change b,.basis b,.extra b { color:var(--soft); font-size:13px }
.original b { color:#836040 }
.change { margin-top:10px; padding:11px 14px 13px; border-radius:6px; background:#e7f4eb; color:#123e34 }
.change>div { justify-content:space-between; margin-bottom:3px }
.suggestion>.primary .change b { color:var(--teal) }
.copy { border:1px solid #9ecab6; border-radius:6px; font-size:12px; padding:3px 10px; background:#f8fffa }
.basis { margin-top:13px }
.basis b { margin-right:10px }
.links { margin-top:6px; font-size:13px; gap:6px 14px; line-height:1.6 }
.related { border-top:1px solid var(--line); padding:10px 20px; color:var(--soft); font-size:13px }
.related[open] { background:#f8faf8; padding-block:16px }
.assessment { font-size:14px; margin:6px 0 0 }
.past { padding:14px; font-size:14px; box-shadow:none }
.past h4 { font-size:15px; margin:8px 0 }
.past .change,.pending-item .change { background:#eff3f4; color:#324b50 }
.missing,.pending { padding:13px 16px; margin:16px 0; background:#e8eee9; border-radius:8px }
.pending { background:#fff5e1; color:#754a06 }
.pending .finding { font-size:14px }
.old-grid { display:grid; gap:0 10px }
footer { margin:24px 0 64px }
#back { position:fixed; bottom:12px; right:15px; border-radius:20px; background:var(--deep);
  color:white; padding:7px 13px; z-index:8 }
#notice:not(:empty) { position:fixed; bottom:42px; left:50%; transform:translateX(-50%); color:#fff;
  background:#113b38; font-size:14px; padding:9px 16px; border-radius:7px; z-index:9 }
@container (min-width:720px) {
  .paragraph { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); column-gap:12px }
  .paragraph h3 { grid-column:1/-1 }
  .paragraph .change { margin-top:0 }
  .finding:has(>.related[open]) { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)) }
  .related[open] { border:0; border-left:1px solid var(--line); padding-inline:15px }
  .missing .old-grid { grid-template-columns:repeat(2,minmax(0,1fr)) }
}
@media (max-width:1020px) {
  .layout { grid-template-columns:258px minmax(0,1fr); gap:16px }
}
@media (max-width:840px) {
  .layout { display:block }
  aside { position:static; max-height:none; margin-bottom:10px }
  .ready nav:not(.open) { display:none }
  .ready #toggle { display:block }
  nav { max-height:45vh }
  .metrics { gap:17px }
  .search { padding:9px 13px }
  .search input { margin:7px 0 }
  .pager { gap:5px; padding:7px 0 }
  .pager #print { display:none }
}
@media (max-width:630px) {
  .wrap { width:93% }
  .mast { display:flex; flex-direction:column; align-items:stretch; gap:9px; padding:15px 0 }
  .metrics { gap:0; justify-content:space-between }
  .metrics div { font-size:12px }
  .metrics strong { font-size:20px }
  .metrics small { display:inline; font-size:12px; margin-right:4px }
  .mast p { font-size:13px }
  .method { padding:10px 0 }
  .primary,.past,.related,.fold[open],.blank { padding-inline:12px }
  .primary h3 { font-size:17px }
  .primary { padding-block:14px }
  .counts { gap:3px 10px }
  .original,.change { padding:10px }
  .pager button { padding:4px }
}
@media (max-width:360px) {
  .metrics small { display:block }
}
@media print {
  :root { --paper:#fff; --ink:#161f1f }
  header, .brand, .metrics div, .metrics strong, .mast p, h1 span { background:white!important; color:#222!important }
  .layout,.mast { display:block }
  .wrap { width:100% }
  aside,button,.method,.ready .pager,.metrics,footer,.mast p { display:none }
  header { border:0 }
  .mast { padding:0 0 12px }
  .brand,h1,h1 span { font-size:13px; font-weight:500 }
  article:not([hidden]) + article:not([hidden]) { break-before:page }
  .finding,.past { break-inside:avoid; overflow:visible }
  .finding h3,h2 { break-after:avoid }
}
"""

JS = """
const get = id => document.getElementById(id);
const list = get('list'), main = document.querySelector('main');
const mobile = matchMedia('(max-width:840px)');
const rows = Array.from(list.querySelectorAll('.row'), el => ({
  el, article:get(el.hash.slice(1)), groups:el.dataset.groups.split(' '),
  id:el.querySelector('b').textContent, title:el.querySelector('span').textContent.toLowerCase()
}));
let visible = rows, current = null, toast;
function toggleList(show) {
  list.classList.toggle('open', show);
  get('toggle').setAttribute('aria-expanded', String(show));
  get('toggle').textContent = show ? '收起目录' : '展开目录';
}
function syncList() {
  if (!current || !list.clientHeight) return;
  const box = list.getBoundingClientRect(), row=current.el.getBoundingClientRect();
  if (row.top < box.top || row.bottom > box.bottom) {
    list.scrollTop += row.top - box.top - (list.clientHeight - row.height) / 2;
  }
}
function select(row, navigate=false) {
  if (current) {
    current.el.removeAttribute('aria-current');
    current.article.hidden=true;
  }
  current = row || null;
  const i=visible.indexOf(current);
  get('no-results').hidden=!!current;
  get('index').textContent=current ? '第 '+(i+1)+' / '+visible.length+' 篇' : '无结果';
  get('total').textContent=visible.length+' 篇';
  get('prev').disabled=i<1;
  get('next').disabled=i<0 || i===visible.length-1;
  get('print').disabled=!current;
  if (!current) return;
  current.el.setAttribute('aria-current','page');
  current.article.hidden=false;
  if (navigate) {
    toggleList(false);
    current.article.querySelector('h2').focus({preventScroll:true});
    main.scrollIntoView({block:'start'});
  }
  if (navigate || location.hash) {
    // 当前文章可被收藏。某些浏览器不允许在本地页面变更地址。
    try { history.replaceState(null,'',current.el.hash); } catch {}
  }
  syncList();
}
function filter(reset=false) {
  const q=get('query').value.trim().toLowerCase(), group=get('filter').value;
  const exact=/^#[0-9]+$/.test(q);
  visible=rows.filter(row=>{
    const ok=(group==='all' || row.groups.includes(group)) &&
        (exact ? q===row.id : row.title.includes(q)||row.id.includes(q));
    row.el.hidden=!ok;
    return ok;
  });
  const chosen=reset ? visible.find(r=>r.groups.includes('new')) :
    visible.find(r=>r.id==='#'+q) || current;
  select(visible.includes(chosen) ? chosen : visible[0]);
}
function showHash(){
  const row=rows.find(r=>r.el.hash===location.hash);
  if(row){
    if(!visible.includes(row)){get('query').value='';get('filter').value='all';filter()}
    select(row,true);
  } else filter(true);
}
get('query').addEventListener('input',()=>{
  filter();
  if(mobile.matches && visible.length>1)toggleList(true);
  if(mobile.matches && visible.length<=1)toggleList(false);
  if(!mobile.matches && main.getBoundingClientRect().top<0)main.scrollIntoView();
});
get('filter').onchange=()=>{
  filter();
  if(mobile.matches)toggleList(visible.length>1);
  else if(main.getBoundingClientRect().top<0)main.scrollIntoView();
};
get('reset').onclick=()=>{
  get('query').value='';get('filter').value='all';toggleList(false);
  main.querySelectorAll('details[open]').forEach(d=>d.open=false);
  filter(true);
  try { history.replaceState(null,'',location.href.split('#')[0]); } catch {}
  window.scrollTo(0,0);
};
get('toggle').onclick=()=>{toggleList(!list.classList.contains('open'));syncList()};
get('prev').onclick=()=>select(visible[visible.indexOf(current)-1],true);
get('next').onclick=()=>select(visible[visible.indexOf(current)+1],true);
get('print').onclick=()=>window.print();
get('back').onclick=()=>window.scrollTo(0,0);
rows.forEach(row=>{
  row.article.hidden=true;
  row.el.onclick=e=>{
    if(e.metaKey||e.ctrlKey||e.altKey||e.shiftKey)return;
    e.preventDefault();
    select(row,true);
  };
});
function announce(text) {
  clearTimeout(toast);
  get('notice').textContent=text;
  toast=setTimeout(()=>get('notice').textContent='',2200);
}
async function copyText(el) {
  const label=el.closest('.paragraph')?'改后段落':'建议改句';
  try {
    await navigator.clipboard.writeText(el.textContent);
    announce('已复制'+label);
  } catch {
    const range=document.createRange(),selection=window.getSelection();
    range.selectNodeContents(el);
    selection.removeAllRanges();selection.addRange(range);
    let ok=false;
    try {ok=document.execCommand('copy')} catch {}
    if(ok)selection.removeAllRanges();
    announce(ok?'已复制'+label:'已选中'+label+'，请手动复制');
  }
}
main.addEventListener('click',e=>{
  const el=e.target.closest('button');
  if(!el)return;
  if(el.classList.contains('copy'))copyText(el.closest('.change').querySelector('p'));
  if(el.classList.contains('jump')){
    const target=el.dataset.to;
    const fold=target==='partial'
      ? current.article.querySelector('.suggestion .related.has-partial')
      : current.article.querySelector('.fold.'+target);
    if(fold){
      fold.open=true;
      fold.querySelector('summary').focus({preventScroll:true});
      fold.scrollIntoView({block:'start'});
    }
  }
});
window.addEventListener('hashchange',showHash);
window.addEventListener('scroll',()=>get('back').hidden=window.scrollY<520,{passive:true});
document.body.classList.add('ready');
showHash();
"""


def main():
    args = argparse.ArgumentParser(description="生成可离线查看的政策纠错报告")
    args.add_argument("source", type=Path, help="UTF-8 对照数据")
    args.add_argument("output", type=Path, help="输出 .html 文件")
    options = args.parse_args()
    if options.output.suffix.lower() != ".html" or options.source.resolve() == options.output.resolve():
        args.error("输出须为独立的 HTML 文件")
    page = render(json.loads(options.source.read_text(encoding="utf-8-sig")))
    options.output.write_text(page, encoding="utf-8")
    print(options.output)


if __name__ == "__main__":
    main()
