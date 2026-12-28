#!/usr/bin/env python3
"""用合成文章验证全文差异、对照统计、离线复制内容和安全边界。"""

import base64
import hashlib
import importlib
import json
import re
import subprocess
import sys
import unittest
from html.parser import HTMLParser
from pathlib import Path
from tempfile import TemporaryDirectory


report = importlib.import_module('render-direct-report')


def example(i, group='same'):
    item = dict(line=1, quote='登记当天提交', fix='登记前两周提交', priority='优先改',
                problem='稿件把登记日写成申请截止日，两者相差两周。',
                basis='申请指南说明须在登记日前两周提交材料。',
                sources=[dict(title='活动办公室 · 申请指南', url='https://example.invalid/rules?x=1&y=2')])
    extra = dict(item, quote='周六', fix='周日', problem='登记日有误。', basis='登记日为周日。')
    heading = dict(item, line=0, quote='当天办结', fix='提前两周申请',
                   problem='标题与申请时间不符。')
    title = '公开活动当天办结？关于申请时间、提交材料和办理地点的详细说明'
    lines = [title, '活动定在周六，申请人只需在登记当天提交材料。', '无需改写的正文。\n保留原有空格  和符号 & < >。']
    after = [title.replace(heading['quote'], heading['fix']), '活动定在周日，申请人只需在登记前两周提交材料。', lines[2]]
    refs = [dict(item, a='完整', b='完整'), dict(extra, a='部分', b='完整'),
            dict(heading, a='未对应', b='部分')]
    return dict(id=i, title=title, group=group, lines=lines, after=after, edits=[heading, item, extra],
                old=refs if group == 'same' else [], a=[item] if group == 'same' else [],
                comment='本轮同时更正了标题和正文中的申请时间。', usage='用时 20 秒。',
                limits=['活动计划表中的日期未确认，已保留原文。'], held=1, checked=True)


class Audit(HTMLParser):
    """还原页面上复制功能读取的纯文本，保留未改段和特殊字符。"""

    def __init__(self, page):
        super().__init__()
        self.tags, self.texts, self.key = [], {'before': [], 'after': []}, None
        self.feed(page)
        self.close()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        self.tags.append((tag, attrs))
        if tag in ('h3', 'p') and attrs.get('class') in self.texts:
            self.key = attrs['class']
            self.texts[self.key].append('')

    def handle_data(self, data):
        if self.key:
            self.texts[self.key][-1] += data

    def handle_endtag(self, tag):
        if tag in ('h3', 'p'):
            self.key = None


