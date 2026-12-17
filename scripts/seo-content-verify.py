#!/usr/bin/env python3
"""
正文内容校验（上线前最终闸门）。

为什么需要这个脚本：
  seo-content-cleanup.sql 里的统计指标只覆盖「计数」类问题，
  而「标签开闭是否配对」「href 是否完整」这类结构性问题，
  SQL 判不准 —— MySQL 的 REPLACE() 大小写不敏感，
  '<h2>a</h2>' 会被数成 open=3 / close=5，直接误报；
  MySQL 8.0.41 又没有 REGEXP_COUNT。
  所以结构校验必须用 HTML 解析器口径来做。

用法：
  # 从运行中的容器读取（默认容器名 immigration-mysql）
  # 账号/密码/库名自动从容器环境变量读取，不写死
  python3 scripts/seo-content-verify.py

  # 指定容器
  python3 scripts/seo-content-verify.py --container immigration-mysql

  # 从环境文件读凭据（推荐用于生产，不入库）
  python3 scripts/seo-content-verify.py --env-file /path/to/.env.seo

  # 直接命令行指定
  python3 scripts/seo-content-verify.py --db-name mydb --db-user myuser --db-pass secret

  # 从本地 JSON 文件读取（导出格式：{"pages":[{"id":..,"content":..}], "cases":[...]})
  python3 scripts/seo-content-verify.py --file dump.json

退出码：0 = 全部通过，1 = 存在失败项，2 = 无法读取数据（不算通过）。
"""
import json
import os
import re
import subprocess
import sys
from collections import Counter
from html.parser import HTMLParser

SITE_HOSTS = ('northstarvisa.com', 'www.northstarvisa.com')
DEFAULT_CONTAINER = 'immigration-mysql'


def is_internal(href: str) -> bool:
    """站内链接判定：绝对 URL 指向本站域名，或以 / 开头的相对路径。"""
    if not href:
        return False
    href = href.strip()
    if href.startswith('/'):
        # 协议相对 URL //example.com 不算站内
        return not href.startswith('//')
    m = re.match(r'^https?://([^/?#]+)', href, re.I)
    if not m:
        return False
    return m.group(1).lower() in SITE_HOSTS


class LinkCollector(HTMLParser):
    """收集 <a> 的 href/rel 与所有标题标签，用于结构校验。"""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.links = []
        self.headings = []          # (level, opened)
        self.tag_stack = []
        self.unclosed = []
        self.mismatched = []

    VOID = {'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input',
            'link', 'meta', 'param', 'source', 'track', 'wbr'}

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == 'a':
            self.links.append((d.get('href', ''), d.get('rel', '')))
        if re.fullmatch(r'h[1-6]', tag):
            self.headings.append((int(tag[1]), 'open'))
            self.tag_stack.append((tag, int(tag[1])))
        elif tag not in self.VOID:
            self.tag_stack.append((tag, None))

    def handle_endtag(self, tag):
        if re.fullmatch(r'h[1-6]', tag):
            self.headings.append((int(tag[1]), 'close'))
        if tag in self.VOID:
            return
        # 找到最近的同名开标签
        for i in range(len(self.tag_stack) - 1, -1, -1):
            if self.tag_stack[i][0] == tag:
                # 中间被跳过的标签记为未闭合
                for skipped in self.tag_stack[i + 1:]:
                    if skipped[1] is not None:
                        self.unclosed.append(skipped[0])
                del self.tag_stack[i:]
                return
        # 没有对应的开标签
        if tag in ('h1', 'h2', 'h3', 'h4', 'h5', 'h6'):
            self.mismatched.append(tag)

    def finalize(self):
        """解析结束后检查标签栈中残留的标签。

        🚨 必须有这一步：handle_endtag 只在遇到结束标签时才做配对检查，
        正文以「<h2>标题」结尾（后面没有 </h2>）时，
        标签栈里的 <h2> 永远不会被弹出，也就没被报成未闭合 ——
        这类「文末未闭合标题」会一路漏过上线闸门。
        """
        for tag, level in self.tag_stack:
            if level is not None:
                self.unclosed.append(tag)


