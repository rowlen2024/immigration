#!/usr/bin/env python3
"""只在 B 组封存后读取历史对照、独立盲查和评测标注，导出全文稿和逐项对照。"""
import argparse
import hashlib
import json
import runpy
from collections import Counter
from pathlib import Path
from urllib.parse import urldefrag, urlsplit

HERE = Path(__file__).resolve().parent
D = runpy.run_path(str(HERE / 'direct-corrections.py'))
markup = runpy.run_path(str(HERE / 'correction-markup.py'))
read = D['load']


def keyed(rows):
    values = {x['id']: x for x in rows}
    if len(values) != len(rows):
        raise ValueError('编号重复')
    return values


def status(pairs, n):
    matches = {j for row in pairs for j in row}
    return '完整' if n in matches else '部分' if -n in matches else '未对应'


def previous(article):
    pairs = []
    for t in article['new']:
        pairs.append([-i if i in t['partial'] else i for i in t['match']])
    return pairs


def links(row):
    def convert(s):
        if isinstance(s, dict):
            return dict(title=s['title'], url=s['url'])
        return dict(title=s[0], url=s[1])
    return [convert(s) for s in row.get('sources', [])]


def direct(article, item):
    d = item['decision']
    refs = []
    seen = set()
    for key in item['proof']:
        e = article['evidence'][key - 1]
        if e['id'] != key or not e['excerpt']:
            raise ValueError('引用编号无效')
        target = e['url']
        if e.get('page'):
            target = f"{urldefrag(target).url}#page={e['page']}"
        elif urlsplit(target).fragment.startswith('page='):
            target = urldefrag(target).url
        if target in seen:
            continue
        seen.add(target)
        title = e['title'] or urlsplit(e['url']).hostname
        origin = '官网原页' if e['via'] == 'direct' else '同址收录正文'
        page = f" · 第{e['page']}页" if e.get('page') else ''
        refs.append(dict(title=f'{title} · {origin}{page}', url=target, via=e['via']))
    if not refs:
        raise ValueError('缺乏可核依据')
    return dict(id=item['id'], line=item['line'], quote=item['quote'], fix=item['replacement'],
                priority=item['priority'], problem=item['problem'], basis=d['basis'], sources=refs)


def edits(article):
    return [direct(article, t) for t in article['items'] if t['action'] == 'adopt']


def check_map(article, grading, size):
    allowed = {str(t['id']) for t in article['items'] if t['action'] == 'adopt'}
    if set(grading['pairs']) != allowed or not grading['comment'].strip():
        raise ValueError(f"#{article['id']} 缺少逐项对照或评语")
    for pair in grading['pairs'].values():
        if not isinstance(pair, list) or not all(type(x) is int and 0 < abs(x) <= size for x in pair):
            raise ValueError('引用了无效的参考项')
        if len(set(map(abs, pair))) != len(pair):
            raise ValueError('不能同时标记完整、部分或重复')
    cautions = grading.get('holds', {})
    if not set(cautions) <= allowed or any(not v.strip() for v in cautions.values()):
        raise ValueError('质量检查项缺少对应改句或理由')
    return cautions


