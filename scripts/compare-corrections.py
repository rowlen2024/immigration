#!/usr/bin/env python3
"""仅在研究及终审封存后使用，按逐项语义配对表产出 50 篇对照数据。"""
import argparse
import json
import re
from collections import Counter
from hashlib import sha256
from pathlib import Path
from urllib.parse import urlsplit


def read(file):
    return json.loads(file.read_text(encoding='utf-8-sig'))


def old_report(path):
    html = path.read_text(encoding='utf-8-sig')
    samples, _ = json.JSONDecoder().raw_decode(html.split('const samples=', 1)[1].lstrip())
    result = {s['id']: s for s in samples}
    if len(result) != len(samples):
        raise ValueError('参考样本编号重复')
    return result


def position(line):
    if line == 0:
        return '标题'
    return f'第 {line} 段' if type(line) is int and line > 0 else '位置未确认'


def preview(sample, edits):
    paragraphs = [sample['title']] + sample['lines']
    result = []
    for line, changes in sorted(edits.items()):
        raw = paragraphs[line]
        text, border = raw, len(raw)
        for start, end, quote, fix in sorted(changes, reverse=True):
            if not (0 <= start < end <= border) or text[start:end] != quote:
                raise ValueError('预览位置不一致或有重叠')
            text = text[:start] + fix + text[end:]
            border = start
        # 有损坏字符、脱敏内容或电话的段落不生成整段副本。
        if not re.search(r'[\ufffd\x1e]|[0-9]{3}[-\s][0-9]{3,4}[-\s][0-9]{4}', raw):
            result.append(dict(pos=position(line), before=raw, after=text))
    return result


def evidence_links(article, item):
    evidence = {e['id']: e for e in article['evidence']}
    proof = item['review'].get('proof') or []
    if item['action'] != 'adopt':
        proof = [s['evidence'] for s in item['sources'] if s.get('evidence')]
    result = []
    for key in dict.fromkeys(proof):
        e = evidence[key]
        label = '原页匹配' if e['via'] == 'direct' else '收录正文匹配'
        if e['status'] == 'unmatched':
            label += '，直取文本未匹配'
        if e['page']:
            label += f" · 第{e['page']}页"
        host = urlsplit(e['url']).hostname
        title = e['title'] or next((s['title'] for t in article['items'] for s in t['sources']
                                    if s.get('evidence') == key), host)
        result.append([f"{title} · {label}", e['url']])
    return result


def align(keys, size):
    if not isinstance(keys, list) or not all(type(k) is int and 1 <= abs(k) <= size for k in keys):
        raise ValueError('语义配对编号应为非零整数，在参考范围内')
    if len(set(map(abs, keys))) != len(keys):
        raise ValueError('重复的语义配对编号')
    return sorted(abs(k) for k in keys), sorted(-k for k in keys if k < 0)


def present(article, sample, reference, paired):
    if (article['title'] != sample['title'] or reference['title'] != sample['title']
            or article['sha'] != sample['sha']):
        raise ValueError(f"#{sample['id']} 参考标题或文章摘要不一致")
    old = reference['rows']
    changes, pending, revoked, edits = [], [], [], {}
    suggestions = {str(t['id']) for t in article['items'] if t['action'] == 'adopt'}
    if set(paired['pairs']) != suggestions or not paired['comment'].strip():
        raise ValueError(f"#{sample['id']} 需逐条比较每条正式建议")
    holds = paired.get('holds', {})
    if not set(holds) <= suggestions:
        raise ValueError('复查排除项编号不匹配')
    for t in article['items']:
        verdict, key = t['review'], str(t['id'])
        note = t.get('guard') or verdict['reason']
        if t['action'] == 'discard':
            revoked.append(f"{position(t['line'])} · {t['quote']}　{note}")
            continue
        mapped, partial = align(paired['pairs'].get(key, []), len(old))
        entry = dict(pos=position(t['line']), quote=t['quote'], problem=t['problem'],
                     sources=evidence_links(article, t), match=mapped, partial=partial, extra=[],
                     priority=verdict.get('priority') or t['priority'], candidate=t['id'])
        if t['action'] == 'pending' or key in holds:
            why = holds.get(key, note)
            if not why:
                raise ValueError('需写明保留原稿的原因')
            pending.append(dict(entry, assessment=why, flag='保留原文', basis=why, fix=''))
            continue
        line = t['line']
        raw = sample['lines'][line-1] if line else sample['title']
        start, end = t['span']
        fix = verdict['fix'].strip()
        # 引句不含文末标点时，避免替换后连续出现两个句号。原样输出仍可在封存件中核对。
        if fix.endswith('。') and raw[end:end+1] in ('。', '！', '？', '，', '；', '、', '：'):
            fix = fix[:-1]
        if not entry['sources'] or raw[start:end] != t['quote'] or not fix:
            raise ValueError('正式建议缺少可复取依据或原文')
        edits.setdefault(line, []).append((start, end, t['quote'], fix))
        flag = '本轮新增' if not mapped else ('部分对应' if partial else '与上次对应')
        entry['problem'] = verdict['reason']
        detail = '上次未单列这项问题。' if not mapped else '本轮仅覆盖了部分条件或原句。' if partial else '两次审核指出了相同的实质问题。'
        changes.append(dict(entry, assessment=detail, flag=flag, basis=verdict['basis'], fix=fix))
    calls = article['calls']
    tools = sum((Counter(c['tools']) for c in calls), Counter())
    elapsed = round(sum(c['seconds'] for c in calls))
    tokens = sum(c['tokens'] or 0 for c in calls)
    completed = article['complete']
    usage = (f"联网 {completed} 轮，检索 {tools['search']} 次，打开或页内查找 "
             f"{tools['find_in_page']+tools['open_page']} 次。共 {len(calls)} 次模型请求，累计 {elapsed} 秒，"
             f"{tokens:,} tokens。初查 {len(article['items'])} 条，撤回 {len(revoked)} 条。")
    status = '核查结束'
    if not article['review_ok'] or any(c['error'] for c in calls if c['step'] != 3):
        status = '本轮未取得完整结果'
    elif any(c['error'] for c in calls):
        status = '重试后完成'
    label = f'建议改 {len(changes)} 处' if changes else '保留原文'
    if paired.get('supplement'):
        label = f'系统建议 {len(changes)} 处，另有对照补充'
        for fix in paired['supplement']:
            if not fix['sources'] or not fix['fix'].strip() or not fix['quote'] or not any(
                    fix['quote'] in text for text in [sample['title']] + sample['lines']):
                raise ValueError('对照补充缺少原句、改句或来源')
    if not completed or not article['review_ok']:
        label = '审核未完成，保持原文'
    return dict(id=article['id'], title=article['title'], url=reference['url'], case=paired.get('case',''),
                verdict=label, status=status, comment=paired['comment'], usage=usage, limits=article['limits'],
                revoked=revoked, new=changes, pending=pending, old=old, edits=preview(sample, edits),
                supplement=paired.get('supplement', []))


