#!/usr/bin/env python3
"""把第二阶段 B 的文章、改稿和三轮对照数据生成为单文件离线报告。"""

import argparse
import base64
import hashlib
import html
import json
import re
from collections import Counter, defaultdict
from difflib import SequenceMatcher
from pathlib import Path
from urllib.parse import urlsplit


OUTCOMES = ('完整', '部分', '未对应')
GROUPS = {'same': '同批复测', 'fresh': '新增验证'}


def esc(value):
    """外部数据只进文本节点、引号包围的属性，永不插入脚本和样式。"""
    return html.escape('' if value is None else str(value))


def link(source):
    if isinstance(source, dict):
        title, url = source.get('title'), source.get('url')
    else:
        title, url = source
    url = str(url or '').strip()
    try:
        parsed = urlsplit(url)
        valid = (parsed.scheme == 'https' and parsed.hostname and parsed.username is None
                 and parsed.password is None and parsed.port in (None, 443)
                 and not re.search(r'[\s\\\x00-\x1f\x7f]', url))
    except ValueError:
        valid = False
    if not valid:
        return f'<span>{esc(title or "来源")}（链接不可用）</span>'
    return (f'<a href="{esc(url)}" target="_blank" rel="noopener noreferrer" '
            f'referrerpolicy="no-referrer">{esc(title or parsed.hostname)} ↗</a>')


def changes(article):
    """按原段落定位，验证一一对应、无覆盖，再核对展示稿等于上游全文。"""
    lines, after = article['lines'], article['after']
    if (not lines or len(lines) != len(after) or lines[0] != article['title']
            or any(not isinstance(value, str) for value in lines + after)):
        raise ValueError('全文段落或标题与底稿不一致')
    edits = defaultdict(list)
    for n, item in enumerate(article['edits'], 1):
        i, quote, fix = item['line'], item['quote'], item['fix']
        if (type(i) is not int or not 0 <= i < len(lines) or not isinstance(quote, str)
                or not isinstance(fix, str) or not quote or quote == fix):
            raise ValueError('改句位置或文字无效')
        start = lines[i].find(quote)
        if start < 0 or start != lines[i].rfind(quote):
            raise ValueError('改句缺失或无法唯一定位')
        edits[i].append((start, n, quote, fix))
    for i, line in enumerate(lines):
        rebuilt = []
        last = 0
        for start, _, quote, fix in sorted(edits.get(i, [])):
            if start < last:
                raise ValueError('改句相互覆盖')
            rebuilt.extend((line[last:start], fix))
            last = start + len(quote)
        rebuilt.append(line[last:])
        if ''.join(rebuilt) != after[i]:
            raise ValueError(f'#{article["id"]} 第 {i} 段改稿与建议不一致')
    return edits


def diff(quote, fix):
    """仅在对应的替换片段内比较字符，避免同句跨行匹配。"""
    left, right = [], []
    for kind, i, j, k, end in SequenceMatcher(None, quote, fix, autojunk=False).get_opcodes():
        before, after = esc(quote[i:j]), esc(fix[k:end])
        if kind == 'equal':
            left.append(before)
            right.append(after)
        else:
            if before:
                left.append(f'<del>{before}</del>')
            if after:
                right.append(f'<ins>{after}</ins>')
    return ''.join(left), ''.join(right)


def passage(i, line, replacements):
    left, right, refs = [], [], []
    last = 0
    for start, n, quote, fix in sorted(replacements):
        unchanged = esc(line[last:start])
        before, after = diff(quote, fix)
        left.extend((unchanged, before))
        right.extend((unchanged, after))
        last = start + len(quote)
        refs.append(f'<button data-edit="{n}" aria-label="查看修改 {n} 的依据">修改 {n} ↗</button>')
    left.append(esc(line[last:]))
    right.append(esc(line[last:]))
    tag = 'h3' if i == 0 else 'p'
    mode = 'changed' if replacements else 'kept'
    foot = f'<div class="references">{"".join(refs)}</div>' if refs else ''
    return (f'<div class="pair {mode}" data-line="{i}">'
            f'<{tag} class="before">{"".join(left)}</{tag}>'
            f'<{tag} class="after">{"".join(right)}</{tag}>{foot}</div>')


def position(line):
    if line == 0:
        return '标题'
    return f'第 {line} 段' if type(line) is int and line > 0 else ''


def outcome(label, value):
    tone = ('full', 'part', 'miss')[OUTCOMES.index(value)]
    return f'<span class="badge {tone}">{label} · {value}</span>'