def read_db_config(container, args):
    """解析数据库连接配置。

    优先级：命令行参数 > --env-file > 容器内环境变量 > 本地默认值。
    写死凭据会导致脚本在生产环境直接连不上（或误连到别的库），
    所以这里一律从目标环境读取。
    """
    def arg_value(name):
        if name in args:
            idx = args.index(name)
            if idx + 1 < len(args):
                return args[idx + 1]
        return None

    # 1) --env-file：站方可放一个不入库的环境文件
    env_file = arg_value('--env-file')
    env = {}
    if env_file and os.path.isfile(env_file):
        with open(env_file, encoding='utf-8') as f:
            for line in f:
                line = line.strip()
                if not line or line.startswith('#') or '=' not in line:
                    continue
                k, v = line.split('=', 1)
                env[k.strip()] = v.strip().strip('"').strip("'")

    # 2) 容器内环境变量（compose 注入的 MYSQL_* ）
    if not env:
        probe = subprocess.run(
            ['docker', 'exec', container, 'sh', '-ec',
             'printf "%s\\n" "$MYSQL_USER" "$MYSQL_PASSWORD" "$MYSQL_DATABASE"'],
            capture_output=True,
        )
        if probe.returncode == 0:
            lines = probe.stdout.decode('utf-8', 'replace').split('\n')
            for key, value in zip(('MYSQL_USER', 'MYSQL_PASSWORD', 'MYSQL_DATABASE'),
                                  lines[:3]):
                if value:
                    env[key] = value

    db_user = arg_value('--db-user') or env.get('MYSQL_USER') or 'root'
    db_pass = arg_value('--db-pass') or env.get('MYSQL_PASSWORD') or env.get('MYSQL_ROOT_PASSWORD') or ''
    db_name = arg_value('--db-name') or env.get('MYSQL_DATABASE') or 'immigration'

    return db_user, db_pass, db_name


def load_pages(args):
    if '--file' in args:
        path = args[args.index('--file') + 1]
        with open(path, encoding='utf-8') as f:
            data = json.load(f)
        pages = list(data.get('pages') or [])
        cases = list(data.get('cases') or [])
        return pages + cases

    container = DEFAULT_CONTAINER
    if '--container' in args:
        container = args[args.index('--container') + 1]

    # 🚨 凭据不能写死：生产库的账号 / 密码 / 库名与本地不一定一致。
    #    优先从目标容器里读 compose 注入的环境变量，拿不到再退回命令行参数，
    #    最后才用本地默认值（仅限本地开发）。
    db_user, db_pass, db_name = read_db_config(container, args)

    query = (
        "SELECT 'page', id, content FROM pages "
        "UNION ALL SELECT 'case', id, content FROM cases"
    )
    out = subprocess.run(
        ['docker', 'exec', '-e', f'MYSQL_PWD={db_pass}', container, 'mysql',
         f'-u{db_user}', db_name,
         '-N', '-B', '--default-character-set=utf8mb4', '-e', query],
        capture_output=True,
    )
    if out.returncode != 0:
        print(f'❌ 数据库读取失败：{out.stderr.decode("utf-8", "replace").strip()}',
              file=sys.stderr)
        print(f'   当前使用的库名：{db_name}，账号：{db_user}', file=sys.stderr)
        print('   可用 --db-name / --db-user / --db-pass 或 --env-file 指定。',
              file=sys.stderr)
        sys.exit(2)

    text = out.stdout.decode('utf-8', errors='replace')
    rows = []
    for line in text.split('\n'):
        if '\t' not in line:
            continue
        parts = line.split('\t', 2)
        if len(parts) < 3:
            continue
        kind, pid, content = parts
        rows.append({'id': f'{kind}-{pid}', 'content': content})
    return rows


