#!/usr/bin/env python3
"""从已导入的隔离实例抽样。--check-online 只对比线上公开新闻的指纹和日期。"""
import argparse
import hashlib
import json
import re
import shlex
import subprocess
import unicodedata
from collections import defaultdict
from pathlib import Path

from bs4 import BeautifulSoup, Comment, NavigableString

SEED = 'policy-correction-2b-20261227'
# 预先冻结此前文章评审记录中标明的编号，后续报告写回文档不会改变抽样。
HISTORY = {
    3, 5, 6, 7, 14, 29, 35, 82, 96, 112, 118, 119, 121, 134, 135, 143, 233, 246,
    267, 273, 279, 309, 313, 316, 343, 350, 398, 422, 424, 426, 442, 443, 446,
    473, 475, 489, 553, 557, 584, 611, 615, 642, 650, 678, 724, 730, 762, 788,
    801, 890, 945, 946, 1007, 1023, 1053, 1056, 1060, 1062,
}
QUOTA = {'港澳': 11, '美国': 8, '欧洲': 4, '拉美及加勒比': 4, '其他': 3}
KEYWORDS = {
    '港澳': r'香港|澳门|港籍|来港|赴港|港澳|港校|港大|优才|高才|专才|IANG|CIES|DSE|受养人|留港|港漂',
    '美国': r'美国|赴美|美签|美籍|EB[-‑ ]?[1-5]|NIW|H[-‑ ]?1B|I[-‑ ]?526|USCIS|双递交|美本|美高|杰出人才',
    '欧洲': r'欧洲|希腊|马耳他|葡萄牙|西班牙|土耳其|匈牙利|爱尔兰|意大利|英国|法国|德国|塞浦路斯|欧盟|申根|瑞士',
    '拉美及加勒比': r'巴拿马|加勒比|格林纳达|圣基茨|圣卢西亚|安提瓜|多米尼克|萨尔瓦多|阿根廷|墨西哥|巴西',
}
PUBLIC = "FROM pages WHERE status='published' AND page_type='news' AND deleted_at IS NULL"
BLOCKS = set('address article aside blockquote br caption dd div dl dt figcaption figure footer '
             'h1 h2 h3 h4 h5 h6 header hr li main ol p pre section table td th tr ul'.split())


def digest(s):
    return hashlib.sha256(s.encode()).hexdigest()


def query(columns, *, online=False, ids=()):
    # 固定目标和命令。远程只允许读取用于比对的摘要，不传回正文或连接配置。
    select = 'id, DATE(created_at), DATE(updated_at), SHA2(title,256), SHA2(content,256)'
    if not online:
        select = columns
    sql = f'START TRANSACTION READ ONLY; SELECT {select} {PUBLIC}'
    if ids:
        sql += ' AND id IN (' + ','.join(str(int(i)) for i in ids) + ')'
    sql += ' ORDER BY id; ROLLBACK;'
    container = 'immigration-mysql' if online else 'review-b583-mysql'
    cmd = ['docker', 'exec', '-i', container, 'sh', '-c',
           'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot --default-character-set=utf8mb4 '
           '--batch --skip-column-names --raw "$MYSQL_DATABASE"']
    if online:
        cmd = ['ssh', '-o', 'BatchMode=yes', '-o', 'ConnectTimeout=8', 'mygo-prod', shlex.join(cmd)]
    data = subprocess.run(cmd, input=sql.encode(), capture_output=True, check=True, timeout=60)
    return {int(r[0]): r[1:] for r in (s.split('\t') for s in data.stdout.decode().splitlines())}


def metadata(check_online):
    result = {}
    rows = query('id, DATE(created_at), DATE(updated_at), HEX(title), SHA2(content,256)')
    for i, (created, updated, title, sha) in rows.items():
        result[i] = dict(id=i, title=bytes.fromhex(title).decode(), sha=sha,
                         created=created, updated=updated)
    if check_online:
        compare_online(result, query('', online=True))
    return result


def compare_online(local, remote):
    expected = {i: [r['created'], r['updated'], digest(r['title']), r['sha']] for i, r in local.items()}
    if expected != remote:
        raise ValueError('两地公开新闻清单、日期或指纹不同，请重新核对快照')


