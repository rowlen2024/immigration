#!/usr/bin/env python3
"""封存政策纠错实验的机器结果与校验信息。不读取任何参考答案。"""
import argparse
import hashlib
import json
from collections import Counter, defaultdict
from pathlib import Path
from urllib.parse import urlsplit


def canonical(url):
    # 仅忽略段落锚点、末尾斜线和追踪标记。身份或文号类参数不变。
    if not isinstance(url, str):
        return ''
    try:
        parsed = urlsplit(url)
    except ValueError:
        return ''
    query = '&'.join(k for k in parsed.query.split('&') if k and not k.startswith('utm_'))
    return parsed._replace(fragment='', path=parsed.path.rstrip('/'), query=query).geturl()


def unpack(raw):
    text = raw.strip()
    if text.startswith('```') and text.endswith('```'):
        text = text[text.find('\n')+1:-3]
    try:
        return json.loads(text)
    except ValueError:
        return {}


def get_sources(answer):
    pages = set()
    opened = set()
    for event in answer.get('Tools') or []:
        pages.update(canonical(x['url']) for x in (event.get('sources') or []) if x.get('url'))
        if event.get('type') in ('open_page', 'find_in_page') and event.get('url'):
            opened.add(canonical(event['url']))
    opened.discard('')
    pages.discard('')
    return pages | opened, opened


def validate_item(item, sample, pages, opened):
    line = item['line']
    quote = item['quote']
    lines = [sample['title']] + sample['lines']
    item['position_ok'] = type(line) is int and 0 <= line < len(lines) and bool(quote) and quote in lines[line]
    item['possible_lines'] = [i for i, text in enumerate(lines) if quote and quote in text]
    for source in item['sources']:
        url = canonical(source['url'])
        source['fetch_url'] = urlsplit(source['url'])._replace(query=urlsplit(url).query).geturl() if url else ''
        source['trace'] = 'opened' if url in opened else 'listed' if url in pages else 'absent'


def summarize(sample, results):
    rows, limitations, decisions, calls = [], [], [], []
    complete = 0
    for r in sorted(results, key=lambda x: x['Pass']):
        if r['SHA'] != sample['sha']:
            raise ValueError('摘要不一致')
        a = r['Answer']
        counts = Counter(item['type'] for item in a.get('Tools') or [])
        part = r['Pass']
        calls.append(dict(part=part, model=a['Model'], tools=dict(counts), seconds=round(a['Seconds'], 2),
                          tokens=a['Tokens'] or None, error=r['Error']))
        value = unpack(a['Text'])
        if not isinstance(value, dict):
            value = {}
        if part == 3:
            decisions = [] if r['Error'] else value.get('decisions') or []
            continue
        pages, opened = get_sources(a)
        if r['Error'] or not pages or a['State'] != 'completed' or not isinstance(value.get('items'), list):
            limitations.append(f'第{part}轮没有完整联网结果。{r["Error"]}')
            continue
        complete += 1
        for item in value['items']:
            validate_item(item, sample, pages, opened)
            item['number'] = len(rows) + 1
            item['pass'] = part
            rows.append(item)
        limitations.extend(f'第{part}轮 · {x}' for x in value.get('limits') or [])
    if {1, 2} - {r['Pass'] for r in results}:
        limitations.append('部分联网轮次未执行。')
    index = {d['id']: d for d in decisions if type(d.get('id')) is int and type(d.get('keep')) is bool}
    if len(decisions) != len(rows) or set(index) != set(range(1, len(rows)+1)):
        limitations.append('反向复核未完整覆盖候选。')
        index.clear()
    for item in rows:
        item['review'] = index.get(item['number'])
    return dict(id=sample['id'], title=sample['title'], sha=sample['sha'], complete=complete,
                calls=calls, limits=limitations, items=rows)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('sample', type=Path)
    ap.add_argument('logs', type=Path, nargs='+')
    ap.add_argument('--out', type=Path, required=True)
    args = ap.parse_args()
    articles = json.loads(args.sample.read_text(encoding='utf-8-sig'))
    rows = defaultdict(list)
    hashes = []
    for path in args.logs:
        raw = path.read_bytes()
        hashes.append(hashlib.sha256(raw).hexdigest())
        for line in raw.decode('utf-8-sig').splitlines():
            r = json.loads(line)
            if r['Pass'] not in (1, 2, 3) or any(x['Pass'] == r['Pass'] for x in rows[r['ID']]):
                raise ValueError('同篇同轮重复，不允许择优覆盖')
            rows[r['ID']].append(r)
    if set(rows) != {s['id'] for s in articles}:
        raise ValueError('样本清单不一致')
    data = [summarize(s, rows[s['id']]) for s in articles]
    refs = [dict(url=source['fetch_url'], quote=source['quote']) for s in data for item in s['items'] for source in item['sources']]
    args.out.mkdir(exist_ok=False, parents=True)
    for name, obj in [('freeze', dict(log_sha256=hashes, articles=data)), ('sources', refs)]:
        with (args.out / (name + '.json')).open('x', encoding='utf-8') as f:
            json.dump(obj, f, ensure_ascii=False, indent=2)
    print('文章', len(data), '候选', sum(len(a['items']) for a in data), '引用', len(refs))


if __name__ == '__main__':
    main()