def finding(item, n, group):
    label = position(item.get('line')) or item.get('pos')
    meta = f'<b>{n:02}</b><span>{esc(item.get("priority"))}</span><span>{esc(label)}</span>'
    if group == 'old':
        meta += outcome('A', item['a']) + outcome('B', item['b'])
    elif group == 'blind':
        meta += outcome('B', item['b'])
    sources = ''.join(link(s) for s in item.get('sources') or [])
    evidence = ''
    if item.get('basis'):
        evidence = f'<p class="basis"><b>依据</b>{esc(item["basis"])}</p>'
    excerpt = ''
    for key, title in (('quote', '原文'), ('fix', '改为' if group == 'edit' else '当时建议')):
        if item.get(key):
            excerpt += f'<div class="{key}"><b>{title}</b><p>{esc(item[key])}</p></div>'
    actions = ''
    if group == 'edit':
        if item.get('warning'):
            evidence += f'<p class="caution"><b>不建议采用</b>{esc(item["warning"])}</p>'
        actions = f'<button class="locate" data-passage="{item["line"]}">回到全文</button>'
        if item.get('fix'):
            actions += '<button class="copy-edit">复制改句</button>'
        else:
            excerpt += '<div class="fix"><b>处理</b><p>删除这段文字</p></div>'
    return f"""
    <section class="finding {group}" data-index="{n}" tabindex="-1">
      <div class="labels">{meta}{actions}</div>
      <h3>{esc(item.get("problem"))}</h3>
      {excerpt}{evidence}<div class="sources">{sources}</div>
    </section>"""


def findings(items, group):
    return ''.join(finding(item, n, group) for n, item in enumerate(items, 1))


def bullets(lines):
    return '<ul>' + ''.join(f'<li>{esc(s)}</li>' for s in lines) + '</ul>' if lines else ''


def score_table(rows, blind=False):
    stats = []
    methods = [('b', 'B · 本轮')] if blind else [('a', 'A · 第二阶段'), ('b', 'B · 本轮')]
    label = '独立盲查' if blind else '最早直接审核'
    for key, name in methods:
        counts = Counter(item[key] for item in rows)
        cells = ''.join(f'<td>{counts[v]}</td>' for v in OUTCOMES)
        stats.append(f'<tr><th scope="row">{name}</th>{cells}</tr>')
    return f"""
      <table>
        <caption>与{label}的 {len(rows)} 条参考逐项对照</caption>
        <thead><tr><th>方式</th><th>完整</th><th>部分</th><th>未对应</th></tr></thead>
        <tbody>{"".join(stats)}</tbody>
      </table>"""


def record(a):
    history = ''
    old = a.get('old') or []
    if a['group'] == 'same':
        previous = a.get('a') or []
        history = f"""
          {score_table(old)}
          <p class="fine">按直接审核条目计数，同一条只算一次。对应程度不代表政策准确率。</p>
          <details open><summary>最早直接审核 · {len(old)} 条</summary>
            {findings(old, "old")}</details>
          <details><summary>第二阶段 A · {len(previous)} 条</summary>
            {findings(previous, "archive")}</details>"""
    elif a.get('blind') or old:
        blind = a.get('blind') or {}
        links = ''.join(link(s) for s in blind.get('links') or [])
        history = f"""
          <h3>独立盲查</h3>
          <p>{esc(blind.get("comment"))}</p>
          <p class="fine">{esc(blind.get("limits"))}</p>
          <div class="sources">{links}</div>
          {score_table(old, True) if old else ""}
          {findings(old, "blind")}"""
    if history:
        history += f'<button data-view="evidence" class="see-b">查看本轮 B 的 {len(a["edits"])} 条修改及依据 →</button>'
    limits = bullets(a.get('limits'))
    notes = f'<details><summary>核查范围与限制</summary>{limits}</details>' if limits else ''
    return f"""
      <p class="intro">{esc(a.get("comment"))}</p>
      <p class="fine">{esc(a.get("usage"))}</p>
      {notes}{history}"""


def entry(a, highlighted):
    edits = changes(a)
    count = len(a['edits'])
    held = a.get('held', 0)
    if type(held) is not int or held < 0 or type(a['checked']) is not bool:
        raise ValueError('核查状态或暂缓条数有误')
    state = '已联网核查' if a['checked'] else '核查未完成'
    state += f' · 暂缓 {held} 条' if held else ''
    if not count:
        reason = '本次保留原文，未自动改写。' if a['checked'] else '核查未完成，保留原文。'
    else:
        reason = ''
    if any(x.get('warning') for x in a['edits']):
        reason = '该稿保留了系统原始输出。质检发现部分改句不宜采用，详见「修改依据」。'
    copy = '复制优化稿' if count else '复制全文'
    rows = ''.join(passage(i, line, edits.get(i, [])) for i, line in enumerate(a['lines']))
    archive = '三轮对照' if a['group'] == 'same' else '盲查对照' if a.get('blind') or a.get('old') else '验证记录'
    disabled = '' if count else ' disabled'
    initial = '' if highlighted else ' hidden'
    return f"""
    <article id="article-{a['id']}" data-group="{a['group']}" data-count="{count}"
             data-held="{held}" data-checked="{int(a['checked'])}" data-view="text" data-side="pair"{initial}>
      <div class="article-label">
        <span class="serial">#{a['id']}</span><b>{GROUPS[a['group']]}</b><span>{state}</span>
      </div>
      <h2 tabindex="-1">{esc(a['title'])}</h2>
      <div class="tabs">
        <div class="actions" role="group" aria-label="阅读内容">
          <button data-view="text" aria-pressed="true">全文对比</button>
          <button data-view="evidence" aria-pressed="false">修改依据 <b>{count}</b></button>
          <button data-view="record" aria-pressed="false">{archive}</button>
        </div>
        <button class="copy-all">{copy}</button>
      </div>
      <div class="reading">
        <div class="tools">
          <div class="sides" role="group" aria-label="切换版本">
            <button data-side="pair" aria-pressed="true">对照</button>
            <button data-side="before" aria-pressed="false">原文</button>
            <button data-side="after" aria-pressed="false">优化稿</button>
          </div>
          <label><input type="checkbox" class="only"{disabled}>只看改动</label>
          <button class="jump"{disabled}>定位改动 ↓</button>
        </div>
        <div class="paper">
          <div class="versions"><b class="before">原文</b><b class="after">优化稿</b></div>
          <div class="reminder">{reason}</div>
          {rows}
        </div>
        <p class="fine end">本地文字对照，未改动线上文章。复制全文包含标题和全部段落。</p>
      </div>
      <div class="evidence" hidden>
        <p class="intro">{esc(a.get("comment"))}</p>
        <p class="reminder">{reason}</p>
        {findings(a["edits"], "edit")}
      </div>
      <div class="record" hidden>{record(a)}</div>
    </article>"""


