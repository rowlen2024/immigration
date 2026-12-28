#!/usr/bin/env python3
"""隔离评测的调查、官方资料复取、复核与封存。此程序没有参考答案或数据库访问权限。"""
import argparse
import hashlib
import json
import runpy
import time
from collections import Counter, defaultdict
from pathlib import Path
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
freeze = runpy.run_path(str(HERE / 'freeze-corrections.py'))
sources = runpy.run_path(str(HERE / 'correction-sources.py'))
PRIORITIES = ('优先改', '时效更新', '补限定')


def digest(data):
    return hashlib.sha256(data).hexdigest()


def load(path):
    return json.loads(path.read_text(encoding='utf-8-sig'))


def dump(path, value):
    data = json.dumps(value, ensure_ascii=False, indent=2)
    if path.exists():
        if load(path) != value:
            raise ValueError(f'禁止覆盖已有结果 {path.name}')
        return
    with path.open('x', encoding='utf-8') as file:
        file.write(data)


def events(samples, paths, streaming=False):
    rows = defaultdict(dict)
    for path in paths:
        if streaming and not path.exists():
            continue
        with path.open('rb') as handle:
            for raw in handle:
                if streaming and not raw.endswith(b'\n'):
                    break
                r = json.loads(raw)
                i, n = r['ID'], r['Pass']
                if i not in samples or samples[i]['sha'] != r['SHA'] or n not in (1, 2, 3):
                    raise ValueError('样本、步骤或指纹不一致')
                if n in rows[i]:
                    raise ValueError(f'禁止重复提交同轮结果 #{i}/{n}')
                rows[i][n] = r
    return rows


def inspect_round(sample, event):
    ans = event['Answer']
    obj = freeze['unpack'](ans['Text'])
    pages, opened = freeze['get_sources'](ans)
    valid = (not event['Error'] and ans['State'] == 'completed' and pages
             and isinstance(obj, dict) and isinstance(obj.get('items'), list))
    if not valid:
        return [], ['本轮未取得完整联网结果。' + event['Error']], False
    limits = [s[:400] for s in (obj.get('limits') or []) if isinstance(s, str)]
    items = []
    for t in obj['items']:
        if not isinstance(t, dict) or not all(isinstance(t.get(k), str) and t[k].strip()
                for k in ('quote', 'problem', 'basis', 'fix', 'priority')):
            limits.append('候选缺少必需字段，已隔离。')
            continue
        t['line'] = t.get('line')
        t['sources'] = [s for s in t.get('sources') or [] if isinstance(s, dict) and
                        all(isinstance(s.get(k), str) and 0 < len(s[k]) <= 2000
                            for k in ('title', 'url', 'quote'))]
        freeze['validate_item'](t, sample, pages, opened)
        t['pass'] = event['Pass']
        if not t['position_ok'] and len(t['possible_lines']) == 1:
            t['reported_line'] = t['line']
            t['line'] = t['possible_lines'][0]
            t['position_ok'] = True
        items.append(t)
    return items, limits, True


def query_key(s):
    return digest(json.dumps([s['fetch_url'], s['quote']], ensure_ascii=False).encode())


def references(samples, rows):
    out = {}
    for i in samples:
        for n in (1, 2):
            if n not in rows[i]:
                continue
            items, _, _ = inspect_round(samples[i], rows[i][n])
            for t in items:
                for s in t['sources']:
                    if s['trace'] != 'absent':
                        out[query_key(s)] = dict(url=s['fetch_url'], quote=s['quote'])
    return out


def fetch(samples, args):
    cache = args.cache
    cache.mkdir(parents=True, exist_ok=True)
    started = time.monotonic()
    while True:
        rows = events(samples, args.logs, streaming=True)
        pool = {k: v for k, v in references(samples, rows).items() if not (cache / (k + '.json')).exists()}
        if pool:
            results = sources['run'](list(pool.values()))
            for k, obj in zip(pool, results, strict=True):
                dump(cache / (k + '.json'), obj)
            print('本次复取', len(results), dict(Counter(r['status'] for r in results)), flush=True)
        if not args.watch or time.monotonic() - started > args.watch:
            return
        if sum(len(row) for row in rows.values()) >= args.until:
            if not pool:
                return
        time.sleep(5)


