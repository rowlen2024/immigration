#!/usr/bin/env python3
"""发布后只读核对 HTTPS 首页响应头、已发布记录、站点地图及页面状态。"""

import argparse
import json
import re
import sys
from datetime import datetime, timezone
from html.parser import HTMLParser
from http.client import HTTPException
from pathlib import Path
from tempfile import NamedTemporaryFile
from urllib.error import HTTPError
from urllib.parse import quote, unquote, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
from xml.etree import ElementTree


HEADERS = (
    "Strict-Transport-Security", "X-Content-Type-Options", "X-Frame-Options",
    "Referrer-Policy", "Permissions-Policy", "X-DNS-Prefetch-Control",
)
STATIC = ("/", "/projects", "/cases", "/faq", "/about", "/contact", "/compare")
PREFIX = {
    "categories": "/projects/category/", "projects": "/projects/",
    "pages": "/pages/", "cases": "/case/",
}
LABEL = {"static": "静态入口", "projects": "项目", "pages": "内容页", "cases": "案例", "categories": "类目"}
NS = "{http://www.sitemaps.org/schemas/sitemap/0.9}"
ERRORS = (OSError, HTTPException, ValueError, TypeError, KeyError, ElementTree.ParseError)


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


opener = build_opener(NoRedirect)


def read(url):
    request = Request(url, headers={"Cache-Control": "no-cache"})
    try:
        with opener.open(request, timeout=15) as response:
            if response.status != 200:
                raise ValueError(f"HTTP {response.status}")
            return response.headers, response.read()
    except HTTPError as exc:
        exc.close()
        raise ValueError(f"HTTP {exc.code}") from exc


class IndexHTML(HTMLParser):
    """核对首页和抽样页面的收录标记，三类详情另查首屏标题和正文。"""

    def __init__(self, kind):
        super().__init__()
        self.kind = kind
        self.canonicals = []
        self.in_title = False
        self.has_title = False
        self.has_body = False
        self.body_depth = 0

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "link" and "canonical" in (attrs.get("rel") or "").lower().split():
            self.canonicals.append(attrs.get("href"))
        if tag == "meta" and (attrs.get("name") or "").lower() in ("robots", "baiduspider", "googlebot", "bingbot"):
            self.check_robots(attrs.get("content") or "")
        if tag == "h1":
            self.in_title = True
        if self.kind == "projects":
            # 项目概览可以只含结构化信息，介绍文字非必填。
            if tag == "section" and attrs.get("id") == "overview":
                self.has_body = True
        elif tag == "div":
            marker = "page-content" if self.kind == "pages" else "case-content"
            if self.body_depth or marker in (attrs.get("class") or "").split():
                self.body_depth += 1
        elif self.body_depth and tag in ("img", "video", "iframe", "source") and attrs.get("src"):
            self.has_body = True

    def handle_endtag(self, tag):
        if tag == "h1":
            self.in_title = False
        if tag == "div" and self.body_depth:
            self.body_depth -= 1

    def handle_data(self, data):
        if data.strip():
            self.has_title |= self.in_title
            self.has_body |= self.body_depth > 0

    @staticmethod
    def check_robots(value):
        """同时检查通用指令、爬虫专用指令和响应头。"""
        if re.search(r"\b(noindex|none)\b", value, re.I):
            raise ValueError("页面标记了 noindex")

    def check(self, site, path, headers, body):
        """仅允许与请求地址一致的唯一绝对规范地址。"""
        for value in headers.get_all("X-Robots-Tag", []):
            self.check_robots(value)
        self.feed(body.decode("utf-8"))
        self.close()
        if len(self.canonicals) != 1:
            raise ValueError("canonical 缺失或重复")
        try:
            actual = canonical_path(self.canonicals[0], site)
        except ValueError as exc:
            raise ValueError("canonical 非本站规范地址") from exc
        if actual != path:
            raise ValueError("canonical 与页面地址不一致")
        if self.kind in ("projects", "pages", "cases") and (not self.has_title or not self.has_body):
            raise ValueError("详情页缺少标题或正文")


def canonical_path(loc, site=""):
    if not isinstance(loc, str) or not loc.startswith(site + "/"):
        raise ValueError(f"非本站规范 URL {loc}")
    raw = loc[len(site):]
    path = unquote(raw, errors="strict")
    if (re.search(r"[?#\\\x00-\x1f\x7f]|//|(?:^|/)\.{1,2}(?:/|$)", path)
            or re.search(r"%(?:2[fF]|(?![0-9A-Fa-f]{2}))", raw)
            or (path != "/" and path.endswith("/"))):
        raise ValueError(f"非本站规范 URL {loc}")
    return path