def directory_item(a):
    count = len(a['edits'])
    name = f'{count} 处' if count else '保留原文'
    if not a['checked']:
        name = '未完成'
    return f"""
    <a class="row" href="#article-{a['id']}">
      <small>#{a['id']} · {GROUPS[a['group']]}<span>{name}</span></small>
      <span>{esc(a['title'])}</span>
    </a>"""


def overview(data):
    articles = data['articles']
    metrics = ''.join(
        f'<div><span>{esc(m["label"])}</span><b>{esc(m["value"])}</b><small>{esc(m.get("note"))}</small></div>'
        for m in data.get('metrics') or [])
    old = [item for a in articles if a['group'] == 'same' for item in a.get('old') or []]
    blind = [item for a in articles if a['group'] == 'fresh' for item in a.get('old') or []]
    scores = score_table(old) if old else ''
    if blind:
        scores += score_table(blind, True)
    rows = []
    for a in articles:
        refs = a.get('old') or []
        comparison = ''
        if a['group'] == 'fresh':
            comparison = '<span>新增验证</span>'
        keys = 'ab' if a['group'] == 'same' else 'b' if a.get('blind') or refs else ''
        for key in keys:
            counts = Counter(item[key] for item in refs)
            score = ' / '.join(str(counts[v]) for v in OUTCOMES)
            comparison += f'<span>{key.upper()}　{score}</span>'
        rows.append(f"""
          <a href="#article-{a['id']}" class="overview-row">
            <b>#{a['id']}</b><span>{esc(a['title'])}</span>
            <small>{comparison}<span>本轮修改 {len(a['edits'])} 处</span></small>
          </a>""")
    return f"""
    <dialog id="summary" aria-labelledby="summary-title">
      <div class="dialog-head"><h2 id="summary-title">评测结果与方法</h2><button data-close>关闭</button></div>
      <div class="dialog-body">
        <div class="metrics">{metrics}</div>{scores}
        {bullets(data.get('notes'))}
        <h3>逐篇结果</h3>
        <p class="fine">按完整、部分、未对应的顺序排列。选择标题可打开全文。</p>
        {"".join(rows)}
      </div>
    </dialog>"""


def render(data):
    articles = data['articles']
    ids = [a['id'] for a in articles]
    if (not ids or any(type(i) is not int or i < 1 for i in ids) or len(set(ids)) != len(ids)
            or any(a['group'] not in GROUPS for a in articles)):
        raise ValueError('样本为空，或编号、分组有误')
    featured = data.get('featured')
    if featured not in ids:
        featured = next((a['id'] for a in articles if a['edits']), ids[0])
    entries = ''.join(entry(a, a['id'] == featured) for a in articles)
    groups = Counter(a['group'] for a in articles)
    count = sum(len(a['edits']) for a in articles)
    changed = sum(bool(a['edits']) for a in articles)
    edition = '质检保留稿' if data.get('filtered') else '自动稿'
    script_hash = base64.b64encode(hashlib.sha256(JS.encode()).digest()).decode()
    return f"""<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-{script_hash}'; base-uri 'none'; form-action 'none'">
  <meta name="referrer" content="no-referrer">
  <title>政策纠错实测 · 第二阶段 B · {esc(data.get("date"))}</title>
  <style>{CSS}</style>
</head>
<body data-featured="{featured}">
  <header>
    <div class="wrap mast">
      <h1><svg width="28" height="28" viewBox="0 0 28 28" fill="none" aria-hidden="true">
        <path d="M2 4h9l3 2 3-2h9v19h-9l-3 2-3-2H2zM14 6v19M5 10h6m-6 5h6" stroke="currentColor" stroke-width="1.6"/>
        <path d="M17 13l2.5 3L24 9" stroke="#efc581" stroke-width="2"/></svg>
        政策纠错实测<span>第二阶段 B · {edition}</span></h1>
      <div class="main-counts"><span>{len(articles)} 篇文章</span><span>{changed} 篇有改动</span><span>修改 {count} 处</span></div>
      <button id="overview">评测结果 <span>↗</span></button>
    </div>
  </header>
  <noscript>当前仅显示示例文章，请启用本地脚本以切换全文及依据。</noscript>
  <div class="wrap grid">
    <div id="rail">
      <aside>
        <div class="section-title"><h2>文章目录 <span id="total"></span></h2><button id="reset">重置</button>
          <button class="mobile" data-close>返回全文</button></div>
        <input id="q" type="search" aria-label="搜索标题、正文或文章编号" placeholder="搜索标题、正文或 #编号">
        <div id="groups" role="group" aria-label="样本范围">
          <button data-group="all" aria-pressed="true">全部 {len(articles)}</button>
          <button data-group="same" aria-pressed="false">同批 {groups["same"]}</button>
          <button data-group="fresh" aria-pressed="false">新增 {groups["fresh"]}</button>
        </div>
        <select id="filter" aria-label="按审核结果筛选">
          <option value="all">全部结果</option><option value="changed">有改动</option>
          <option value="kept">保留原文</option><option value="held">有暂缓项</option>
          <option value="incomplete">核查未完成</option>
        </select>
        <nav id="list" aria-label="文章目录">{"".join(directory_item(a) for a in articles)}</nav>
        <div id="empty-list" hidden>没有匹配的文章</div>
      </aside>
    </div>
    <main>
      <div class="bar">
        <button id="open" class="mobile">☰ 目录</button>
        <span class="date">{esc(data.get('date'))}　·　本地预览</span>
        <button id="prev" aria-label="上一篇">← 上一篇</button>
        <span id="index" aria-live="polite"></span><button id="next" aria-label="下一篇">下一篇 →</button>
      </div>
      <div id="empty" hidden>没有匹配的文章。<button id="clear">清空筛选</button></div>
      {entries}
      <button id="top" hidden>回到顶部 ↑</button>
    </main>
  </div>
  <dialog id="catalog" aria-label="文章目录"></dialog>
  {overview(data)}
  <div id="notice" role="status"></div>
  <script>{JS}</script>
</body>
</html>"""