def indexed_copy(r, snapshot):
    """从同网址的公开收录正文复验，禁止用搜索摘要或失效链接替代有效正文。"""
    if (not snapshot.exists() or r['status'] not in
            ('tls_error','timeout','http_403','unapproved_url','unapproved_query','http_429',
             'empty_document','pdf_needs_ocr','unmatched','network_error','connect_failed','dns_error',
             'invalid_size','too_large','too_many_pages')):
        return r
    entry = load(snapshot)
    if entry.get('kind') != 'page' or not entry.get('url'):
        return r
    if freeze['canonical'](entry['url']) != freeze['canonical'](r['url']):
        return r
    host = urlsplit(r['url']).hostname or ''
    if not (host in sources['AUTHORITIES'] or host.endswith(tuple('.'+d for d in sources['GOVERNMENTS']))):
        return r
    text = entry.get('text', '')
    if not isinstance(text, str) or not 0 < len(text) <= 3500:
        return r
    needle = sources['normalize'](r['quote'])[1]
    if len(needle)<4:
        return r
    excerpt = sources['locate'](needle, *sources['normalize'](text))
    if not excerpt:
        return r
    page = entry.get('page')
    if (type(page) is not int or page < 1 or urlsplit(entry['url']).fragment != f'page={page}'
            or not urlsplit(entry['url']).path.lower().endswith('.pdf')):
        page = None
    return dict(r, status='matched', excerpt=excerpt, via='indexed', page=page,
                sha256=digest(text.encode()), title=entry.get('title','')[:180])


def attach(t, cache, evidence):
    for s in t['sources']:
        # 编号只来自下方实际复取并匹配的证据，不能相信模型自填的字段。
        s.pop('evidence', None)
        s['status'] = 'untraced'
        if s['trace'] == 'absent':
            continue
        path = cache / (query_key(s) + '.json')
        if not path.exists():
            raise ValueError('未完成独立复取 ' + query_key(s))
        r = load(path)
        if (r['url'], r['quote']) != (s['fetch_url'], s['quote']):
            raise ValueError('证据指纹不一致')
        s['direct'] = r['status']
        r = indexed_copy(r,cache.parent / 'web' / path.name)
        s['status'] = r['status']
        s['sha256'] = r['sha256']
        if s['status'] != 'matched' or not r['excerpt']:
            continue
        s['evidence'] = len(evidence) + 1
        evidence.append(dict(id=s['evidence'], title=r['title'][:180], url=r['url'],
                             page=r['page'], excerpt=r['excerpt'], via=r.get('via', 'direct'),
                             status=s['direct'], sha256=r['sha256']))


def inventory(sample, rounds, cache):
    items, limits, evidence, complete = [], [], [], 0
    for n in (1, 2):
        if n not in rounds:
            continue
        batch, notes, valid = inspect_round(sample, rounds[n])
        complete += int(valid)
        limits.extend([f'第{n}轮 · {v}' for v in notes])
        for t in batch:
            t['id'] = len(items) + 1
            if t['position_ok']:
                line = ([sample['title']] + sample['lines'])[t['line']]
                start = line.find(t['quote'])
                t['span'] = [start, start+len(t['quote'])]
                if line.find(t['quote'], start+1) >= 0:
                    t['ambiguous'] = True
            attach(t, cache, evidence)
            items.append(t)
    return dict(id=sample['id'], sha=sample['sha'], title=sample['title'], complete=complete,
                limits=limits, items=items, evidence=evidence)


def deepen_packet(article):
    cases = []
    for t in article['items']:
        cases.append(dict(line=t['line'], question=t['problem'][:170],
                          read=any(s.get('evidence') for s in t['sources']),
                          missing=[urlsplit(s['fetch_url']).hostname for s in t['sources'] if not s.get('evidence')]))
    return dict(sha=article['sha'], items=cases, open_questions=article['limits'][:8])


def verify_packet(article):
    items = []
    for t in article['items']:
        candidate = {k: t[k] for k in ('id', 'line', 'quote', 'position_ok', 'priority', 'problem', 'basis', 'fix')}
        candidate['proof'] = [s['evidence'] for s in t['sources'] if s.get('evidence')]
        items.append(candidate)
    return dict(sha=article['sha'], items=items, evidence=article['evidence'])


def packet_hash(packet):
    return digest(json.dumps(packet, separators=(',', ':'), ensure_ascii=False).encode())