class RenderTest(unittest.TestCase):
    def test_full_text_preserves_every_paragraph(self):
        a = example(8)
        page = report.render(dict(articles=[a]))
        audit = Audit(page)
        self.assertEqual(audit.texts['before'], a['lines'])
        self.assertEqual(audit.texts['after'], a['after'])
        self.assertIn('<del>六</del>', page)
        self.assertIn('<ins>日</ins>', page)
        self.assertEqual(page.count('class="pair changed"'), 2)
        self.assertEqual(page.count('class="pair kept"'), 1)
        self.assertEqual(page.count('class="copy-edit"'), 3)
        self.assertIn('href="https://example.invalid/rules?x=1&amp;y=2"', page)
        self.assertIn('rel="noopener noreferrer"', page)
        self.assertIn('活动计划表中的日期未确认', page)

    def test_compare_only_direct_reference(self):
        a, b = example(5), example(11, 'fresh')
        page = report.render(dict(articles=[a, b], featured=11))
        self.assertIn('A · 第二阶段</th><td>1</td><td>1</td><td>1</td>', page)
        self.assertIn('B · 本轮</th><td>2</td><td>1</td><td>0</td>', page)
        self.assertIn('最早直接审核 · 3 条', page)
        self.assertIn('第二阶段 A · 1 条', page)
        self.assertIn('本轮 B 的 3 条修改', page)
        self.assertIn('验证记录', page)
        self.assertIn('data-featured="11"', page)
        a['old'][0]['a'] = '通过'
        with self.assertRaises(ValueError):
            report.render(dict(articles=[a]))

    def test_retained_and_failed_articles(self):
        a = example(8, 'fresh')
        a.update(after=a['lines'], edits=[])
        page = report.render(dict(articles=[a]))
        self.assertIn('本次保留原文', page)
        self.assertIn('class="jump" disabled', page)
        self.assertNotIn('class="copy-edit"', page)
        self.assertNotIn('最早直接审核 · ', page)
        a.update(checked=False)
        self.assertIn('核查未完成，保留原文', report.render(dict(articles=[a])))

    def test_blind_checks_do_not_include_a_results(self):
        a = example(37, 'fresh')
        a['old'] = [dict(a['edits'][0], b='部分')]
        a['blind'] = dict(comment='独立查阅了日期', limits='只核实当年',
                          links=[dict(title='核查页', url='https://blind.invalid/')])
        page = report.render(dict(articles=[a]))
        self.assertIn('与独立盲查的 1 条参考逐项对照', page)
        self.assertIn('B · 本轮</th><td>0</td><td>1</td><td>0</td>', page)
        self.assertIn('独立查阅了日期', page)
        self.assertIn('https://blind.invalid/', page)
        self.assertNotIn('A · 第二阶段', page)
        self.assertNotIn('最早直接审核', page)

    def test_no_missing_ambiguous_or_overlapping_changes(self):
        a = example(4)
        for invalid in [[], [a, a], [dict(a, id=False)], [dict(a, group='other')],
                        [dict(a, title='新标题')], [dict(a, after=a['lines'])],
                        [dict(a, after=a['after'][1:])], [dict(a, edits=a['edits'] * 2)]]:
            with self.assertRaises(ValueError):
                report.render(dict(articles=invalid))
        for line, quote in [(True, '周六'), (3, '周六'), (1, ''), (1, '只存在于改稿中的文字'), (1, '在')]:
            a = example(4)
            a['edits'][1].update(line=line, quote=quote)
            with self.assertRaises(ValueError):
                report.changes(a)
        a = example(4)
        # 重叠出现两次的片段也不能唯一定位。
        a['lines'][1] = '三个标点。。。'
        a['edits'] = [dict(a['edits'][1], quote='。。', fix='！')]
        a['after'][1] = '三个标点！。'
        with self.assertRaises(ValueError):
            report.changes(a)

    def test_escaping_and_local_only_policy(self):
        injection = '"><img src=x onerror=alert(1)></script><script>alert(2)</script>'
        a = example(7)
        a['lines'][2] = a['after'][2] = injection
        a['edits'][0].update(problem=injection, basis=injection, priority=injection,
                             sources=[dict(title=injection, url='javascript:alert(1)')])
        a.update(comment=injection, limits=[injection], usage=injection)
        page = report.render(dict(articles=[a], date=injection, notes=[injection],
                                  metrics=[dict(label=injection, value=injection, note=injection)]))
        audit = Audit(page)
        self.assertEqual(audit.texts['after'][-1], injection)
        self.assertEqual(sum(tag == 'script' for tag, _ in audit.tags), 1)
        self.assertFalse(any(tag == 'img' or 'onerror' in attrs for tag, attrs in audit.tags))
        script = re.search(r'<script>(.*?)</script>', page, re.S)[1]
        digest = base64.b64encode(hashlib.sha256(script.encode()).digest()).decode()
        self.assertIn(f"script-src 'sha256-{digest}'", page)
        self.assertIn("default-src 'none'", page)
        for url in ('javascript:alert(1)', 'file:///example', 'https://', 'http://example.invalid/',
                    'https://user@example.invalid/', 'https://[abc', 'https://test.invalid:bad/',
                    '//example.invalid/', 'https://ex\\a', 'https://a.invalid/a b'):
            self.assertNotIn('href=', report.link(dict(title=injection, url=url)))

    def test_cli_with_two_sets(self):
        sample = dict(articles=[example(i, 'same' if i <= 50 else 'fresh') for i in range(1, 81)])
        with TemporaryDirectory() as temp:
            src, out = Path(temp) / 'input.json', Path(temp) / 'report.html'
            src.write_text(json.dumps(sample, ensure_ascii=False), encoding='utf-8-sig')
            subprocess.run([sys.executable, '-B', report.__file__, src, out], check=True, capture_output=True)
            self.assertEqual(report.render(sample).encode(), out.read_bytes())
            page = out.read_text(encoding='utf-8')
        self.assertEqual(page.count('class="row"'), 80)
        self.assertEqual(page.count('class="overview-row"'), 80)
        self.assertIn('同批 50', page)
        self.assertIn('新增 30', page)
        self.assertIn('修改 240 处', page)


if __name__ == '__main__':
    unittest.main()