def scores(articles):
    total = Counter()
    for a in articles:
        total.update(articles=1, changed=int(bool(a['new'])), changes=len(a['new']), pending=len(a['pending']),
                     discarded=len(a['revoked']), edited=len(a['edits']))
        full, matched = set(), set()
        for v in a['new']:
            full.update(set(v['match']) - set(v['partial']))
            matched.update(v['match'])
            total['novel'] += not v['match']
            total[v['priority']] += 1
        for idx, v in enumerate(a['old'], 1):
            label = 'full' if idx in full else 'part' if idx in matched else 'miss'
            total[label] += 1
            total['old'] += 1
            if v['priority'] == '优先改':
                total['high'] += 1
                total['high_'+label] += 1
    return total


def produce(samples, seal, reference, pairs):
    inputs = {s['id']: s for s in samples}
    targets = [a['id'] for a in seal['articles']]
    if not (len(set(targets)) == len(targets) == len(inputs) == len(samples)
            and set(targets) == set(inputs) == set(reference) == set(map(int,pairs))):
        raise ValueError('样本、封存、参考和逐篇配对清单不一致')
    articles = [present(a, inputs[a['id']], reference[a['id']], pairs[str(a['id'])]) for a in seal['articles']]
    total = scores(articles)
    supplements = sum(len(a['supplement']) for a in articles)
    covered = sum(bool(a['supplement'] or a['new']) for a in articles)
    summary = (f"系统建议经对照筛选后保留 {total['changes']} 条，另补充 {supplements} 条。"
               f"合计 {covered} 篇有可复制的改句。未确认的内容保留原文。")
    method = ('收录正文是同一官方网址的公开收录版本，日期可能早于复核日。命中短引只证明找到了原文。'
              '独立终审根据实际摘录、文章语境和适用时间决定是否采用。未见明确错误不代表所有事实均已证明。')
    withheld = sum(len(v.get('holds', {})) for v in pairs.values())
    notes = [f"模型终审建议采用 {total['changes']+withheld} 条。检查整段语境后暂缓 {withheld} 条。"
             f"下列配对只统计保留的 {total['changes']} 条，不含对照后补充。"
             "未确认包含因证据不足、替换不通顺等原因暂缓的内容。",
             f"上次 {total['high']} 条优先改，完整对应 {total['high_full']} 条，部分对应 {total['high_part']} 条，"
             f"未对应 {total['high_miss']} 条。本轮另有 {total['novel']} 条新增建议。",
             '原文取自同一批线上快照。先完成真实联网调查、补查和独立终审，封存后再对照上次报告。'
             '分析预测、企业业绩、活动主题和营销联系方式不参与政策判断。',
             '各轮限制按产生时记录，后续可能已经解决。公开收录页与网站当前版本可能有差异。'
             '保留原文的候选仅供了解过程，无须自行补证。',
             '实际请求累计耗时不包含排队和取证。用量按渠道返回值计算。']
    return dict(articles=articles, summary=summary, method=method, notes=notes, totals=dict(total))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    for name in ('sample', 'seal', 'reference', 'pairing', 'output'):
        ap.add_argument(name, type=Path)
    args = ap.parse_args()
    data = read(args.pairing)
    if data['seal_sha256'] != sha256(args.seal.read_bytes()).hexdigest():
        ap.error('配对结果与封存文件不一致')
    out = produce(read(args.sample), read(args.seal), old_report(args.reference), data['pairs'])
    with args.output.open('x', encoding='utf8') as f:
        json.dump(out, f, ensure_ascii=False, indent=2)
    print(out['totals'])


if __name__ == '__main__':
    main()
