#!/usr/bin/env python3
"""纠错报告离线测试，全部使用合成输入。"""

import importlib
import json
from html.parser import HTMLParser
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest

report = importlib.import_module("render-correction-report")


def example(number=7):
    item = {
        "priority": "优先改", "pos": "第 2 段", "quote": "活动开始当天提交即可。",
        "problem": "申请时间写成了活动开始时间，可能让申请人错过报名。",
        "basis": "报名指南要求提前两周提交。", "fix": "请在活动开始两周前提交申请。",
        "sources": [["活动办公室的报名指南", "https://example.invalid/rules?a=1&b=2#page=2"]],
    }
    return {
        "id": number, "title": "申请活动，哪些日期会影响报名？", "url": "https://example.invalid/post",
        "case": "时间窗口", "verdict": "部分命中", "comment": "识别了提交日期的差异。",
        "status": "已完成", "usage": "调用 2 次", "limits": ["未能读取附表"], "revoked": ["撤回地域要求"],
        "old": [item, dict(item, priority="补限定"), dict(item, priority="时效更新")],
        "new": [dict(item, match=[1, 2], partial=[2], assessment="第 2 项只覆盖了部分条件。", flag="已核对",
                     extra=[["补充公告", "https://example.invalid/add"]])],
        "pending": [dict(item, match=[3], partial=[], assessment="资料不充分。")],
    }


class AuditHTML(HTMLParser):
    def __init__(self, page):
        super().__init__()
        self.tags = []
        self.feed(page)
        self.close()

    def handle_starttag(self, tag, attrs):
        self.tags.append((tag, dict(attrs)))


class RenderTests(unittest.TestCase):
    def test_pairs_once_and_pending_excluded(self):
        a = example()
        a["new"].append(dict(a["new"][0], match=[1, 1, 2], partial=[1, 2]))
        c = report.Comparison.from_article(a)
        self.assertEqual(c.full, {1})
        self.assertEqual(c.partial, {2})
        self.assertEqual(c.missing, {3})
        self.assertEqual(c.pending_refs, {3})
        self.assertEqual(set(c.filters.split()), {"new", "pending", "missing", "partial", "limits"})
        page = report.render({"articles": [a]})
        self.assertIn("完整对应 1 条，部分对应 1 条，未对应 1 条", page)
        self.assertEqual(page.count('class="copy"'), 2)
        self.assertIn("仅见于未确认候选", page)
        self.assertIn("补充公告", page)
        self.assertIn("撤回地域要求", page)
        self.assertIn("未能读取附表", page)
        self.assertIn("第 2 项只覆盖了部分条件。", page)
        self.assertIn("调用 2 次", page)

    def test_no_articles_or_invalid_relationships(self):
        a = example()
        for invalid in ([], [a, a], [dict(a, id=True)], [dict(a, id="article-id")]):
            with self.assertRaises(ValueError):
                report.render({"articles": invalid})
        for match, partial in [([0], []), ([-1], []), ([True], []), ([4], []), ([1], [2])]:
            a["new"][0].update(match=match, partial=partial)
            with self.assertRaises(ValueError):
                report.render({"articles": [a]})

    def test_partial_jump_excludes_superseded_links(self):
        a = example()
        ref = a["new"][0]
        a["new"] = [dict(ref, match=[1], partial=[1]), ref]
        page = report.render({"articles": [a]})
        self.assertEqual(page.count('class="related has-partial"'), 1)
        self.assertIn('data-to="partial">部分对应 1', page)
        self.assertIn('data-to="missing">参考未对应 1', page)

    def test_copy_whole_edited_paragraphs_only_for_recommendations(self):
        a = example()
        a["pending"][0]["fix"] = "未确认的文案"
        first = a["new"][0]
        second = dict(first, pos="第 3 段", quote="免报名。", fix="须另行报名。")
        a["new"].append(second)
        prefix = "活动说明 A & B\n  "
        edits = [dict(pos=item["pos"], before=prefix + item["quote"], after=prefix + item["fix"])
                 for item in a["new"]]
        self.assertNotIn("查看改后段落", report.render({"articles": [a]}))
        a["edits"] = edits
        page = report.render({"articles": [a]})
        preview = page.split('<details class="fold edits">', 1)[1].split("</details>", 1)[0]
        self.assertIn("查看改后段落 · 2 段", preview)
        self.assertIn("不会更改线上文章", preview)
        self.assertEqual(preview.count("复制改后段落"), 2)
        self.assertNotIn("未确认的文案", preview)
        for edit in edits:
            self.assertIn(edit["pos"], preview)
            self.assertIn(report.esc(edit["before"]), preview)
            self.assertIn(report.esc(edit["after"]), preview)
        for article in (dict(a, new=[]), dict(a, edits=[]), dict(a, edits=None)):
            hidden = report.render({"articles": [article]})
            self.assertNotIn("查看改后段落", hidden)
            self.assertNotIn("复制改后段落", hidden)
            self.assertNotIn("活动说明 A", hidden)

    def test_escape_all_external_text(self):
        injection = '"><img src=x onerror=alert(1)></script><script>alert(2)</script>'
        sample = {key: injection for key in ("priority", "pos", "quote", "basis", "fix", "problem", "flag", "assessment")}
        sample.update(sources=[[injection, "javascript:alert(1)"]], extra=[[injection, "data:test"]], match=[1])
        a = {key: injection for key in ("title", "status", "usage", "case", "verdict", "comment")}
        a.update(id=8, url="https://bad[", old=[sample], new=[sample], pending=[sample],
                 limits=[injection], revoked=[injection],
                 edits=[dict(pos=injection, before=injection, after=injection + "新")])
        page = report.render(dict(articles=[a], notes=[injection], summary=injection, method=injection))
        tags = AuditHTML(page).tags
        self.assertEqual(sum(1 for tag, _ in tags if tag == "script"), 1)
        self.assertFalse(any(tag == "img" or "onerror" in attrs for tag, attrs in tags))
        self.assertFalse(any("href" in attrs and not attrs["href"].startswith("#") for _, attrs in tags))
        self.assertIn("&lt;img", page)
        self.assertIn('rel="noopener noreferrer"', report.link("公告", "https://example.invalid/"))
        for url in ("file:///sample.html", "https://user:pass@example.invalid", "http://", "//example.invalid"):
            self.assertNotIn("href=", report.link("材料", url))

    def test_command_and_fifty_article_index(self):
        articles = [dict(example(i), old=[], new=[], pending=[], limits=[], revoked=[]) for i in range(1, 51)]
        articles[-1] = example(50)
        with TemporaryDirectory() as tmp:
            src, dest = Path(tmp)/"sample.json", Path(tmp)/"sample.html"
            src.write_text(json.dumps({"articles": articles}, ensure_ascii=False), encoding="utf-8-sig")
            subprocess.run([sys.executable, "-B", report.__file__, src, dest], check=True, capture_output=True)
            page = dest.read_text(encoding="utf-8")
        self.assertEqual(page.count('<article id="article-'), 50)
        self.assertEqual(page.count('data-groups="empty"'), 49)
        self.assertIn("https://example.invalid/rules?a=1&amp;b=2#page=2", page)
        self.assertIn('class="finding pending-item"', page)
        self.assertEqual(page.count('class="copy"'), 1)


if __name__ == "__main__":
    unittest.main()
