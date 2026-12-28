#!/usr/bin/env python3
"""B 组实验。只读取本次底稿、联网日志和官方资料缓存，封存前不使用参考答案。"""
import argparse
import json
import re
import runpy
from urllib.parse import unquote
from collections import Counter, defaultdict
from pathlib import Path

C = runpy.run_path(str(Path(__file__).with_name('correction-batch.py')))
F = C['freeze']
S = C['sources']
load, dump = C['load'], C['dump']
UNSAFE = re.compile(r'【(?:字符损坏|[^】]+已隐藏)】|[\ufffd\x00-\x1f<>]|://|www\.|'
                    r'[0-9]{3}[-\s][0-9]{3,4}[-\s][0-9]{4}|(?:\+?86)?1[3-9]\d{9}|'
                    r'||turn\d+(?:view|search)\d+|\[.+\]\(.+\)')


def restore_structure(r):
    """只允许去掉代码围栏，或在原解析报错处补一个丢失的闭括号。原日志保留。"""
    if r['Error'] != '调查结果格式错误':
        return
    a = r['Answer']
    if a['State'] != 'completed' or not F['get_sources'](a)[0]:
        return
    value = a['Text'].strip()
    if value.startswith('```') and value.endswith('```') and '\n' in value:
        value = value[value.index('\n') + 1:-3].strip()
    try:
        obj = json.loads(value)
    except json.JSONDecodeError as error:
        if error.pos == 0 or value[error.pos:error.pos+1] not in ('}', ']'):
            return
        close = ']' if value[error.pos] == '}' else '}'
        value = value[:error.pos] + close + value[error.pos:]
        try:
            obj = json.loads(value)
        except ValueError:
            return
    if isinstance(obj, dict) and isinstance(obj.get('items'), list):
        r.update(Error='', restored=True)
        a['Text'] = value


def records(samples, paths):
    rows = defaultdict(dict)
    for path in paths:
        for i, group in C['events'](samples, [path]).items():
            for n, r in group.items():
                if n not in (1, 2) or (n == 1 and r.get('PacketSHA')):
                    raise ValueError('B 组步骤异常')
                restore_structure(r)
                # 部分官方服务页在搜索结果中附带 LinkedIn 跟踪尾缀。保留服务编号和所有业务参数。
                for tool in r['Answer'].get('Tools') or []:
                    for src in tool.get('sources') or []:
                        url = src.get('url', '')
                        if url.startswith('https://icp.gov.ae/en/services-details/?serviceid='):
                            src['url'] = url.removesuffix('&trk=article-ssr-frontend-pulse_little-text-block')
                previous = rows[i].get(n)
                if previous:
                    if (not previous['Error'] or previous['Answer']['Text']
                            or r.get('PacketSHA') != previous.get('PacketSHA')):
                        raise ValueError(f'#{i} 不得覆盖已有答案或改变重试底稿')
                    r['retries'] = previous.get('retries', []) + [previous]
                rows[i][n] = r
    return rows


def edit_sources(r):
    """复核只返回 id，不让复核会话改动原文定位。"""
    if not r or r['Error'] or r['Answer']['State'] not in ('completed', 'chat'):
        return []
    pages, opened = F['get_sources'](r['Answer'])
    if not pages and r['Answer']['State'] != 'chat':
        return []
    data = F['unpack'](r['Answer']['Text'])
    rows = data.get('items') if isinstance(data, dict) else None
    if not isinstance(rows, list):
        return []
    for x in rows:
        if (not isinstance(x, dict) or type(x.get('id')) is not int or type(x.get('keep')) is not bool
                or not isinstance(x.get('reason'), str) or not x['reason'].strip()):
            return []
        x['sources'] = [s for s in x.get('sources') or [] if isinstance(s, dict)
                        and all(isinstance(s.get(k), str) and 0 < len(s[k]) <= 2000
                                for k in ('title', 'url', 'quote'))]
        F['validate_item'](dict(line=0, quote='', sources=x['sources']),
                           dict(title='', lines=[]), pages, opened)
    return rows