def topic(title):
    return next((k for k, pattern in KEYWORDS.items() if re.search(pattern, title, re.I)), '其他')


def draw(rows, old_ids, quota=QUOTA):
    # 每个主题按入库月轮抽，月和月内文章均按种子排序。去重先纳入历史稿。
    excluded = set(old_ids) | HISTORY
    seen_titles, seen_content = set(), set()
    bins = defaultdict(lambda: defaultdict(list))
    for i in sorted(rows, key=lambda n: (n not in excluded, digest(f'{SEED}/id/{n}'))):
        item = rows[i]
        title = re.sub(r'[\W_]+', '', unicodedata.normalize('NFKC', item['title']).casefold())
        duplicate = title in seen_titles or item['sha'] in seen_content
        seen_titles.add(title)
        seen_content.add(item['sha'])
        if not duplicate and i not in excluded:
            bins[topic(item['title'])][item['created'][:7]].append(i)
    out = []
    for key, count in quota.items():
        months = bins[key]
        order = sorted(months, key=lambda m: digest(f'{SEED}/{key}/{m}'))
        pool = [months[m][j] for j in range(count) for m in order if j < len(months[m])]
        if len(pool) < count:
            raise ValueError(f'{key} 可用样本不足')
        out.extend(pool[:count])
    return sorted(out, key=lambda i: digest(f'{SEED}/order/{i}'))


def lines(html):
    # 不用 str.split()，它会把 Go 不视作空白的 U+001E 吞掉。
    doc = BeautifulSoup(html, 'html5lib')
    for element in doc.select('script,style,noscript'):
        element.decompose()
    result, buf = [], []

    def flush():
        text = re.sub(r'[\t-\r \x85\xa0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+',
                      ' ', ''.join(buf)).strip(' ')
        if text:
            result.append(text)
        buf.clear()

    def visit(node):
        if isinstance(node, Comment):
            return
        if isinstance(node, NavigableString):
            buf.append(str(node))
            return
        if node.name in BLOCKS:
            flush()
        for child in node.children:
            visit(child)
        if node.name in BLOCKS:
            flush()

    visit(doc.body)
    flush()
    if not result:
        raise ValueError('没有可读的正文')
    return result


def assemble(old, rows, fresh_ids):
    original = {s['id'] for s in old}
    if len(old) != 50 or len(original) != 50 or len(fresh_ids) != 30 or len(original | set(fresh_ids)) != 80:
        raise ValueError('两组样本数量或去重校验失败')
    for s in old:
        if s['id'] not in rows or any(s[k] != v for k, v in rows[s['id']].items()):
            raise ValueError(f"历史原文快照不一致 #{s['id']}")
    selected = original | set(fresh_ids)
    raw = query('id, HEX(content)', ids=sorted(selected))
    layout = {str(i): bytes.fromhex(row[0]).decode() for i, row in raw.items()}
    if raw.keys() != selected or any(digest(layout[str(i)]) != rows[i]['sha'] for i in selected):
        raise ValueError('提取前后文章状态或正文指纹变化')
    fresh = [dict(rows[i], lines=lines(layout[str(i)])) for i in fresh_ids]
    return fresh, layout


def save(path, data):
    if path.exists() and json.loads(path.read_text(encoding='utf-8')) == data:
        return
    with path.open('x', encoding='utf-8') as stream:
        json.dump(data, stream, ensure_ascii=False, indent=2)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('previous', type=Path)
    ap.add_argument('directory', type=Path)
    ap.add_argument('--check-online', action='store_true')
    args = ap.parse_args()
    old = json.loads(args.previous.read_text(encoding='utf-8-sig'))
    rows = metadata(args.check_online)
    ids = draw(rows, [s['id'] for s in old])
    fresh, layout = assemble(old, rows, ids)
    args.directory.mkdir(parents=True, exist_ok=True)
    save(args.directory / 'layout.json', layout)
    save(args.directory / 'fresh.json', fresh)
    print(f'公开新闻 {len(rows)} 篇，历史 {len(old)} 篇，新增 {len(fresh)} 篇，线上比对 {args.check_online}')
    print('新增编号', ids)


if __name__ == '__main__':
    main()