def lastmod(value):
    if value is None:
        return None
    # 数据源保留后端的小数秒，只有 Nuxt 输出的最终 XML 截至整秒。
    fraction = re.search(r"\.(\d{1,9})(?=Z$|[+-]\d\d:\d\d$)", value)
    stamp = value if not fraction else value[:fraction.start()] + value[fraction.end():]
    date = datetime.fromisoformat(stamp.replace("Z", "+00:00"))
    if date.tzinfo is None:
        raise ValueError(f"lastmod 缺少时区 {value}")
    return date.astimezone(timezone.utc), fraction[1].rstrip("0") if fraction else ""


def add(table, path, date, source, errors):
    if path in table:
        errors.append(f"{source} 重复地址 {path}")
    try:
        table[path] = lastmod(date)
    except (TypeError, ValueError, OverflowError):
        errors.append(f"{source} {path} 的 lastmod 无效 {date!r}")
        table[path] = None


def published(site, errors):
    groups = {"static": dict.fromkeys(STATIC)}
    for route, keys in [("sitemap-resources", ("projects", "pages", "cases")),
                        ("project-categories", ("categories",))]:
        path = "/api/v1/" + route
        try:
            body = json.loads(read(site + path)[1])
            if body["code"] != 200:
                raise ValueError(f"业务状态码 {body['code']}")
            data = body["data"]
        except ERRORS as exc:
            errors.append(f"{path}（{'、'.join(LABEL[k] for k in keys)}）失败 {exc}")
            continue
        for kind in keys:
            try:
                rows = data[kind] if route == "sitemap-resources" else data
                if not isinstance(rows, list):
                    raise ValueError("应返回数组")
            except ERRORS as exc:
                errors.append(f"{path} {LABEL[kind]}失败 {exc}")
                continue
            groups[kind] = {}
            for i, row in enumerate(rows, 1):
                try:
                    if not isinstance(row, dict) or not isinstance(row.get("slug"), str) or not row["slug"].strip():
                        raise ValueError("无效 slug")
                    loc = canonical_path(PREFIX[kind] + row["slug"])
                except ValueError as exc:
                    errors.append(f"{path} {LABEL[kind]}第 {i} 条 {exc}")
                    continue
                # 旧内容页跳转至静态 /about，仅从预期集合排除。实际地图误收时必须报警。
                if loc == "/pages/about":
                    continue
                date = row.get("updated_at") or row.get("created_at")
                add(groups[kind], loc, date, "已发布" + LABEL[kind], errors)
    return groups


def sitemap(site, source, errors):
    groups = {kind: {} for kind in LABEL}
    route = "/sitemap.xml" if source == "XML" else "/sitemap-urls"
    try:
        content = read(site + route)[1]
        if source == "XML":
            root = ElementTree.fromstring(content)
            if root.tag != NS + "urlset":
                raise ValueError("未找到 sitemap urlset")
            rows = []
            for i, entry in enumerate(root.findall(NS + "url"), 1):
                if len(entry.findall(NS + "loc")) != 1:
                    errors.append(f"XML 第 {i} 条应有一个 loc")
                    continue
                rows.append({"loc": entry.findtext(NS + "loc"), "lastmod": entry.findtext(NS + "lastmod")})
        else:
            rows = json.loads(content)
            if not isinstance(rows, list):
                raise ValueError("应返回数组")
    except ERRORS as exc:
        errors.append(f"{route} 失败 {exc}")
        return {}
    for i, row in enumerate(rows, 1):
        try:
            path = canonical_path(row["loc"], site if source == "XML" else "")
        except (ValueError, TypeError, KeyError) as exc:
            errors.append(f"{source} 第 {i} 条地址无效 {exc}")
            continue
        kind = "static" if path in STATIC else next((k for k, p in PREFIX.items() if path.startswith(p)), None)
        if not kind:
            errors.append(f"{source} 收录了非页面地址 {path}")
            continue
        # 静态页的自动生成时间不代表内容发生变更。
        date = None if kind == "static" else row.get("lastmod")
        add(groups[kind], path, date, source + " " + LABEL[kind], errors)
    return groups


