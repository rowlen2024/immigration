#!/usr/bin/env python3
"""站点地图离线回归，使用内存响应和临时基线。"""

import importlib
import io
import json
import unittest
from contextlib import redirect_stdout
from email.message import Message
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.parse import quote


seo = importlib.import_module("check-seo")
SITE = "https://example.org"
STAMP = "2026-12-17T10:00:00.12345+08:00"
UTC = "2026-12-17T02:00:00Z"
RESOURCES = "/api/v1/sitemap-resources"
CATEGORIES = "/api/v1/project-categories"


class MonitorTests(unittest.TestCase):
    def setUp(self):
        directory = TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.baseline = Path(directory.name) / "nested" / "counts.json"
        self.headers = Message()
        for name in seo.HEADERS:
            self.headers[name] = "value"
        self.resources = {
            "projects": [{"slug": "alpha", "updated_at": STAMP, "created_at": "2024-01-01T00:00:00Z"}],
            "pages": [{"slug": "guide/指南", "created_at": STAMP}],
            "cases": [{"slug": "case-one"}],
        }
        self.entries = [{"loc": path} for path in ["/", "/projects", "/cases", "/about", "/compare", "/contact", "/faq"]]
        self.entries += [{"loc": path, "lastmod": STAMP} for path in [
            "/projects/alpha", "/pages/guide/指南", "/projects/category/hot",
        ]]
        self.entries.append({"loc": "/case/case-one"})
        self.paths = [quote(row["loc"]) for row in self.entries]
        self.responses = {
            RESOURCES: {"code": 200, "data": self.resources},
            CATEGORIES: {"code": 200, "data": [{"slug": "hot", "updated_at": STAMP}]},
            "/sitemap-urls": self.entries,
            "/projects/alpha": '<h1>项目</h1><section id="overview">项目概览</section>',
            quote("/pages/guide/指南"): '<h1>指南</h1><div class="page-content news-content"><p>正文</p></div>',
            "/case/case-one": '<h1>案例</h1><div class="case-content"><img src="/example.webp"></div>',
            "/case/one": '<h1>案例一</h1><div class="case-content">正文</div>',
            "/case/two": '<h1>案例二</h1><div class="case-content">正文</div>',
        }
        self.calls = []
        self.canonicals = {}
        mock = patch.object(seo.opener, "open", side_effect=self.respond)
        mock.start()
        self.addCleanup(mock.stop)

    def respond(self, request, timeout):
        self.assertTrue(request.full_url.startswith(SITE + "/"))
        path = request.full_url[len(SITE):]
        self.calls.append(path)
        body = self.responses.get(path, "")
        if isinstance(body, int):
            raise HTTPError(request.full_url, body, "mock", {}, None)
        if path == "/sitemap.xml" and not body:
            items = "".join(f"<url><loc>{SITE}{p}</loc><lastmod>{UTC}</lastmod></url>" for p in self.paths)
            body = f'<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">{items}</urlset>'
        if isinstance(body, str) and path != "/sitemap.xml":
            body = self.canonicals.get(path, f'<link rel="canonical" href="{SITE}{path}">') + body
        response = io.BytesIO((body if isinstance(body, str) else json.dumps(body)).encode())
        response.status = 200
        response.headers = self.headers
        return response

    def check(self, **options):
        with redirect_stdout(io.StringIO()) as output:
            seo.check(SITE, **options)
        return output.getvalue()

    def test_default_uses_one_per_group_and_all_covers_every_entry(self):
        self.assertIn("类目 已发布 1，JSON 1，XML 1", self.check())
        self.assertIn(quote("/pages/guide/指南"), self.calls)
        self.assertEqual(len(self.calls), 10)  # 首页、四个数据源和五个抽样页面
        self.calls.clear()
        self.check(sample=None)
        self.assertCountEqual(self.calls, self.paths + [RESOURCES, CATEGORIES, "/sitemap-urls", "/sitemap.xml"])

    def test_shared_json_xml_omission_and_stale_date(self):
        del self.entries[-2]
        self.paths.remove("/projects/category/hot")
        self.resources["projects"][0]["updated_at"] = "2026-12-17T02:00:01Z"
        with self.assertRaises(ValueError) as error:
            self.check()
        for item in ("类目 JSON 缺少", "类目 XML 缺少", "项目 XML lastmod 不一致"):
            self.assertIn(item, str(error.exception))

    def test_only_xml_may_lose_fractional_seconds(self):
        entry = next(row for row in self.entries if row["loc"] == "/projects/alpha")
        entry["lastmod"] = "2026-12-17T02:00:00.123450Z"
        self.check(sample=0)
        entry["lastmod"] = "2026-12-17T02:00:00.123459Z"
        with self.assertRaisesRegex(ValueError, "项目 JSON lastmod 不一致"):
            self.check(sample=0)

    def test_duplicates_and_unpublished_entry(self):
        self.paths.extend(["/pages/guide/指南", "/projects/withdrawn"])
        self.entries.append({"loc": "/projects/alpha"})
        self.resources["cases"] *= 2
        with self.assertRaises(ValueError) as error:
            self.check(sample=None)
        for item in ("已发布案例 重复", "JSON 项目 重复", "XML 内容页 重复", "项目 XML 多出"):
            self.assertIn(item, str(error.exception))
        self.assertNotIn("/projects/withdrawn", self.calls)

    def test_independent_endpoints_page_status_and_headers(self):
        self.responses.update({CATEGORIES: 503, "/case/case-one": 302, "/projects/alpha": 404})
        self.responses[RESOURCES]["data"]["pages"] = None
        self.headers["Permissions-Policy"] = "duplicate"
        with self.assertRaises(ValueError) as error:
            self.check(baseline=self.baseline)
        for item in ("HTTP 503", "内容页失败", "案例 /case/case-one 失败 HTTP 302", "HTTP 404", "Permissions-Policy"):
            self.assertIn(item, str(error.exception))
        self.assertFalse(self.baseline.exists())

    def test_partial_category_fallback_cannot_hide_an_api_failure(self):
        self.check(sample=0, baseline=self.baseline)
        saved = self.baseline.read_bytes()
        del self.entries[-2]
        self.paths.remove("/projects/category/hot")
        self.responses[CATEGORIES] = {"code": 500, "data": []}
        with self.assertRaisesRegex(ValueError, "project-categories.*类目.*500"):
            self.check(sample=0, baseline=self.baseline)
        self.assertEqual(self.baseline.read_bytes(), saved)

    def test_about_redirect_is_not_a_canonical_page(self):
        """独立推导规范地址，若两张地图同时误收旧地址也要报警。"""
        self.resources["pages"].extend([{"slug": "about"}, {"slug": "nested/about"}])
        self.entries.append({"loc": "/pages/nested/about"})
        self.paths.append("/pages/nested/about")
        self.check(sample=0, baseline=self.baseline)
        saved = self.baseline.read_bytes()
        self.assertEqual(json.loads(saved)["counts"]["pages"], 2)
        self.entries.append({"loc": "/pages/about"})
        self.paths.append("/pages/about")
        with self.assertRaises(ValueError) as error:
            self.check(sample=0, baseline=self.baseline)
        for source in ("JSON", "XML"):
            self.assertIn("内容页 " + source + " 多出", str(error.exception))
        self.assertEqual(self.baseline.read_bytes(), saved)

    def test_detail_failures_and_empty_html_cannot_advance_baseline(self):
        self.responses.update({
            "/projects/alpha": 503,
            quote("/pages/guide/指南"): (
                '<h1>指南</h1><div class="page-content"><div>&nbsp;</div></div>'
                '<script>const cached = "上次的正文"</script><footer>联系我们</footer>'
            ),
            "/case/case-one": '<meta content="noindex, follow" name="robots">' + self.responses["/case/case-one"],
        })
        with self.assertRaises(ValueError) as error:
            self.check(baseline=self.baseline)
        for item in ("项目 /projects/alpha 失败 HTTP 503", "内容页 /pages/guide/指南 失败 详情页缺少标题或正文",
                     "案例 /case/case-one 失败 页面标记了 noindex"):
            self.assertIn(item, str(error.exception))
        self.assertFalse(self.baseline.exists())

    def test_indexability_and_canonical(self):
        """即使两张地图一致，空类目、禁止收录响应和跨站规范链接也不推进基线。"""
        self.check(sample=None, baseline=self.baseline)
        saved = self.baseline.read_bytes()
        self.responses["/projects/category/hot"] = '<meta content="noindex,follow" name="robots">'
        self.responses["/faq"] = '<meta name="Baiduspider" content="none">'
        self.canonicals["/"] = '<link rel="canonical" href="https://other.test/">'
        self.canonicals["/about"] = ""
        self.canonicals["/contact"] = f'<link rel="canonical" href="{SITE}/about">'
        with self.assertRaises(ValueError) as error:
            self.check(sample=None, baseline=self.baseline)
        for item in ("类目 /projects/category/hot 失败 页面标记了 noindex", "/faq 失败 页面标记了 noindex",
                     "首页 https://example.org/ 失败 canonical", "/about 失败 canonical 缺失", "/contact 失败 canonical 与页面地址不一致"):
            self.assertIn(item, str(error.exception))
        self.headers["X-Robots-Tag"] = "baiduspider: noindex"
        with self.assertRaisesRegex(ValueError, "首页 .*noindex"):
            self.check(sample=0, baseline=self.baseline)
        self.assertEqual(saved, self.baseline.read_bytes())

    def test_reject_bad_xml_or_noncanonical_urls(self):
        for body in ("<broken>", "<urlset/>", "<sitemapindex/>"):
            self.responses["/sitemap.xml"] = body
            with self.assertRaisesRegex(ValueError, "sitemap.xml"):
                self.check()
        for loc in ("//evil.com", "/pages/a/", "/pages/%2e./admin", "/case/a?x", "/projects/a#b", ".evil.com/"):
            with self.assertRaises(ValueError):
                seo.canonical_path(SITE + loc, SITE)

    def test_invalid_entries_do_not_hide_other_types(self):
        self.entries.extend([{"loc": "//other.org/x"}, {"loc": "/admin/login"}])
        self.entries[-4]["lastmod"] = "2026-02-31T00:00:00Z"
        self.paths.remove("/contact")
        with self.assertRaises(ValueError) as error:
            self.check(sample=0)
        for item in ("非本站规范 URL", "非页面地址 /admin/login", "类目 /projects/category/hot 的 lastmod 无效",
                     "静态入口 XML 缺少"):
            self.assertIn(item, str(error.exception))
        self.assertEqual(len(self.calls), 5)

    def test_only_healthy_snapshot_advances_baseline(self):
        self.check(baseline=self.baseline, sample=0)
        saved = self.baseline.read_bytes()
        self.responses[RESOURCES] = 502
        with self.assertRaisesRegex(ValueError, "sitemap-resources.*项目.*内容页.*案例.*502"):
            self.check(baseline=self.baseline)
        self.assertEqual(self.baseline.read_bytes(), saved)
        self.responses[RESOURCES] = {"code": 200, "data": self.resources}
        self.resources["cases"].clear()
        self.paths.remove("/case/case-one")
        self.entries.pop()
        with self.assertRaisesRegex(ValueError, "案例 条目突降"):
            self.check(baseline=self.baseline, drop_percent=100)
        self.assertEqual(self.baseline.read_bytes(), saved)
        self.resources["cases"].extend([{"slug": "one"}, {"slug": "two"}])
        self.paths.extend(["/case/one", "/case/two"])
        self.entries.extend([{"loc": "/case/one"}, {"loc": "/case/two"}])
        self.check(baseline=self.baseline)
        self.assertEqual(json.loads(self.baseline.read_bytes())["counts"]["cases"], 2)

    def test_threshold_and_cross_site_protection(self):
        seo.update_baseline(self.baseline, SITE, {"pages": 5}, 20)
        with self.assertRaisesRegex(ValueError, "站点不匹配"):
            seo.update_baseline(self.baseline, "https://other.org", {"pages": 4}, 20)
        with self.assertRaisesRegex(ValueError, "突降"):
            seo.update_baseline(self.baseline, SITE, {"pages": 4}, 20)
        seo.update_baseline(self.baseline, SITE, {"pages": 4}, 21)


if __name__ == "__main__":
    unittest.main()