def fetch(samples, rows, cache):
    cache.mkdir(parents=True, exist_ok=True)
    pool = C['references'](samples, rows)
    for group in rows.values():
        for x in edit_sources(group.get(2)):
            for s in x['sources']:
                if s['trace'] != 'absent':
                    pool[C['query_key'](s)] = dict(url=s['fetch_url'], quote=s['quote'])
    pool = {k: v for k, v in pool.items() if not (cache / (k + '.json')).exists()}
    data = S['run'](list(pool.values()))
    for k, obj in zip(pool, data, strict=True):
        dump(cache / (k + '.json'), obj)
    print('复取', len(data), dict(Counter(r['status'] for r in data)))


def eligible(t):
    return (t.get('position_ok') and not t.get('ambiguous') and t['priority'] in C['PRIORITIES']
            and t['quote'].strip() != t['fix'].strip()
            and not UNSAFE.search(t['quote'] + t['fix']))


def clean_fix(raw, end, fix):
    if fix.endswith('。') and raw[end:end+1] in tuple('。！？，；、：'):
        return fix[:-1]
    return fix


def apply_lines(sample, edits):
    result = [sample['title'], *sample['lines']]
    grouped = defaultdict(list)
    for t in edits:
        n = t['line']
        if type(n) is not int or not 0 <= n < len(result):
            raise ValueError('段落号无效')
        q = t['quote']
        loc = result[n].find(q)
        if (not q.strip() or loc < 0 or result[n].find(q, loc + 1) >= 0
                or not t['fix'].strip() or UNSAFE.search(q + t['fix'])):
            raise ValueError('原句不能唯一定位或出现无效替换')
        grouped[n].append((loc, loc + len(q), t['fix']))
    for n, group in grouped.items():
        border = len(result[n])
        for left, right, replacement in sorted(group, reverse=True):
            if right > border:
                raise ValueError('改动重叠')
            result[n] = result[n][:left] + replacement + result[n][right:]
            border = left
    return result


def packet(sample, article):
    payload = []
    draft = []
    for t in article['items']:
        if not eligible(t):
            continue
        # 把拟替换结果和前后文同时交给校稿模型，避免把片段误写成完整段。
        raw = ([sample['title']] + sample['lines'])[t['line']]
        k = dict((key, t[key]) for key in ('id', 'line', 'quote', 'problem', 'basis', 'priority'))
        k['fix'] = clean_fix(raw, t['span'][1], t['fix'])
        k['sources'] = []
        for s in t['sources']:
            if s['trace'] == 'absent' or re.search(r'[\x00-\x20<>\\]', s['fetch_url']):
                continue
            # 不把会话标识、数字签名或带有敏感参数的链接带到下一轮。
            if re.search(r'(?i)(?:[;?&](?:[^;?&=]*(?:sessionid|token|signature|secret)|\d{9,})=)',
                         unquote(s['fetch_url'])):
                continue
            row = dict(url=s['fetch_url'], status=s.get('status', 'untraced'))
            if s.get('evidence'):
                info = article['evidence'][s['evidence'] - 1]
                row.update(id=info['id'], excerpt=info['excerpt'], via=info['via'])
            k['sources'].append(row)
        if UNSAFE.search(k['problem'] + k['basis']):
            continue
        payload.append(k)
        try:
            apply_lines(sample, draft + [k])
            draft.append(k)
        except ValueError:
            pass
    # 一并给出改后段落。敏感段落只让模型在脱敏后的全文里定位。
    after = apply_lines(sample, draft)
    preview = {str(k['line']): after[k['line']] for k in draft
               if not UNSAFE.search(after[k['line']]) and not S['UNSAFE_TEXT'].search(after[k['line']])}
    ready = all(any(s.get('excerpt') for s in x['sources']) for x in payload)
    return dict(sha=sample['sha'], items=payload, draft=preview, ready=ready)

