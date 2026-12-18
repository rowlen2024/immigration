#!/usr/bin/env python3
"""发布后只读核对 HTTPS 首页响应头、站点地图及其数据源。"""

import argparse
import json
import sys
from collections import Counter
from urllib.parse import unquote, urlsplit
from urllib.request import urlopen
from xml.etree import ElementTree


HEADERS = (
    "Strict-Transport-Security", "X-Content-Type-Options", "X-Frame-Options",
    "Referrer-Policy", "Permissions-Policy", "X-DNS-Prefetch-Control",
)


def read(url):
    with urlopen(url, timeout=15) as response:
        if response.status != 200 or response.geturl() != url:
            raise ValueError(f"{url} 应直接返回 200，实际为 {response.status} {response.geturl()}")
        return response.headers, response.read()


def check(site):
    headers, _ = read(site + "/")
    errors = []
    for name in HEADERS:
        values = headers.get_all(name, [])
        if len(values) != 1 or not values[0].strip():
            errors.append(f"{name} 应有一个非空值，实际收到 {len(values)} 个")

    _, xml = read(site + "/sitemap.xml")
    _, data = read(site + "/sitemap-urls")
    root = ElementTree.fromstring(xml)
    if root.tag != "{http://www.sitemaps.org/schemas/sitemap/0.9}urlset":
        raise ValueError("未找到 sitemap urlset")

    # JSON 中的中文路径在 XML 里可能已做 URL 编码。只读取 url 的直接子节点 loc。
    expected = {unquote(item["loc"]) for item in json.loads(data)}
    paths = Counter()
    for entry in root.findall("{*}url"):
        loc = (entry.findtext("{*}loc") or "").strip()
        url = urlsplit(loc)
        if f"{url.scheme}://{url.netloc}" != site or url.query or url.fragment:
            errors.append(f"非本站规范 URL {loc}")
        paths[unquote(url.path or "/")] += 1

    if "/" not in paths:
        errors.append("缺少首页")
    for path, count in paths.items():
        if count > 1:
            errors.append(f"重复 {count} 次 {path}")
        if path.lstrip("/").split("/", 1)[0] in {"admin", "preview", "api", "sitemap-urls"}:
            errors.append(f"收录了非页面地址 {path}")
    for label, diff in [("缺少", expected - paths.keys()), ("多出", paths.keys() - expected)]:
        if diff:
            errors.append(f"XML {label} {len(diff)} 条，包括 {sorted(diff)[:5]}")

    print(f"站点地图共 {sum(paths.values())} 条，数据源有 {len(expected)} 个不同地址")
    if errors:
        raise ValueError("\n".join(errors[:15]))
    print("首页安全头和站点地图核对通过")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", help="官网 HTTPS 根地址")
    site = parser.parse_args().site.rstrip("/")
    try:
        url = urlsplit(site)
        if url.scheme != "https" or not url.hostname or url.username is not None or url.path or url.query or url.fragment:
            parser.error("请指定无路径、参数及凭据的 HTTPS 站点根地址")
        check(site)
    except (OSError, ValueError, TypeError, KeyError, ElementTree.ParseError) as exc:
        sys.exit(f"SEO 验收失败\n{exc}")