CSS = """
:root{
  --ink:#182f38; --muted:#596e78; --line:#dbe1de; --faint:#f3f6f5;
  --green:#096959; --mint:#e2f4ee; --rust:#9b462f; --peach:#ffebe1;
  --edge:clamp(16px,2.4vw,38px); --bar:64px; --tools:62px;
  font-family:system-ui,"Microsoft YaHei","PingFang SC",sans-serif;
  color:var(--ink); background:#f4f5f1; font-size:14px; line-height:1.6;
  font-variant-numeric:tabular-nums;
}
*{box-sizing:border-box}
[hidden],.mobile,.reminder:empty,.sources:empty,.intro:empty,.fine:empty{display:none!important}
h1,h2,h3,p,body{margin:0}
h2{font-size:19px}
h3{font-size:18px}
header{background:#163b41;color:#fafcf9}
button,select,input{font:inherit;color:inherit}
button,select,summary,input[type=checkbox]{cursor:pointer}
button{background:none;border:0;border-radius:6px;padding:6px 9px;font-weight:550}
button:hover:not(:disabled),summary:hover{color:var(--green);background:#e7efeb}
button:disabled,input:disabled{cursor:default;opacity:.42}
input[type=checkbox]{accent-color:var(--green);height:16px;width:16px;margin:0}
a{color:var(--green);text-decoration:none}
a:hover{text-decoration:underline;text-underline-offset:.25em}
:focus-visible{outline:3px solid #d18835;outline-offset:2px}
:focus:not(:focus-visible){outline:none}
.wrap{width:min(97%,1640px);margin-inline:auto}
.mast,.mast h1,.main-counts,.bar,.section-title,.article-label,.actions,.tabs,.tools,.sides,
.tools label,.labels,.references,.dialog-head,.overview-row small,.sources{
  display:flex;align-items:center;gap:10px
}
.mast{min-height:70px;gap:clamp(12px,2.7vw,52px)}
.mast h1{line-height:1.4;font-size:21px;font-weight:650;letter-spacing:.025em}
.mast h1 span{font-size:14px;color:#bdd4ce;font-weight:500;border-left:1px solid #6f908d;padding-left:13px;margin-left:3px}
.main-counts{margin-left:auto;gap:20px;color:#f2f8f6}
#overview{border:1px solid #729897;border-radius:7px;padding:7px 14px}
#overview span{margin-left:7px;color:#efc581}
#overview:hover{color:white;background:#2d565a}
.grid{display:grid;grid-template-columns:clamp(258px,21.4vw,322px) minmax(0,1fr);gap:var(--edge);padding-top:18px}
aside{position:sticky;top:14px;max-height:calc(100vh - 35px);max-height:calc(100dvh - 35px);
  display:flex;flex-direction:column;gap:12px}
.section-title{min-height:34px}
.section-title h2{font-size:16px;margin-right:auto}
.section-title span{color:var(--muted);font-size:13px;font-weight:500;margin-left:6px}
.section-title button{font-size:13px;color:var(--green)}
#q,#filter{width:100%;background:white;border:1px solid #cad4cf;padding:8px 11px;border-radius:7px;min-height:40px}
#groups,.sides{display:flex;gap:3px;background:#e6ebe7;border-radius:7px;padding:3px}
#groups button,.sides button{flex:1 1 auto;font-size:13px;white-space:nowrap;padding:5px;color:#4b605e}
#groups button[aria-pressed=true],.sides button[aria-pressed=true]{
  background:white;box-shadow:0 1px 3px #304e481c;color:var(--green);font-weight:650
}
#list{overflow:auto;overscroll-behavior:contain;scrollbar-width:thin;scrollbar-color:#b9c9c2 transparent;padding:2px}
.row{display:block;border-radius:6px;padding:11px 13px 12px;color:var(--ink);margin-bottom:4px;
  border:1px solid transparent;font-size:14px;overflow-wrap:anywhere;line-height:1.55}
.row:hover{background:#e9eeeb;text-decoration:none}
.row[aria-current]{background:white;border-color:#cddad3;box-shadow:inset 3px 0 var(--green);font-weight:650}
.row small{display:flex;justify-content:space-between;align-items:center;color:var(--muted);font-size:12px;margin-bottom:4px;font-weight:500}
.row small span{color:var(--green)}
.row>span{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden}
#empty-list,#empty{padding:30px 10px;text-align:center;color:var(--muted)}
main{position:relative;min-width:0;padding-bottom:44px;scroll-margin-top:10px}
.bar{justify-content:end;font-size:13px;min-height:34px;color:var(--muted);margin-bottom:8px}
.bar button{color:var(--ink)}
.date{margin-right:auto}
#index{min-width:56px;text-align:center}
article,.dialog-body{overflow-wrap:anywhere}
.article-label{font-size:13px;min-height:29px;gap:9px}
.article-label b{font-weight:600}
.article-label span:last-child{color:var(--muted)}
.serial{font-weight:700;color:var(--green)}
article>h2{font-size:clamp(18px,1.55vw,25px);margin:8px 0;line-height:1.5}
article[data-view=text]>h2{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}
.tabs{position:sticky;top:0;z-index:2;justify-content:space-between;min-height:var(--bar);background:#f4f5f1}
.actions{gap:clamp(10px,2vw,32px);align-self:stretch}
.actions button{font-size:16px;padding:8px 1px;border-bottom:3px solid transparent;align-self:stretch;border-radius:0}
.actions button[aria-pressed=true]{border-bottom-color:var(--green);color:var(--green);font-weight:700}
.actions b{background:#e3e9e5;border-radius:5px;padding:1px 6px;font-size:13px}
.copy-all,#top{background:var(--green);color:white;padding:8px 17px;font-weight:600}
.copy-all:hover:not(:disabled),#top:hover:not(:disabled){color:white;background:#035447}
.reading,.evidence,.record{border:1px solid var(--line);border-radius:10px;background:white}
.reading{border-top-left-radius:0}
.tools{position:sticky;top:var(--bar);z-index:1;background:white;border-radius:10px 10px 0 0;
  gap:20px;padding:12px 18px;border-bottom:1px solid var(--line);color:var(--muted);font-size:13px}
.sides{margin-right:auto;background:var(--faint)}
.sides button{padding-inline:14px}
.tools label{gap:7px}
.jump{color:var(--green)}
.versions,.pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr))}
.versions{font-size:13px;letter-spacing:.04em}
.versions b{display:block;padding:9px var(--edge)}
.versions .before{color:var(--rust);background:#fff8f4}
.versions .after{color:var(--green);background:#eef9f4}
.paper{padding-bottom:16px}
.finding{scroll-margin-top:calc(var(--bar) + 12px)}
.pair{scroll-margin-top:calc(var(--bar) + var(--tools) + 10px)}
.pair .before,.pair .after{padding:8px var(--edge);white-space:pre-wrap;line-height:1.95;font-size:16px}
.pair h3.before,.pair h3.after{font-size:clamp(20px,1.65vw,28px);font-weight:700;line-height:1.52;padding-block:24px 16px}
.pair .after{grid-column:2}
article[data-side=pair] .pair .before{border-right:1px solid var(--line)}
.pair.changed{background:#fbfcfa;border-block:1px solid #edf0ed}
.pair.changed .before,.pair.changed .after{padding-top:16px}
.pair.changed h3.before,.pair.changed h3.after{padding-top:24px}
.pair.changed p.before,.pair.changed p.after{padding-bottom:2px}
del,ins{border-radius:2px;box-decoration-break:clone;-webkit-box-decoration-break:clone}
del{background:#ffe3d5;color:#8c301c;text-decoration-color:#b2624b}
ins{background:#cef2df;color:#065644;text-underline-offset:4px;text-decoration-color:#63a990}
.references{grid-column:1/-1;justify-content:end;flex-wrap:wrap;padding:1px var(--edge) 10px}
article[data-side=pair] .references{grid-column:2}
article[data-side=pair] .changed:after{content:"";grid-column:1;grid-row:2;border-right:1px solid var(--line)}
.references button{color:var(--green);font-size:12px;padding:4px 6px}
article[data-side=before] .after,article[data-side=after] .before,article.only .kept{display:none}
article:not([data-side=pair]) .pair,article:not([data-side=pair]) .versions{grid-template-columns:minmax(0,1fr)}
article:not([data-side=pair]) .pair .after{grid-column:1}
article:not([data-side=pair]) .paper{max-width:830px;margin:auto}
.pair:focus-visible,.finding:focus-visible{outline:2px solid #669d8b;outline-offset:-2px}
.fine,.reminder{font-size:13px;color:var(--muted)}
.caution{background:#fff3dc;border-left:3px solid #ac641c;padding:12px;color:#69380b}
.caution b{display:block}
.reminder{padding:14px var(--edge);background:var(--faint)}
.intro{font-size:16px;line-height:1.8;margin:0 0 10px}
.end{border-top:1px solid var(--line);padding:15px var(--edge)}
.record,.evidence{padding:var(--edge)}
.finding{padding:23px 0;border-top:1px solid var(--line)}
.finding:last-child{padding-bottom:0}
.intro+.fine,.record .fine{margin-bottom:16px}
.finding h3{line-height:1.65;margin:11px 0 14px}
.labels,.sources{font-size:13px;flex-wrap:wrap;gap:7px 14px}
.labels span{color:var(--muted)}
.labels button,.see-b,#clear{color:var(--green)}
.locate{margin-left:auto}
.labels .badge{padding:1px 8px;border-radius:5px}
.labels .full,.fix{background:var(--mint);color:var(--green)}
.labels .part{background:#fef0d5;color:#78521f}
.labels .miss,.quote{color:#674431;background:#faf1eb}
.quote,.fix{display:grid;grid-template-columns:4.2em minmax(0,1fr);padding:12px 16px;border-radius:7px;
  align-items:baseline;line-height:1.85;gap:12px;margin-bottom:9px;font-size:16px}
.quote b,.fix b,.basis b{font-size:13px}
.quote p,.fix p{white-space:pre-wrap}
.basis{line-height:1.85;margin-top:14px}
.basis b{margin-right:12px}
.sources{margin-top:13px}
.sources a{text-decoration:underline;text-underline-offset:3px}
details{border-top:1px solid var(--line);margin-block:12px}
summary{font-weight:650;padding:14px 0;font-size:16px}
ul{margin:14px 0;padding-left:19px;line-height:1.8}
li+li{margin-top:8px}
table{width:100%;border-collapse:collapse;text-align:right;font-size:15px;margin:16px 0}
caption{text-align:left;font-size:14px;color:var(--muted);padding:6px 0 12px}
td,th{padding:10px 14px;border-bottom:1px solid var(--line)}
th:first-child{text-align:left}
thead{background:var(--faint);font-size:13px}
tbody tr:last-child{color:var(--green);font-weight:650}
dialog{width:min(850px,94vw);margin:auto;background:white;border:0;color:inherit;border-radius:12px;
  padding:0;max-height:87vh;max-height:87dvh;overflow:auto;overscroll-behavior:contain}
dialog::backdrop{background:#0d29375e}
body:has(dialog[open]){overflow:hidden}
.dialog-head{justify-content:space-between;position:sticky;top:0;background:white;padding:14px var(--edge);
  border-bottom:1px solid var(--line)}
.dialog-body{padding:var(--edge)}
.metrics{display:grid;gap:16px;grid-template-columns:repeat(auto-fit,minmax(min(180px,100%),1fr))}
.metrics div{border-left:2px solid #6fa795;padding-left:13px}
.metrics b{font-size:22px;display:block;color:var(--green)}
.metrics small{color:var(--muted)}
.dialog-body h3{margin:25px 0 6px}
.overview-row{display:grid;grid-template-columns:58px 1fr;gap:5px;padding:13px 0;border-bottom:1px solid var(--line)}
.overview-row small{grid-column:2;flex-wrap:wrap;color:var(--muted);font-size:13px}
#top{position:fixed;bottom:20px;right:2vw;background:#24494b;z-index:1;font-size:13px}
#notice:not(:empty){position:fixed;bottom:24px;left:50%;transform:translateX(-50%);max-width:90vw;
  border-radius:8px;background:#172e34;color:white;padding:11px 20px;z-index:3}
@media(max-width:1030px){
  .wrap{width:96%}
  .grid{grid-template-columns:235px minmax(0,1fr);gap:16px}
  .pair .before,.pair .after,.versions b{padding-inline:16px}
  .mast{gap:14px}
  .main-counts{gap:10px;font-size:13px}
}
@media(max-width:880px){
  :root{--bar:54px}
  .grid{display:block;padding-top:8px}
  .mobile{display:inline-block!important}
  #rail,.date{display:none}
  .bar{gap:6px}
  #open{margin-right:auto;color:var(--green);font-weight:700}
  #catalog{width:min(420px,95vw);max-height:95vh;max-height:95dvh}
  #catalog aside{position:static;max-height:93vh;max-height:93dvh;padding:16px;background:#f4f5f1}
  #catalog #list{flex:1 1 auto}
  .main-counts{display:none}
  #overview{margin-left:auto}
  .mast{min-height:56px}
}
@media(max-width:660px){
  :root{--edge:16px;--bar:50px;--tools:52px}
  .wrap{width:94%}
  .mast{gap:4px}
  .mast h1{font-size:16px;gap:6px}
  .mast h1 span{font-size:12px;padding-left:7px}
  .mast svg{width:22px}
  #overview{padding:5px 8px;font-size:12px}
  #overview span{display:none}
  .bar{gap:2px;margin-bottom:2px}
  .bar button{padding:7px 4px}
  .article-label{gap:8px;font-size:12px}
  .actions{gap:13px}
  .actions button{font-size:14px}
  .actions b{padding:0;font-size:12px;background:none}
  .tabs{gap:6px}
  .copy-all{font-size:12px;padding:7px 9px}
  .tools{padding:8px 9px;gap:10px;font-size:12px}
  .tools label{gap:3px}
  .jump{padding:6px 0}
  .sides button{padding:5px 9px;font-size:12px}
  .sides{gap:0}
  .versions,.pair{display:block}
  article[data-side=pair] .versions,article[data-side=pair] .kept .before,article[data-side=pair] .changed:after{display:none}
  article[data-side=pair] .pair .before{border:0}
  article[data-side=pair] .changed .before:before,article[data-side=pair] .changed .after:before{
    display:block;font-weight:650;font-size:12px;margin-bottom:5px;line-height:1.5
  }
  article[data-side=pair] .changed .before:before{content:"原文";color:var(--rust)}
  article[data-side=pair] .changed .after:before{content:"优化稿";color:var(--green)}
  article[data-side=pair] .changed .before{padding-bottom:14px;border-bottom:1px dashed var(--line)}
  .pair h3.before,.pair h3.after,.pair.changed h3.before,.pair.changed h3.after{padding-block:14px 8px;font-size:19px}
  .references{padding-bottom:8px}
  .quote,.fix{display:block;font-size:15px;padding:10px 12px}
  .labels{gap:7px;font-size:12px}
  .labels button{padding:6px 3px}
  .finding h3{font-size:17px}
  td,th{padding:8px 5px}
  table{font-size:13px}
  .metrics{grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
  .metrics b{font-size:18px}
  .overview-row{grid-template-columns:48px 1fr}
  .overview-row small{font-size:12px;gap:4px 12px}
}
@media(max-width:390px){
  .actions{gap:8px}
  .tools{gap:7px}
  .sides button{padding-inline:6px}
  .copy-all{padding-inline:6px}
}
@media(max-width:350px){
  .actions button{font-size:12px}
  .actions b,.mast h1 span{display:none}
  .sides button{padding-inline:4px}
  .tools{gap:4px;padding-inline:4px}
}
@media print{
  :root{background:white;--edge:10px}
  .wrap{width:100%}
  .grid{display:block}
  #rail,.bar,.tools,.tabs,.references,button,dialog,header,.end{display:none!important}
  .reading,.record,.evidence{border:0}
  .pair,.finding{break-inside:avoid}
  .pair p.before,.pair p.after{font-size:12px}
}
"""