def adjudicate(sample, article, r, cache):
    material = packet(sample, article)
    index = {x['id']: x for x in material['items']}
    if r and r.get('PacketSHA') != C['packet_hash'](material):
        raise ValueError('校稿绑定的初稿已变化')
    if r and not r['Error'] and material['ready'] != (r['Answer']['State'] == 'chat'):
        raise ValueError('校稿渠道与材料不一致')
    decisions = edit_sources(r)
    ok = (len(decisions) == len(index) and {x['id'] for x in decisions} == set(index)
          and bool(r) == bool(index))
    by_id = {x['id']: x for x in decisions} if ok else {}
    article['checked'] = bool(article['complete'] and ok)
    changes = []
    for t in article['items']:
        key = t['id']
        t['action'] = 'hold'
        d = by_id.get(key)
        if not d:
            t['note'] = '无法安全定位或应用初稿' if key not in index else '校稿未完整返回'
            continue
        t['decision'] = d
        t['note'] = d['reason']
        if not d['keep']:
            t['action'] = 'drop'
            continue
        C['attach'](d, cache, article['evidence'])
        if d.get('same') is True and not d.get('fix') and not d.get('basis'):
            d.update(fix=index[key]['fix'], basis=index[key]['basis'])
        if not all(isinstance(d.get(k), str) and d[k].strip() for k in ('fix', 'basis')):
            t['note'] = '缺少最终改句或依据'
            continue
        raw = ([sample['title']] + sample['lines'])[t['line']]
        fix = clean_fix(raw, t['span'][1], d['fix'])
        linked = [s for s in d['sources'] if s.get('evidence')]
        proof = d.get('proof')
        if isinstance(proof, list) and proof and all(type(x) is int for x in proof):
            known = {s['evidence']: s for s in t['sources'] if s.get('evidence')}
            if set(proof) <= known.keys():
                linked.extend(known[key] for key in dict.fromkeys(proof))
        # 校稿有时用另一种截句。只有同址、同一问题的已定位原文才可沿用。
        cited = {F['canonical'](s['url']) for s in d['sources'] if s['trace'] != 'absent'}
        if not linked and d.get('same') is True and d['fix'] == index[key]['fix'] and d['basis'] == index[key]['basis']:
            linked = [s for s in t['sources'] if s.get('evidence') and F['canonical'](s['url']) in cited]
        if not linked:
            t['note'] = '本轮引用未能重新定位'
            continue
        t['proof'] = [s['evidence'] for s in linked]
        change = dict(line=t['line'], quote=t['quote'], fix=fix)
        if fix.strip() == t['quote'].strip():
            t['note'] = '无需改变原文'
            continue
        try:
            apply_lines(sample, changes + [change])
        except ValueError as exc:
            t['note'] = str(exc)
            continue
        t['action'] = 'adopt'
        t['replacement'] = fix
        changes.append(change)
    article['after'] = apply_lines(sample, changes)
    return article


def process(samples, rows, cache, mode):
    output = []
    for i, sample in samples.items():
        pair = rows[i]
        if 1 not in pair:
            raise ValueError(f'缺少首轮记录 #{i}')
        a = C['inventory'](sample, {1: pair[1]}, cache)
        if mode == 'prepare':
            if 2 in pair or not a['complete']:
                raise ValueError(f'已校稿或初稿失败 #{i}')
            data = packet(sample, a)
            if data['items']:
                output.append(dict(sample, packet=data))
        elif mode == 'seal':
            a['calls'] = [
                dict(step=n, model=x['Answer']['Model'], seconds=round(x['Answer']['Seconds'], 3),
                     tools=dict(Counter(t['type'] for t in x['Answer']['Tools'] or [])),
                     error=x['Error'], restored=x.get('restored', False), tokens=x['Answer']['Tokens'] or None)
                for n, r in sorted(pair.items()) for x in r.get('retries', []) + [r]]
            output.append(adjudicate(sample, a, pair.get(2), cache))
    return output


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('mode', choices=['fetch', 'prepare', 'seal'])
    ap.add_argument('sample', type=Path)
    ap.add_argument('logs', nargs='+', type=Path)
    ap.add_argument('--cache', type=Path, required=True)
    ap.add_argument('--out', type=Path)
    args = ap.parse_args()
    samples = load(args.sample)
    index = {s['id']: s for s in samples}
    if not index or len(index) != len(samples) or len(index) > 80:
        raise ValueError('样本数或重复编号异常')
    rows = records(index, args.logs)
    if args.mode == 'fetch':
        return fetch(index, rows, args.cache)
    if not args.out:
        ap.error('缺少 --out')
    result = process(index, rows, args.cache, args.mode)
    if args.mode == 'seal':
        print('状态', dict(Counter(t['action'] for a in result for t in a['items'])))
        result = dict(logs={f.name: C['digest'](f.read_bytes()) for f in args.logs}, articles=result)
    dump(args.out, result)


if __name__ == '__main__':
    main()