def classify(article, event):
    """保留未通过项的原因。证据编号必须属于这一篇，不允许静默改写原句。"""
    items = article['items']
    if event and event.get('PacketSHA') != packet_hash(verify_packet(article)):
        raise ValueError(f"#{article['id']} 送审证据已改变，请恢复送审时的原始证据")
    raw = freeze['unpack'](event['Answer']['Text']) if event and not event['Error'] else {}
    labels = raw.get('decisions') if isinstance(raw, dict) else None
    usable = isinstance(labels, list) and all(
        isinstance(x, dict) and type(x.get('id')) is int and x.get('action') in ('adopt', 'pending', 'discard')
        and isinstance(x.get('reason'), str) and x['reason'].strip() for x in labels)
    index = {x['id']: x for x in labels} if usable else {}
    article['review_ok'] = not items or (usable and len(index) == len(labels) == len(items)
                                          and set(index) == set(range(1, len(items)+1)))
    if not article['review_ok']:
        article['limits'].append('独立复核未完整返回，整篇不输出可直接采纳的建议。')
        index = {}
    by_id = {e['id']: e for e in article['evidence']}
    used = defaultdict(list)
    for t in items:
        d = index.get(t['id'], dict(action='pending', reason='独立复核不完整'))
        t['review'] = d
        t['action'] = d['action']
        if t['action'] != 'adopt':
            continue
        proof = d.get('proof')
        reason = ''
        if not t['position_ok'] or t.get('ambiguous'):
            reason = '未找到唯一逐字对应的原句'
        elif (not isinstance(proof, list) or not proof or
              not all(type(k) is int and k in by_id for k in proof)):
            reason = '未绑定可复取的本篇证据'
        elif not set(proof) & {s.get('evidence') for s in t['sources']}:
            reason = '未引用该项实际核查的官方材料'
        elif not all(isinstance(d.get(k), str) and d[k].strip() for k in ('basis', 'fix')):
            reason = '没有可用依据或替换句'
        elif d.get('priority') not in PRIORITIES or d['fix'].strip() == t['quote'].strip():
            reason = '修改类型或替换句无效'
        elif any(tok in d['fix'] for tok in ('【联系方式已隐藏】', '【字符损坏】', '【网址已隐藏】', '://', '\ufffd')):
            reason = '替换句包含未处理的占位或链接'
        elif any(left < t['span'][1] and right > t['span'][0] for left, right in used[t['line']]):
            reason = '与同段其他改句重叠，保持原文以免重复替换'
        else:
            used[t['line']].append(t['span'])
        if reason:
            t['action'] = 'pending'
            t['guard'] = reason
    return article


def process(samples, args):
    rows = events(samples, args.logs)
    retry = getattr(args, 'retry', None)
    if retry:
        if args.mode != 'seal':
            raise ValueError('重试仅用于封存未收到任何回复的失败终审')
        merge_retry(rows, events(samples, [retry]))
    result = []
    for i, s in samples.items():
        if 1 not in rows[i]:
            raise ValueError(f'没有首轮记录 #{i}')
        article = inventory(s, rows[i], args.cache)
        if args.mode == 'deepen':
            if 2 in rows[i] or 3 in rows[i]:
                raise ValueError('禁止在补查后重复准备补查输入')
            # 没有实质主张、无待核事项的空稿，完成首轮即可。
            if article['items'] or article['limits'] or not article['complete']:
                result.append(dict(s, packet=deepen_packet(article)))
        elif args.mode == 'verify':
            if 3 in rows[i]:
                raise ValueError('禁止在复核后重复准备复核输入')
            if article['items']:
                result.append(dict(s, packet=verify_packet(article)))
        else:
            if article['items'] and 3 not in rows[i]:
                raise ValueError(f'尚未复核 #{i}')
            article['calls'] = [
                dict(step=k, model=r['Answer']['Model'], tokens=r['Answer']['Tokens'] or None,
                     seconds=round(r['Answer']['Seconds'], 3), error=r['Error'],
                     tools=dict(Counter(t['type'] for t in r['Answer']['Tools'] or [])))
                for k, entry in sorted(rows[i].items()) for r in entry.get('attempts', []) + [entry]]
            result.append(classify(article, rows[i].get(3)))
    if args.mode == 'seal':
        logs = list(args.logs) + ([retry] if retry else [])
        out = dict(logs={f.name: digest(f.read_bytes()) for f in logs}, articles=result)
        print('最终状态', dict(Counter(t['action'] for a in result for t in a['items'])))
    else:
        out = result
    dump(args.out, out)
    print(args.mode, len(result))


def merge_retry(original, retry):
    """仅可重试失败且无回复的终审，保留两次请求，不允许覆盖已有答案。"""
    for i, row in retry.items():
        previous = original.get(i, {}).get(3)
        if (set(row) != {3} or not previous or not previous['Error'] or previous.get('attempts')
                or previous['Answer']['Text'] or not previous.get('PacketSHA')
                or previous['PacketSHA'] != row[3].get('PacketSHA')):
            raise ValueError(f'#{i} 重试内容变化、有既有答案或已重试')
        row[3]['attempts'] = [previous]
        original[i][3] = row[3]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('mode', choices=('fetch', 'deepen', 'verify', 'seal'))
    ap.add_argument('sample', type=Path)
    ap.add_argument('logs', type=Path, nargs='+')
    ap.add_argument('--cache', type=Path, required=True)
    ap.add_argument('--out', type=Path)
    ap.add_argument('--retry', type=Path, help='同一材料的失败终审单次重试日志')
    ap.add_argument('--watch', type=int, default=0, help='轮询研究日志，秒数上限')
    ap.add_argument('--until', type=int, default=100000)
    args = ap.parse_args()
    data = load(args.sample)
    samples = {s['id']: s for s in data}
    if not samples or len(data) != len(samples) or len(samples) > 50:
        ap.error('样本清单须为 1 至 50 篇不同文章')
    if args.mode == 'fetch':
        fetch(samples, args)
    elif not args.out:
        ap.error('缺少 --out')
    else:
        process(samples, args)


if __name__ == '__main__':
    main()