def update_baseline(file, site, counts, drop_percent):
    if file.exists():
        previous = json.loads(file.read_text(encoding="utf-8"))
        if previous["site"] != site:
            raise ValueError(f"基线站点不匹配 {file}")
        drops = []
        for kind, count in counts.items():
            old = previous["counts"][kind]
            if type(old) is not int or old < 0:
                raise ValueError(f"无效基线 {LABEL[kind]}")
            if old and (old - count) * 100 >= old * drop_percent:
                drops.append(f"{LABEL[kind]} 条目突降 {old} → {count}（阈值 {drop_percent}%）")
        if drops:
            raise ValueError("\n".join(drops))
    file.parent.mkdir(parents=True, exist_ok=True)
    tmp = NamedTemporaryFile("w", encoding="utf-8", dir=file.parent, delete=False)
    temp = Path(tmp.name)
    try:
        with tmp:
            json.dump({"site": site, "counts": counts}, tmp, indent=2)
        temp.replace(file)
    finally:
        temp.unlink(missing_ok=True)


def check(site, baseline=None, drop_percent=20, sample=1):
    errors = []
    try:
        headers, body = read(site + "/")
        for name in HEADERS:
            values = headers.get_all(name, [])
            if len(values) != 1 or not values[0].strip():
                errors.append(f"{name} 应有一个非空值，实际收到 {len(values)} 个")
        IndexHTML("static").check(site, "/", headers, body)
    except ERRORS as exc:
        errors.append(f"首页 {site}/ 失败 {exc}")

    expected = published(site, errors)
    sources = {source: sitemap(site, source, errors) for source in ("JSON", "XML")}
    totals = {"已发布": expected, **sources}
    for kind, label in LABEL.items():
        summary = "，".join(f"{name} {len(data[kind]) if kind in data else '失败'}" for name, data in totals.items())
        if kind not in expected:
            print(label, summary)
            continue
        records = expected[kind]
        for name, groups in sources.items():
            if kind not in groups:
                continue
            actual = groups[kind]
            stale = set()
            for path in records.keys() & actual.keys():
                wanted, found = records[path], actual[path]
                if wanted and (not found or wanted[0] != found[0] or (name == "JSON" and wanted != found)):
                    stale.add(path)
            for reason, diff in [("缺少", records.keys() - actual.keys()), ("多出", actual.keys() - records.keys()),
                                 ("lastmod 不一致", stale)]:
                if diff:
                    errors.append(f"{label} {name} {reason} {len(diff)} 条，包括 {sorted(diff)[:5]}")
        # 只访问公开记录内的本站路径，不跟随重定向，也不请求 XML 中的意外地址。
        paths = [p for p in records if p != "/"][:sample]
        passed = 0
        for path in paths:
            try:
                headers, body = read(site + quote(path, safe="/:@!$&'()*+,;=-._~"))
                IndexHTML(kind).check(site, path, headers, body)
                passed += 1
            except ERRORS as exc:
                errors.append(f"{label} {path} 失败 {exc}")
        print(label, summary, f"抽查通过 {passed}/{len(paths)}" if paths else "")
    if errors:
        raise ValueError("\n".join(errors[:25]))
    counts = {k: len(v) for k, v in expected.items()}
    if baseline:
        update_baseline(baseline, site, counts, drop_percent)
    print(f"首页安全头和站点地图核对通过，共 {sum(counts.values())} 条")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", help="官网 HTTPS 根地址")
    parser.add_argument("--baseline", type=Path, help="通过时保存各类数量，下次与此文件比较")
    parser.add_argument("--drop-percent", type=int, default=20, help="单类数量下降达到此百分比即失败，默认 20")
    parser.add_argument("--sample", default="1", help="每类抽查的页面数，默认 1，all 查全部，0 仅保留首页和数据检查")
    args = parser.parse_args()
    site = args.site.rstrip("/")
    if not 1 <= args.drop_percent <= 100:
        parser.error("--drop-percent 应为 1 到 100 的整数")
    if args.sample != "all" and not args.sample.isdecimal():
        parser.error("--sample 应为非负整数或 all")
    try:
        url = urlsplit(site)
        if url.scheme != "https" or not url.hostname or url.username is not None or url.path or url.query or url.fragment:
            parser.error("请指定无路径、参数及凭据的 HTTPS 站点根地址")
        check(site, args.baseline, args.drop_percent, None if args.sample == "all" else int(args.sample))
    except ERRORS as exc:
        sys.exit(f"SEO 验收失败\n{exc}")
