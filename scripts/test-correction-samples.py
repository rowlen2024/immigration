"""第二阶段 B 的样本选择和快照保护。只用合成数据，不访问数据库。"""
import json
import runpy
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

api = runpy.run_path(str(Path(__file__).with_name('correction-samples.py')))


def item(i, title, month='01', html=None):
    return dict(id=i, title=title, created=f'2026-{month}-01', updated='2026-12-01',
                sha=api['digest'](html if html is not None else str(i)))


class SampleTests(unittest.TestCase):
    def test_stable_across_input_order_and_two_months(self):
        rows = {i: item(i, f'香港样本 {i}', '03' if i == 2010 else '10') for i in range(2000, 2011)}
        picked = api['draw'](rows, [], {'港澳': 2})
        self.assertIn(2010, picked)
        self.assertEqual(picked, api['draw'](dict(reversed(rows.items())), [], {'港澳': 2}))

    def test_exclude_history_old_and_duplicates(self):
        rows = {
            3: item(3, '香港旧实验'),
            2000: item(2000, '香港Ａ', html='旧文'),
            2001: item(2001, '香港 a！'),
            2002: item(2002, '香港新标题', html='旧文'),
            2003: item(2003, '香港新文章'),
            2004: item(2004, '香港新文章。'),
        }
        self.assertIn(api['draw'](rows, [2000], {'港澳': 1})[0], {2003, 2004})
        with self.assertRaisesRegex(ValueError, '不足'):
            api['draw'](rows, [2000], {'港澳': 2})

    def test_topic_uses_title_only(self):
        self.assertEqual([api['topic'](s) for s in ('高才', 'EB-5', '土耳其', '巴拿马', '活动')],
                         list(api['QUOTA']))

    def test_lines_preserve_inline_and_control_characters(self):
        html = ('<h2>项目</h2><p>资格<b>和</b>金额&nbsp;1 &amp; 2<br>年限</p>'
                '<script>恶意</script><style>规则</style><noscript>忽略</noscript><!--注释-->'
                '<table><tr><td>甲</td><td>乙\x1e</td></tr></table>')
        self.assertEqual(api['lines'](html), ['项目', '资格和金额 1 & 2', '年限', '甲', '乙\x1e'])
        with self.assertRaisesRegex(ValueError, '正文'):
            api['lines']('<p><br></p>')

    def test_remote_never_reads_full_html(self):
        with patch.object(subprocess, 'run') as run:
            run.return_value.stdout = b''
            api['query']('id, HEX(content)', online=True)
            sql = run.call_args.kwargs['input'].decode()
            self.assertIn('READ ONLY', sql)
            self.assertIn('SHA2(content,256)', sql)
            self.assertNotIn('HEX(content)', sql)
            self.assertIn("status='published'", sql)
            self.assertIn("page_type='news'", sql)
            self.assertIn('deleted_at IS NULL', sql)
            self.assertIn('ROLLBACK', sql)

    def test_compare_online_rejects_changed_title_or_missing_id(self):
        row = item(2000, '示例')
        remote = {2000: [row['created'], row['updated'], api['digest'](row['title']), row['sha']]}
        api['compare_online']({2000: row}, remote)
        for invalid in ({2000: dict(row, title='修改')}, {}):
            with self.assertRaisesRegex(ValueError, '指纹'):
                api['compare_online'](invalid, remote)

    def test_assemble_verifies_input_and_raw_html(self):
        raw = {i: f"<p class='原样'>{i}&amp;示例</p>" for i in range(2000, 2080)}
        rows = {i: item(i, f'文章 {i}', html=html) for i, html in raw.items()}
        old = list(rows.values())[:50]
        fresh = list(range(2050, 2080))
        with self.assertRaisesRegex(ValueError, '去重'):
            api['assemble'](old, rows, fresh[:-1] + [2000])
        with self.assertRaisesRegex(ValueError, '历史'):
            api['assemble']([dict(old[0], sha='wrong')] + old[1:], rows, fresh)
        with patch.object(subprocess, 'run') as run:
            run.return_value.stdout = ''.join(f'{i}\t{html.encode().hex()}\n' for i, html in raw.items()).encode()
            result, layout = api['assemble'](old, rows, fresh)
            self.assertEqual(len(result), 30)
            self.assertEqual(layout, {str(i): content for i, content in raw.items()})
            self.assertEqual(result[0]['lines'], ['2050&示例'])
            rows[2050]['sha'] = 'wrong'
            with self.assertRaisesRegex(ValueError, '正文指纹'):
                api['assemble'](old, rows, fresh)

    def test_file_cannot_be_replaced(self):
        with tempfile.TemporaryDirectory() as base:
            path = Path(base) / 'fresh.json'
            api['save'](path, [1])
            api['save'](path, [1])
            with self.assertRaises(FileExistsError):
                api['save'](path, [2])
            self.assertEqual(json.loads(path.read_text()), [1])


if __name__ == '__main__':
    unittest.main()