def compose(sample, html, article, grading, a=None, blind=None, filtered=False):
    if (not article['checked'] or sample['id'] != article['id'] or sample['title'] != article['title']
            or sample['sha'] != article['sha'] or hashlib.sha256(html.encode()).hexdigest() != sample['sha']):
        raise ValueError('原稿摘要、核查状态或样本有误')
    if bool(a) == bool(blind) or (a and (a['id'] != sample['id'] or a['title'] != sample['title'])):
        raise ValueError('组别或原稿不匹配')
    if blind and (blind['id'] != sample['id'] or not blind['links']):
        raise ValueError('缺少盲查说明')
    reference = a['old'] if a else blind['items']
    warnings = check_map(article, grading, len(reference))
    changes = edits(article)
    if D['apply_lines'](sample, changes) != article['after']:
        raise ValueError('自动稿与已封存稿不一致')
    if filtered:
        changes = [t for t in changes if str(t['id']) not in warnings]
    pairs = [grading['pairs'][str(t['id'])] for t in changes]
    rows = []
    for n, item in enumerate(reference, 1):
        row = dict(item, sources=links(item), b=status(pairs, n))
        if a:
            row['a'] = status(previous(a), n)
        rows.append(row)
    for t in changes:
        t['match'] = grading['pairs'][str(t['id'])]
        t['warning'] = warnings.get(str(t['id']), '')
    lines = [sample['title'], *sample['lines']]
    after = D['apply_lines'](sample, changes)
    title, body = markup['apply'](sample, html, changes)
    if title != after[0]:
        raise ValueError('标题不一致')
    export = dict(id=article['id'], sha=sample['sha'], original_title=sample['title'], original_html=html,
                  title=title, html=body, changed=len(changes))
    calls = article['calls']
    tools = sum((Counter(c['tools']) for c in calls), Counter())
    seconds = round(sum(c['seconds'] for c in calls))
    tokens = sum(c['tokens'] or 0 for c in calls)
    usage = (f"检索 {tools['search']} 次，打开或页内查找 {tools['open_page']+tools['find_in_page']} 次。"
             f"共 {len(calls)} 次请求，记录耗时 {seconds} 秒，已返回 {tokens:,} tokens。")
    note = grading['comment']
    if warnings:
        note += f' 独立质检已剔除 {len(warnings)} 处。' if filtered else f' 有 {len(warnings)} 处质检提示，展示系统实际改稿。'
    result = dict(id=sample['id'], title=sample['title'], group='same' if a else 'fresh',
                  lines=lines, after=after, edits=changes, old=rows, usage=usage, comment=note,
                  limits=article['limits'], checked=article['checked'], caution=len(warnings),
                  held=sum(t['action'] == 'hold' for t in article['items']),
                  a=[dict(t, sources=links(t)) for t in a['new']] if a else [],
                  blind={k: blind[k] for k in ('links', 'comment', 'limits')} if blind else None)
    return result, export


def scores(articles, key, priority=False):
    counts = Counter(item[key] for a in articles for item in a['old']
                     if not priority or item['priority'] == '优先改')
    return tuple(counts[k] for k in ('完整', '部分', '未对应'))


def fmt(counts):
    return ' / '.join(map(str, counts))


def metrics(articles):
    result = []
    for group, label in [('same', '原批 50 篇'), ('fresh', '新抽 30 篇')]:
        rows = [a for a in articles if a['group'] == group]
        edits_count = sum(len(a['edits']) for a in rows)
        changed = sum(bool(a['edits']) for a in rows)
        result.append(dict(label=label, value=f'{edits_count} 处', note=f'{changed} 篇有修改，{len(rows)-changed} 篇保留原文'))
        high = scores(rows, 'b', True)
        result.append(dict(label='优先修改参考项', value=fmt(high), note='完整 / 部分 / 未对应'))
    return result


def build(samples, sealed, grading, history, independent, layout, filtered=False):
    data = keyed(samples)
    old, fresh, current = keyed(history), keyed(independent), keyed(sealed)
    if (set(old) & set(fresh) or set(old) | set(fresh) != set(data)
            or set(current) != set(data) or set(grading) != set(map(str, data))):
        raise ValueError('对照分组或编号异常')
    articles, exports = [], []
    for i, s in data.items():
        row, export = compose(s, layout[str(i)], current[i], grading[str(i)], old.get(i), fresh.get(i), filtered)
        articles.append(row)
        exports.append(export)
    return articles, exports


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    for arg in ['samples', 'seal', 'assessment', 'previous', 'blind', 'layout', 'out', 'export']:
        ap.add_argument(arg, type=Path)
    ap.add_argument('--filtered', action='store_true', help='额外去掉封存后独立质检拦下的建议，单独展示')
    opts = ap.parse_args()
    grade = read(opts.assessment)
    for key in ['previous', 'blind', 'samples']:
        if grade[key + '_sha256'] != hashlib.sha256(getattr(opts, key).read_bytes()).hexdigest():
            raise ValueError('参考版本或样本不一致')
    if grade['seal_sha256'] != hashlib.sha256(opts.seal.read_bytes()).hexdigest():
        raise ValueError('对照标注和封存稿不匹配')
    articles, exports = build(read(opts.samples), read(opts.seal)['articles'], grade['articles'],
                              read(opts.previous)['articles'], read(opts.blind), read(opts.layout), opts.filtered)
    mode = '独立质检后保留的修改' if opts.filtered else '系统未经人工改句的自动稿'
    out = dict(articles=articles, metrics=metrics(articles), date=grade['date'], featured=grade['featured'],
               notes=[mode, *grade['notes']], filtered=opts.filtered)
    D['dump'](opts.out, out)
    D['dump'](opts.export, exports)
    print(mode, len(articles), sum(x['changed'] for x in exports))
    for key in ('same', 'fresh'):
        subset = [a for a in articles if a['group'] == key]
        print(key, scores(subset, 'b'), scores(subset, 'b', True))


if __name__ == '__main__':
    main()
