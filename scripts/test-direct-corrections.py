#!/usr/bin/env python3
import copy
import json
import runpy
import tempfile
import unittest
from pathlib import Path

D = runpy.run_path(str(Path(__file__).with_name('direct-corrections.py')))
C = D['C']
SAMPLE = dict(id=1, sha='abc', title='题目', lines=['左甲中乙右。', '双双'])
URL = 'https://www.example.gov/paper'


def reply(item, step=1):
    a = dict(Text=json.dumps(dict(items=[item])), State='completed', Tokens=1, Seconds=1,
             Model='model', Tools=[dict(type='open_page', url=URL)])
    return dict(ID=1, SHA='abc', Pass=step, Error='', Answer=a)


class DirectTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.src = dict(url=URL, title='公告', quote='符合条件的家庭')
        self.change = dict(line=1, quote='甲', fix='示例', problem='错误', basis='适用对象',
                           priority='优先改', sources=[self.src])
        self.first = reply(self.change)
        self.second = reply(dict(id=1, keep=True, fix='新', basis='范围', reason='确认', proof=[1]), 2)
        self.second['Answer'].update(State='chat', Tools=[])
        f = self.root / (C['query_key'](dict(fetch_url=URL, quote=self.src['quote'])) + '.json')
        self.cache_path = f
        C['dump'](f, dict(self.src, status='matched', excerpt='符合条件的家庭', page=1, sha256='src'))
        self.article = C['inventory'](SAMPLE, {1: self.first}, self.root)
        self.second['PacketSHA'] = C['packet_hash'](D['packet'](SAMPLE, self.article))

    def seal(self):
        return D['adjudicate'](SAMPLE, self.article, self.second, self.root)

    def test_all_text(self):
        self.assertEqual(self.seal()['after'], ['题目', '左新中乙右。', '双双'])

    def test_two_edits_on_one_line(self):
        self.assertEqual(D['apply_lines'](SAMPLE, [self.change, dict(line=1, quote='乙', fix='新')])[1],
                         '左示例中新右。')

    def test_ambiguous_and_invalid(self):
        for t in (dict(line=2, quote='双', fix='新'), dict(line=1, quote='甲', fix='【联系方式已隐藏】'),
                  dict(line=1, quote='甲', fix='<i>'), dict(line=-1, quote='双', fix='新'),
                  dict(line=1, quote='左甲', fix='新')):
            with self.assertRaises(ValueError):
                D['apply_lines'](SAMPLE, [self.change, t])

    def test_trace_required(self):
        self.second['Answer']['Text'] = '{"items":[{"id":1,"keep":true,"reason":"校验","proof":[2],"basis":"无","fix":"改"}]}'
        a = self.seal()
        self.assertEqual(a['items'][0]['action'], 'hold')
        self.assertEqual(a['after'][1], SAMPLE['lines'][0])

    def test_forged_evidence_number_ignored(self):
        t = dict(sources=[dict(self.src, trace='absent', evidence=999)])
        C['attach'](t, self.root, [])
        self.assertNotIn('evidence', t['sources'][0])

    def test_failed_call_is_not_success(self):
        self.second['Error'] = '失败'
        self.assertFalse(self.seal()['checked'])

    def test_bind_packet(self):
        self.first['SHA'] = 'other'
        self.second['PacketSHA'] = 'wrong'
        with self.assertRaises(ValueError):
            self.seal()

    def test_bad_ids(self):
        self.second['Answer']['Text'] = '{"items":[{"id":2,"keep":false,"reason":"x"}]}'
        self.assertFalse(self.seal()['checked'])

    def test_missing_source(self):
        self.article['items'][0]['sources'][0].pop('evidence')
        with self.assertRaises(ValueError):
            self.seal()

    def test_web_on_missing(self):
        self.article['items'][0]['sources'][0].pop('evidence')
        self.second = reply(dict(id=1, keep=True, fix='新', basis='范围', reason='确认', sources=[self.src]), 2)
        self.second['PacketSHA'] = C['packet_hash'](D['packet'](SAMPLE, self.article))
        self.assertEqual(self.seal()['items'][0]['action'], 'adopt')

    def test_explicit_rejection(self):
        self.second['Answer']['Text'] = '{"items":[{"id":1,"keep":false,"reason":"x"}]}'
        self.assertEqual(self.seal()['items'][0]['action'], 'drop')

    def test_explicit_approval_must_include_proof(self):
        self.second['Answer']['Text'] = '{"items":[{"id":1,"keep":true,"reason":"确认","same":true,"proof":[1]}]}'
        self.assertEqual(self.seal()['after'][1], '左示例中乙右。')
        self.second['Answer']['Text'] = '{"items":[{"id":1,"keep":true,"reason":"确认","same":true}]}'
        self.assertEqual(self.seal()['items'][0]['action'], 'hold')

    def test_retry(self):
        def log(name, row):
            file = self.root / name
            file.write_text(json.dumps(row), encoding='utf-8')
            return file
        prev = copy.deepcopy(self.first)
        prev['Error'] = '超时'
        prev['Answer']['Text'] = ''
        x, y = log('x', prev), log('y', self.first)
        self.assertEqual(len(D['records']({1: SAMPLE}, [x, y])[1][1]['retries']), 1)
        with self.assertRaises(ValueError):
            D['records']({1: SAMPLE}, [y, y])

    def test_structure_not_semantics(self):
        r = self.first
        raw = r['Answer']['Text']
        r['Answer']['Text'] = raw.replace('}]', '}', 1)
        r['Error'] = '调查结果格式错误'
        D['restore_structure'](r)
        self.assertTrue(r['restored'])
        self.assertEqual(r['Answer']['Text'], raw)
        r['Error'] = '调查结果格式错误'
        r['Answer']['Text'] = raw[:-5]
        D['restore_structure'](r)
        self.assertTrue(r['Error'])


if __name__ == '__main__':
    unittest.main()
