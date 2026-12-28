"""第二阶段的隔离测试，合成原文和资料，不联网。"""
import copy
import json
import runpy
import tempfile
import unittest
from pathlib import Path

api = runpy.run_path(str(Path(__file__).with_name("correction-batch.py")))


class BatchTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.cache = Path(self.tmp.name) / 'cache'
        self.cache.mkdir()
        self.s = dict(id=123, title='示例', sha='abc', lines=['申请只需三天。', '费用为四元。'])
        self.url = 'https://example.gov/rule.html'
        self.item = dict(line=1, quote='申请只需三天', problem='天数错误', priority='优先改',
                         basis='须五天', fix='申请须五天',
                         sources=[dict(url=self.url, title='办理规则', quote='至少五天')])
        self.row = dict(ID=123, SHA='abc', Pass=1, Error='', Answer=dict(
            State='completed', Tools=[dict(type='search', sources=[dict(url=self.url)])]))
        self.key = api['query_key'](dict(fetch_url=self.url, quote='至少五天'))
        self.proof = dict(url=self.url, quote='至少五天', page=None, sha256='proof', title='规则',
                          status='matched', excerpt='办理时长至少五天')
        self.label = dict(id=1, action='adopt', reason='纠正期限', basis='至少五天',
                          proof=[1], fix='申请至少需五天', priority='优先改')

    def inventory(self, *items):
        row = copy.deepcopy(self.row)
        row['Answer']['Text'] = json.dumps(dict(items=list(items or (self.item,))))
        api['dump'](self.cache / (self.key + '.json'), self.proof)
        return api['inventory'](self.s, {1: row}, self.cache)

    def event(self, a, *labels):
        packet = api['verify_packet'](a)
        return dict(Error='', PacketSHA=api['packet_hash'](packet),
                    Answer=dict(Text=json.dumps(dict(decisions=list(labels or (self.label,))))))

    def test_valid(self):
        a = self.inventory()
        x = api['classify'](a, self.event(a))
        self.assertEqual(x['items'][0]['action'], 'adopt')
        self.assertEqual(x['items'][0]['span'], [0, 6])

    def test_different_evidence(self):
        a = self.inventory()
        r = self.event(a)
        a['evidence'][0]['excerpt'] = '已经改变'
        with self.assertRaises(ValueError):
            api['classify'](a, r)

    def test_no_search(self):
        self.row['Answer']['Tools'] = []
        a = self.inventory()
        self.assertFalse(a['complete'])
        self.assertTrue(a['limits'])
        self.assertEqual(a['items'], [])

    def test_malformed_reference(self):
        self.item['sources'].append(dict(url='https://[', title='损坏网址', quote='多余引文'))
        a = self.inventory()
        self.assertEqual(len(a['evidence']), 1)
        self.assertEqual(a['items'][0]['sources'][1]['status'], 'untraced')

    def test_untraced(self):
        self.row['Answer']['Tools'][0]['sources'][0]['url'] += '?n=2'
        a = self.inventory()
        self.assertFalse(a['evidence'])
        self.assertEqual(api['classify'](a, self.event(a))['items'][0]['action'], 'pending')

    def test_no_match_and_wrong_id(self):
        for label in (dict(self.label, proof=[]), dict(self.label, proof=[False]),
                      dict(self.label, proof=[2]), dict(self.label, id=2),
                      dict(self.label, fix=''), dict(self.label, action='invalid')):
            a = self.inventory()
            result = api['classify'](a, self.event(a, label))
            self.assertEqual(result['items'][0]['action'], 'pending')

    def test_duplicate_decisions(self):
        a = self.inventory(self.item, self.item)
        result = api['classify'](a, self.event(a, self.label, self.label))
        self.assertFalse(result['review_ok'])
        self.assertEqual([t['action'] for t in result['items']], ['pending', 'pending'])

    def test_order_and_overlap(self):
        a = self.inventory(self.item, dict(self.item, quote='三天'))
        other = dict(self.label, id=2, proof=[2], fix='五天')
        result = api['classify'](a, self.event(a, other, self.label))
        self.assertTrue(result['review_ok'])
        self.assertEqual([t['action'] for t in result['items']], ['adopt', 'pending'])

    def test_repeated_or_unknown_text(self):
        for quote in ('文中没有', '三天'):
            self.s['lines'][0] = '三天，三天。'
            a = self.inventory(dict(self.item, quote=quote))
            self.assertEqual(api['classify'](a, self.event(a))['items'][0]['action'], 'pending')

    def test_wrong_line_only_realigned_when_unique(self):
        a = self.inventory(dict(self.item, line=2))
        self.assertEqual(a['items'][0]['line'], 1)
        self.assertEqual(a['items'][0]['reported_line'], 2)

    def test_archived_evidence(self):
        path = self.cache/'entry.json'
        snap = dict(kind='page', url=self.url, text='办理时长至少五天')
        api['dump'](path, snap)
        for status in ('http_404', 'unsafe_excerpt', 'invalid_path'):
            source = dict(self.proof, status=status)
            self.assertEqual(api['indexed_copy'](source,path)['status'], status)
        source = dict(self.proof, status='http_403')
        result = api['indexed_copy'](source, path)
        self.assertEqual(result['via'], 'indexed')
        for change in (dict(url=self.url+'?n=2'), dict(kind='snippet'), dict(text='办理时长至少七天')):
            path.unlink()
            api['dump'](path, dict(snap, **change))
            self.assertEqual(api['indexed_copy'](source, path)['status'], 'http_403')

    def test_repeat_and_wrong_input(self):
        f = self.cache/'sample.jsonl'
        f.write_text(json.dumps(self.row)+'\n', encoding='utf8')
        for samples, paths in (({123: self.s},[f,f]), ({123: dict(self.s,sha='new')},[f])):
            with self.assertRaises(ValueError):
                api['events'](samples, paths)

    def test_only_empty_failed_review_can_retry(self):
        bad = dict(Error='timeout', Answer=dict(Text=''), PacketSHA='test')
        good = dict(Error='', Answer=dict(Text='{}'), PacketSHA='test')
        for prior in (good, dict(bad, PacketSHA='diff'), dict(bad,Answer=dict(Text='some'))):
            with self.assertRaises(ValueError):
                api['merge_retry']({1: {3: prior}}, {1: {3: good.copy()}})
        rows = {1: {3: bad}}
        api['merge_retry'](rows, {1: {3: good.copy()}})
        self.assertEqual(rows[1][3]['attempts'], [bad])
        with self.assertRaises(ValueError):
            api['merge_retry'](rows, {1: {3: good.copy()}})


if __name__ == '__main__':
    unittest.main()