def main():
    args = sys.argv[1:]
    rows = load_pages(args)

    # ⚠️ 空结果绝不能报 PASS —— 否则数据库连不上会被误读成「一切正常」
    if not rows:
        print('❌ 未读取到任何正文数据，无法校验。')
        print('   请确认数据库可访问、pages/cases 表非空，且容器名正确。')
        sys.exit(2)

    rel_counter = Counter()
    internal_nf = []
    external_nf = []
    h1_pages = []
    h1_total = 0
    marker_leak = []
    unclosed = []
    mismatched = []
    broken_href = []
    leftover_www = []
    deep_heading = []

    for row in rows:
        content = row.get('content') or ''
        rid = row.get('id')

        if '__SEOFIX_REL__' in content or 'data-seofix-rel' in content:
            marker_leak.append(rid)

        parser = LinkCollector()
        try:
            parser.feed(content)
            parser.close()
        except Exception as exc:  # noqa: BLE001
            print(f'⚠️  id={rid} HTML 解析异常：{exc}', file=sys.stderr)

        # 🚨 解析结束后检查标签栈残留 —— 正文以「<h2>标题」结尾、
        #    没有对应 </h2> 的情况，只在 handle_endtag 里是查不出来的。
        parser.finalize()

        h1 = sum(1 for lvl, kind in parser.headings if lvl == 1 and kind == 'open')
        h1_total += h1
        if h1:
            h1_pages.append(rid)

        for lvl, kind in parser.headings:
            if lvl >= 4 and kind == 'open':
                deep_heading.append(rid)

        for tag in parser.unclosed:
            unclosed.append((rid, tag))
        for tag in parser.mismatched:
            mismatched.append((rid, tag))

        for href, rel in parser.links:
            if not href:
                broken_href.append((rid, '<a> 缺少 href'))
                continue
            if re.fullmatch(r'\d+', href):
                broken_href.append((rid, href))
            if href.endswith('www.') or '"www.' in href:
                leftover_www.append((rid, href))

            internal = is_internal(href)
            if rel:
                rel_counter[('站内' if internal else '外链', rel)] += 1
            if 'nofollow' in (rel or '').lower():
                (internal_nf if internal else external_nf).append((rid, href))

    print(f'样本正文数: {len(rows)}')
    print('\n## H1 治理')
    print(f'  正文含 H1 的条目: {len(h1_pages)}')
    print(f'  H1 总数: {h1_total}')
    print(f'  残留 h4~h6 的条目: {len(set(deep_heading))}')

    print('\n## rel 取值分布')
    for (kind, val), n in sorted(rel_counter.items(), key=lambda x: -x[1]):
        flag = '  <- 站内不该有 nofollow' if kind == '站内' and 'nofollow' in val else ''
        print(f'  {kind}  rel="{val}"  x {n}{flag}')

    print('\n## 结构完整性')
    print(f'  未闭合标题标签: {len(unclosed)}')
    for rid, tag in unclosed[:8]:
        print(f'      id={rid}: <{tag}>')
    print(f'  孤立闭合标签: {len(mismatched)}')
    for rid, tag in mismatched[:8]:
        print(f'      id={rid}: </{tag}>')
    print(f'  损坏的 href: {len(broken_href)}')
    for rid, href in broken_href[:8]:
        print(f'      id={rid}: {href}')
    print(f'  残留 www. 尾巴: {len(leftover_www)}')
    for rid, href in leftover_www[:8]:
        print(f'      id={rid}: {href}')
    print(f'  内部标记残留: {len(marker_leak)}')

    print('\n## nofollow 结果')
    print(f'  站内 nofollow: {len(internal_nf)}')
    for rid, href in internal_nf[:8]:
        print(f'      id={rid}: {href}')
    print(f'  外链 nofollow: {len(external_nf)}  (应保留)')

    checks = [
        ('正文 H1 已清零', h1_total == 0),
        ('无残留 h4~h6', not deep_heading),
        ('站内 nofollow 为 0', not internal_nf),
        ('标题标签开闭配对', not unclosed and not mismatched),
        ('href 完整', not broken_href),
        ('无残留 www. 尾巴', not leftover_www),
        ('无内部标记残留', not marker_leak),
        ('外链 nofollow 已保留', len(external_nf) > 0),
    ]

    print('\n## 结论')
    failed = 0
    for label, ok in checks:
        print(f'  {"PASS" if ok else "FAIL"}  {label}')
        if not ok:
            failed += 1

    if failed:
        print(f'\n❌ {failed} 项未通过，请勿上线。')
        return 1
    print('\n✅ 全部通过，可以上线。')
    return 0


if __name__ == '__main__':
    sys.exit(main())