JS = r"""
const get=id=>document.getElementById(id);
const main=document.querySelector('main'), aside=document.querySelector('aside');
const list=get('list'), catalog=get('catalog'), summary=get('summary');
const rows=Array.from(list.querySelectorAll('.row'),el=>{
  const article=get(el.hash.slice(1));
  const id=el.hash.slice('#article-'.length);
  const text=Array.from(article.querySelectorAll('.pair p,.pair h3'),p=>p.textContent).join('\n');
  return {el,article,id,text:text.toLowerCase()};
});
const featured=rows.find(r=>r.id===document.body.dataset.featured);
let active=null, visible=rows, group='all', timer;
function reveal(el){
  el.focus({preventScroll:true});
  el.scrollIntoView({block:'start'});
}
function syncList(){
  if(!active || !list.clientHeight)return;
  const box=list.getBoundingClientRect(), row=active.el.getBoundingClientRect();
  if(row.top<box.top || row.bottom>box.bottom)
    list.scrollTop+=row.top-box.top-(list.clientHeight-row.height)/2;
}
function setView(name){
  const a=active.article;
  a.dataset.view=name;
  a.querySelectorAll('.actions button').forEach(b=>b.setAttribute('aria-pressed',b.dataset.view===name));
  a.querySelector('.reading').hidden=name!=='text';
  a.querySelector('.evidence').hidden=name!=='evidence';
  a.querySelector('.record').hidden=name!=='record';
}
function select(row,navigate=false){
  if(active){
    active.el.removeAttribute('aria-current');
    active.article.hidden=true;
  }
  active=row || null;
  const at=visible.indexOf(active);
  get('total').textContent=visible.length+' 篇';
  get('prev').disabled=at<1;
  get('next').disabled=at<0 || at>=visible.length-1;
  get('empty').hidden=get('empty-list').hidden=!!active;
  get('index').textContent=active ? (at+1)+' / '+visible.length : '0 / 0';
  if(active){
    active.el.setAttribute('aria-current','page');
    active.article.hidden=false;
    if(navigate){
      setView('text');
      active.article.querySelector('h2').focus({preventScroll:true});
      main.scrollIntoView({block:'start'});
    }
  }
  syncList();
  if(navigate || location.hash){
    try{history.replaceState(null,'',active ? active.el.hash : location.href.split('#')[0])}catch{}
  }
}
function filter(reset=false,preferred=null){
  if(reset){
    get('q').value='';
    get('filter').value=group='all';
  }
  const q=get('q').value.trim().toLowerCase(), f=get('filter').value;
  document.querySelectorAll('#groups button').forEach(b=>b.setAttribute('aria-pressed',b.dataset.group===group));
  visible=rows.filter(row=>{
    const a=row.article.dataset;
    const checks={all:true,changed:+a.count>0,kept:+a.count===0 && a.checked==='1',held:+a.held>0,incomplete:a.checked==='0'};
    const match=/^#\d+$/.test(q) ? q==='#'+row.id : row.id.includes(q) || row.text.includes(q);
    row.el.hidden=!((group==='all' || group===a.group) && checks[f] && match);
    return !row.el.hidden;
  });
  const choose=preferred || visible.find(r=>r.id===q) || (reset ? featured : active);
  select(visible.includes(choose) ? choose : visible[0]);
  if(!catalog.open && main.getBoundingClientRect().top<0)main.scrollIntoView();
}
get('q').oninput=()=>filter();
get('filter').onchange=()=>filter();
get('groups').onclick=e=>{
  const button=e.target.closest('button');
  if(button){group=button.dataset.group;filter()}
};
get('clear').onclick=get('reset').onclick=()=>filter(true);
get('next').onclick=()=>select(visible[visible.indexOf(active)+1],true);
get('prev').onclick=()=>select(visible[visible.indexOf(active)-1],true);
get('overview').onclick=()=>summary.showModal();
get('open').onclick=()=>{
  catalog.append(aside);
  catalog.showModal();
  syncList();
};
catalog.onclose=()=>{get('rail').append(aside);syncList()};
matchMedia('(max-width:880px)').onchange=e=>{if(!e.matches && catalog.open)catalog.close()};
document.querySelectorAll('[data-close]').forEach(b=>b.onclick=()=>b.closest('dialog').close());
function visit(e){
  const link=e.target.closest('a');
  if(!link || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey)return;
  const row=rows.find(r=>r.el.hash===link.hash);
  if(!row)return;
  e.preventDefault();
  if(catalog.open)catalog.close();
  if(summary.open)summary.close();
  if(!visible.includes(row))filter(true,row);
  select(row,true);
}
list.onclick=summary.onclick=visit;
function showHash(){
  const row=rows.find(r=>r.el.hash===location.hash);
  filter(true,row);
  if(row)select(row,true);
}
function announce(text){
  clearTimeout(timer);
  get('notice').textContent=text;
  timer=setTimeout(()=>get('notice').textContent='',2200);
}
async function copy(text,label){
  try{
    await navigator.clipboard.writeText(text);
    announce('已复制'+label);
  }catch{
    const area=document.createElement('textarea');
    area.value=text;
    area.setAttribute('aria-label','手动复制'+label);
    document.body.append(area);
    area.focus({preventScroll:true});
    area.select();
    let ok=false;
    try{ok=document.execCommand('copy')}catch{}
    if(ok){area.remove();announce('已复制'+label)}
    else{
      area.scrollIntoView({block:'center'});
      announce('已选中'+label+'，请手动复制');
      area.onblur=()=>area.remove();
    }
  }
}
function locate(row){
  row.tabIndex=-1;
  reveal(row);
}
main.addEventListener('click',e=>{
  const b=e.target.closest('button');
  if(!b || !active)return;
  const a=active.article;
  if(b.dataset.view){
    setView(b.dataset.view);
    main.scrollIntoView({block:'start'});
  }else if(b.dataset.side){
    a.dataset.side=b.dataset.side;
    a.querySelectorAll('.sides button').forEach(x=>x.setAttribute('aria-pressed',x===b));
  }else if(b.dataset.edit){
    setView('evidence');
    reveal(a.querySelector('.edit[data-index="'+b.dataset.edit+'"]'));
  }else if(b.dataset.passage){
    setView('text');
    locate(a.querySelector('.pair[data-line="'+b.dataset.passage+'"]'));
  }else if(b.matches('.jump')){
    const changes=Array.from(a.querySelectorAll('.changed'));
    const top=a.querySelector('.tabs').offsetHeight+a.querySelector('.tools').offsetHeight+20;
    locate(changes.find(x=>x.getBoundingClientRect().top>top) || changes[0]);
  }else if(b.matches('.copy-all')){
    const text=Array.from(a.querySelectorAll('.pair .after'),p=>p.textContent).join('\n\n');
    copy(text,'完整稿件');
  }else if(b.matches('.copy-edit')){
    copy(b.closest('.edit').querySelector('.fix p')?.textContent || '','改句');
  }
});
main.onchange=e=>{
  if(e.target.matches('.only'))active.article.classList.toggle('only',e.target.checked);
};
get('top').onclick=()=>window.scrollTo(0,0);
window.addEventListener('scroll',()=>get('top').hidden=window.scrollY<460,{passive:true});
window.addEventListener('hashchange',showHash);
showHash();
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    if args.output.suffix.lower() != '.html' or args.output.resolve() == args.source.resolve():
        parser.error('输出应为独立 HTML 文件')
    page = render(json.loads(args.source.read_text(encoding='utf-8-sig')))
    args.output.write_bytes(page.encode('utf-8'))
    print(args.output)


if __name__ == '__main__':
    main()
