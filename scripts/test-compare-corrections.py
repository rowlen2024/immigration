"""最终逐篇对照与段落预览的无网络回归。"""
import runpy
import unittest
from pathlib import Path

api = runpy.run_path(str(Path(__file__).with_name("compare-corrections.py")))


class CompareTests(unittest.TestCase):
    def test_disjoint_edits_include_title(self):
        s = dict(title='三天', lines=['花费九元，为期三天。'])
        out = api['preview'](s, {0: [(0, 2, '三天', '五天')], 1: [
            (2, 4, '九元', '十二元'), (7, 9, '三天', '五天')]})
        self.assertEqual([v['after'] for v in out], ['五天', '花费十二元，为期五天。'])
        self.assertEqual(s['title'], '三天')

    def test_avoid_overlapping_or_mismatch(self):
        s = dict(title='标题', lines=['办理时间三天'])
        for edits in [[(4, 6, '两天', '五天')], [(0, 6, '办理时间三天', '五天'), (4, 6, '三天', '五天')]]:
            with self.assertRaises(ValueError):
                api['preview'](s, {1: edits})

    def test_count_issues_only_once(self):
        original = [{'priority':'优先改'}, {'priority':'优先改'}, {'priority':'补限定'}]
        new = [dict(match=[1,2], partial=[1,2], priority='优先改'),
               dict(match=[1], partial=[], priority='补限定')]
        pending = [dict(match=[3], partial=[])]
        result = api['scores']([dict(old=original, new=new, pending=pending, revoked=[], edits=[])])
        self.assertEqual((result['full'], result['part'], result['miss']), (1, 1, 1))
        self.assertEqual(result['high_full'], 1)
        self.assertEqual(result['high_part'], 1)
        self.assertEqual(result['high_miss'], 0)

    def test_align(self):
        self.assertEqual(api['align']([-1,2],2), ([1,2],[1]))
        for value in [[1,-1],[0],[-3],[True]]:
            with self.assertRaises(ValueError):
                api['align'](value,2)


if __name__ == '__main__':
    unittest.main()
