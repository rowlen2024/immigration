#!/usr/bin/env python3
import hashlib
import runpy
import unittest
from pathlib import Path

C = runpy.run_path(str(Path(__file__).with_name('compare-direct.py')))


class ComparisonTest(unittest.TestCase):
    def setUp(self):
        self.html = '<p><b>原句</b>保留。</p>'
        self.sample = dict(id=1, title='标题', lines=['原句保留。'], sha=hashlib.sha256(self.html.encode()).hexdigest())
        self.item = dict(id=1, action='adopt', priority='优先改', quote='原句', line=1,
                         replacement='改句', problem='问题', proof=[1], decision=dict(basis='适用期'))
        e = dict(id=1, url='https://www.example.gov/law', title='公告', via='direct', excerpt='适用时间')
        self.a = dict(self.sample, after=['标题', '改句保留。'], checked=True, items=[self.item],
                      calls=[], limits=[], evidence=[e])
        self.judge = dict(pairs={'1': [1, -2]}, comment='对照', holds={'1': '上下文不合适'})
        self.old = dict(id=1, title='标题', old=[{'priority': '优先改'}, {'priority': '补限定'}],
                        new=[dict(match=[2], partial=[2]), dict(match=[2], partial=[])])
        self.blind = dict(id=1, comment='查过具体证据', limits='', links=[e], items=self.old['old'])

    def compose(self, fresh=False, safe=False):
        return C['compose'](self.sample, self.html, self.a, self.judge,
                            None if fresh else self.old, self.blind if fresh else None, safe)

    def test_actual_versus_filtered(self):
        raw, export = self.compose()
        self.assertEqual(export['html'], '<p><b>改句</b>保留。</p>')
        self.assertEqual(raw['edits'][0]['warning'], '上下文不合适')
        self.assertEqual(C['scores']([raw], 'b'), (1, 1, 0))
        safe, export = self.compose(safe=True)
        self.assertEqual(export['html'], self.html)
        self.assertEqual(C['scores']([safe], 'b'), (0, 0, 2))

    def test_disjoint_references(self):
        raw, _ = self.compose(True)
        self.assertFalse(raw['a'])
        self.assertNotIn('a', raw['old'][0])
        self.assertEqual(C['scores']([raw], 'b', True), (1, 0, 0))

    def test_full_counts_only_once(self):
        raw, _ = self.compose()
        self.assertEqual(C['scores']([raw], 'a'), (1, 0, 1))
        self.assertEqual(C['status']([[-1], [1], [1]], 1), '完整')

    def test_grade_required(self):
        for value in ({}, {'1': [0]}, {'1': [3]}, {'1': [1, -1]}, {'1': [True]}):
            self.judge['pairs'] = value
            with self.assertRaises(ValueError):
                self.compose()

    def test_body_replay(self):
        self.a['after'][1] = '意外的改动'
        with self.assertRaises(ValueError):
            self.compose()

    def test_missing_material(self):
        self.a['evidence'][0]['excerpt'] = ''
        with self.assertRaises(ValueError):
            self.compose()

    def test_actual_pdf_page_wins(self):
        self.a['evidence'][0].update(url='https://www.example.gov/file.pdf#page=1', page=4)
        self.assertEqual(self.compose()[0]['edits'][0]['sources'][0]['url'],
                         'https://www.example.gov/file.pdf#page=4')


if __name__ == '__main__':
    unittest.main()
