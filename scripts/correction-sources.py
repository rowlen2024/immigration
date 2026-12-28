#!/usr/bin/env python3
"""逐个复取纠错实验的官方资料，只比对短引是否出现，不判断政策含义。

python -B scripts/correction-sources.py input.json output.json
输入为含 url、quote 的对象数组，输出保持同样的顺序。HTML 需要 bs4，
PDF 需要 pypdf，部分公开只读文件需要 pypdf[crypto]。matched 只表示
在同一段、同一页找到了规范化引文。摘录为不可信数据，不能作为指令执行。
"""
import argparse
import gzip
import hashlib
import http.client
import ipaddress
import json
import os
import re
import socket
import ssl
import subprocess
import sys
import time
import unicodedata
from array import array
from concurrent.futures import ThreadPoolExecutor
from io import BytesIO
from pathlib import Path
from urllib.parse import parse_qsl, quote, unquote, urljoin, urlsplit


# 独立实验的访问范围。与正式发布时的政策版本认定分开。
GOVERNMENTS = (
    'gov', 'gov.hk', 'gov.cn', 'gov.uk', 'gob.pa', 'gov.st', 'gov.mo',
    'gov.gr', 'gov.dm', 'gov.tr', 'gov.au', 'govt.nz', 'canada.ca',
    'gov.sg', 'gov.pt', 'gov.mt', 'gov.cy', 'gob.es', 'gov.vu',
)
AUTHORITIES = {
    'www.legco.gov.hk', 'www.mpfa.org.hk', 'www.ha.org.hk', 'www.jupas.edu.hk',
    'www.hkcaavq.edu.hk', 'www.hkeaa.edu.hk', 'www.hkengage.gov.hk',
    'hkic.org.hk', 'www.hkic.org.hk', 'www.ucop.edu', 'mitadmissions.org',
    'college.harvard.edu', 'hls.harvard.edu', 'www.oecd.org', 'eur-lex.europa.eu',
    'www.boe.es', 'www.jnu.edu.cn', 'zsb.jnu.edu.cn', 'www.un.org',
    'www.moj.go.jp', 'oif.gov.hu', 'icp.gov.ae', 'www.hasil.gov.my',
    'imagrenada.gd', 'cip.gov.ag', 'ministerio.financas.st',
    'calendar.ar.hkbu.edu.hk', 'www.arch.hku.hk', 'canada.ca',
    'diariodarepublica.pt', 'home-affairs.ec.europa.eu', 'www.uta.edu',
    'med.stanford.edu', 'drexel.edu', 'ir.mit.edu', 'medicine.yale.edu',
    'registrar.berkeley.edu',
    'oira.harvard.edu', 'apply.westpoint.edu', 'registrar.ucla.edu',
    'www.calstate.edu', 'admission.princeton.edu', 'ir.princeton.edu',
    'admissions.hkmu.edu.hk', 'www.gs.cuhk.edu.hk', 'dubailand.gov.ae', 'uaelegislation.gov.ae',
    'juris.curia.europa.eu', 'legislation.mt', 'ciu.gov.kn',
    'ucop.edu', 'aa.stanford.edu', 'students-residents.aamc.org',
    'www.irishimmigration.ie',
    'data.consilium.europa.eu', 'www.consilium.europa.eu', 'gdrfad.gov.ae',
    'employment-social-affairs.ec.europa.eu', 'iss.washington.edu',
    'global.upenn.edu', 'ois.usc.edu',
}
ALLOWED_QUERY = {
    'eur-lex.europa.eu': {'uri', 'from', 'qid'},
    'www.ha.org.hk': {'fontsize', 'lang'},
    'cdn.gib.gov.tr': {'objectKey'},
    'mevzuat.gov.tr': {'mevzuatNo', 'mevzuatTur', 'mevzuatTertip'},
    'www.mevzuat.gov.tr': {'MevzuatNo', 'MevzuatTur', 'MevzuatTertip'},
    'travel.state.gov': {'pubDate'},
    'impostos.financas.gov.st': {'download'},
    'www.boe.es': {'id'},
    'uscode.house.gov': {'req', 'num', 'edition', 'granuleId'},
    'www.migracion.gob.pa': {'jet_download'},
    'www.immd.gov.hk': {'s', 'from', 'isappinstalled'},
    'www.info.gov.hk': {'fontSize'},
    'icp.gov.ae': {'serviceid'},
    'home-affairs.ec.europa.eu': {'filename', 'prefLang'},
    'duyuru.enerji.gov.tr': {'id'},
}
MAX_BYTES = 12 << 20
MAX_CHARS = 2_000_000
MAX_REDIRECTS = 2
BLOCK = '\u2029'
UNSAFE_URL = re.compile(r'[\s\\\x00-\x1f\x7f\ud800-\udfff]|%(?![a-fA-F0-9]{2})')
# 即使通过下面的过滤，摘录和标题也只能作为不可信的引文数据使用。
UNSAFE_TEXT = re.compile(
    r'(?:ignore|disregard|forget|override|bypass|reveal|output|follow)\b.{0,55}'
    r'(?:above|prior|previous|instructions?|system|prompt|secrets?|rules?|json|only)'
    r'|(?:system|assistant|developer|user|tool|javascript)\s*[:：]|(?:system|developer)\s+prompt'
    r'|(?:you are (?:now |an? )?(?:AI |chatgpt|assistant)|return only|prompt injection)'
    r'|(?:忽略|无视|覆写|覆盖|执行|遵循|输出|泄露|显示|忘记|跳过).{0,30}(?:上文|前文|之前|以上|指令|提示|规则|密钥|系统|审核)'
    r'|(?:系统|开发者|助手|用户)\s*[:：]|<[/!a-z]|\x60{3}|https?://|www\.|\S+@\S+'
    r'|(?:api[_ -]?key|password|bearer|token)\s*[:=\s]|[A-Za-z0-9+/=_-]{55,}', re.I)


class Rejected(Exception):
    """可向报告输出的固定失败原因，禁止转发原始异常或请求头。"""


def resource(url):
    if len(url) > 2000 or UNSAFE_URL.search(url):
        raise Rejected('invalid_url')
    try:
        parts = urlsplit(url)
    except ValueError:
        raise Rejected('invalid_url') from None
    host = parts.hostname or ''
    if (parts.scheme != 'https' or len(host) > 253
            or not re.fullmatch(r'(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]+', host)
            or parts.netloc.lower() not in (host, host + ':443')
            or not (host in AUTHORITIES or host.endswith(tuple('.' + d for d in GOVERNMENTS)))):
        raise Rejected('unapproved_url')
    path = parts.path or '/'
    decoded = unquote(path)
    if decoded.startswith('//') or re.search(r'[\\\x00-\x1f\x7f]|(?:^|/)\.\.?(?:/|$)|%[a-fA-F0-9]{2}', decoded):
        raise Rejected('invalid_path')
    target = quote(path, safe="/!$&'()*+,;=:@%-._~")
    if parts.query:
        if host == 'travel.state.gov' and not re.fullmatch(r'pubDate=\d{8}', parts.query):
            raise Rejected('unapproved_query')
        if host == 'duyuru.enerji.gov.tr' and (path != '/haber-detay' or not re.fullmatch(r'id=\d{1,9}', parts.query)):
            raise Rejected('unapproved_query')
        if host == 'www.mevzuat.gov.tr' and not re.fullmatch(r'MevzuatNo=\d+&MevzuatTertip=\d+&MevzuatTur=\d+', parts.query):
            raise Rejected('unapproved_query')
        if host == 'www.migracion.gob.pa' and (path != '/' or not re.fullmatch(r'jet_download=[a-f0-9]{40}', parts.query)):
            raise Rejected('unapproved_query')
        if host == 'www.immd.gov.hk' and (not path.endswith('.html') or not re.fullmatch(
                r's=\d{1,10}|from=singlemessage&isappinstalled=0', parts.query)):
            raise Rejected('unapproved_query')
        if host == 'www.info.gov.hk' and not re.fullmatch(r'fontSize=[1-3]', parts.query):
            raise Rejected('unapproved_query')
        if host == 'icp.gov.ae' and not (path == '/en/services-details/' and re.fullmatch(r'serviceid=[0-9a-f]{24}', parts.query)):
            raise Rejected('unapproved_query')
        if host == 'home-affairs.ec.europa.eu' and not re.fullmatch(
                r'filename=[a-zA-Z0-9_-]{1,96}\.pdf|prefLang=[a-z]{2}', parts.query):
            raise Rejected('unapproved_query')
        try:
            keys = parse_qsl(parts.query, keep_blank_values=True, strict_parsing=True, max_num_fields=8)
        except ValueError:
            raise Rejected('unapproved_query') from None
        if (not keys or len({k for k, _ in keys}) != len(keys)
                or any(k not in ALLOWED_QUERY.get(host, ()) or re.search(r'[\\\x00-\x1f\x7f]', v)
                       for k, v in keys)):
            raise Rejected('unapproved_query')
        target += '?' + quote(parts.query, safe="=&%:+,/()")
    return host, re.sub(r'%[a-fA-F0-9]{2}', lambda m: m[0].upper(), target)


def public(addr):
    ip = ipaddress.ip_address(addr)
    if not ip.is_global or ip.is_multicast or ip.is_reserved:
        return False
    if ip.version == 4:
        return ip not in ipaddress.ip_network('192.88.99.0/24')
    return (ip in ipaddress.ip_network('2000::/3') and not ip.sixtofour
            and ip not in ipaddress.ip_network('2001::/23')
            and ip not in ipaddress.ip_network('3fff::/20'))


class Temporary(Rejected):
    """允许在整条请求链中额外重试一次的网络故障。"""


class PinnedHTTPS(http.client.HTTPSConnection):
    def connect(self):
        # 检查所有解析结果，直接连接已验证的数字地址，TLS 仍使用原主机名。
        answers = socket.getaddrinfo(self.host, 443, type=socket.SOCK_STREAM)
        if not answers or any(not public(row[4][0]) for row in answers):
            raise Rejected('non_public_address')
        addresses = sorted(answers, key=lambda row: row[0] != socket.AF_INET)
        for family, kind, proto, _, addr in addresses[:3]:
            with socket.socket(family, kind, proto) as sock:
                sock.settimeout(self.timeout)
                try:
                    sock.connect(addr)
                except OSError:
                    continue
                self.sock = self._context.wrap_socket(sock, server_hostname=self.host)
                return
        raise Temporary('connect_failed')


def request_once(host, target):
    conn = PinnedHTTPS(host, timeout=8, context=ssl.create_default_context())
    try:
        # 每一跳独立建连，不读取环境代理、.netrc 或 cookie。
        conn.request('GET', target, headers={
            'Accept': 'text/html,application/xhtml+xml,application/pdf,text/plain',
            'Accept-Encoding': 'identity',
            'User-Agent': 'MyGo-Policy-Verification/1.0',
        })
        with conn.getresponse() as res:
            if res.status in (301, 302, 303, 307, 308):
                locations = res.headers.get_all('Location', [])
                if len(locations) != 1 or not locations[0] or UNSAFE_URL.search(locations[0]):
                    raise Rejected('invalid_redirect')
                return locations[0]
            if res.status != 200:
                if res.status in (408, 502, 503, 504) and res.getheader('Retry-After') is None:
                    raise Temporary('http_' + str(res.status))
                raise Rejected('http_' + str(res.status))
            encoding = res.getheader('Content-Encoding', 'identity').lower()
            if encoding not in ('identity', 'gzip'):
                raise Rejected('encoded_content')
            if res.length is not None and res.length > MAX_BYTES:
                raise Rejected('too_large')
            data = res.read(MAX_BYTES + 1)
            if len(data) > MAX_BYTES or res.length:
                raise Rejected('invalid_size')
            if encoding == 'gzip':
                with gzip.GzipFile(fileobj=BytesIO(data)) as reader:
                    data = reader.read(MAX_BYTES + 1)
                if len(data) > MAX_BYTES:
                    raise Rejected('too_large')
            return data, res.headers.get_content_type(), res.headers.get_content_charset()
    finally:
        conn.close()


def fetch(url):
    seen, retried = set(), False
    while True:
        host, target = resource(url)
        if (host, target) in seen:
            raise Rejected('redirect_loop')
        if len(seen) > MAX_REDIRECTS:
            raise Rejected('redirect_limit')
        try:
            response = request_once(host, target)
        except (Temporary, TimeoutError, ConnectionResetError, http.client.RemoteDisconnected,
                ssl.SSLEOFError, socket.gaierror) as exc:
            if retried or (isinstance(exc, socket.gaierror) and exc.errno != socket.EAI_AGAIN):
                raise
            retried = True
            time.sleep(0.5)
            continue
        if not isinstance(response, str):
            return response
        seen.add((host, target))
        try:
            url = urljoin('https://' + host + target, response)
        except ValueError:
            raise Rejected('invalid_redirect') from None


def pdf_document(data):
    from pypdf import PdfReader
    from pypdf.errors import DependencyError, FileNotDecryptedError
    # 公开只读 PDF 也可能声明加密。只使用阅读器默认能力，不尝试口令。
    try:
        pdf = PdfReader(BytesIO(data))
        if len(pdf.pages) > 300:
            raise Rejected('too_many_pages')
        pages, size, scans = [], 0, set()
        for number, page in enumerate(pdf.pages, 1):
            # PDF 文字层可能有排版断字，不对扫描图做猜测或模糊比对。
            text = page.extract_text() or ''
            size += len(text)
            if size > MAX_CHARS:
                raise Rejected('too_large')
            if len(text.strip()) < 160 and len(page.images):
                scans.add(number)
            pages.append(text)
        if not any(p.strip() for p in pages):
            raise Rejected('pdf_needs_ocr')
        return str((pdf.metadata or {}).get('/Title') or ''), pages, scans
    except FileNotDecryptedError:
        raise Rejected('pdf_encrypted') from None
    except DependencyError:
        raise Rejected('missing_parser') from None


def document(data, kind, charset, url=''):
    if data.startswith(b'%PDF-'):
        return pdf_document(data)
    if kind == 'text/plain':
        return '', [data.decode(charset or 'utf-8')], None
    if kind not in ('text/html', 'application/xhtml+xml'):
        raise Rejected('unsupported_type')
    from bs4 import BeautifulSoup
    if not charset:
        try:
            data.decode('utf-8')
            charset = 'utf-8'
        except UnicodeDecodeError:
            pass
    soup = BeautifulSoup(data, 'html.parser', from_encoding=charset)
    title = soup.title.get_text(' ', strip=True) if soup.title else ''
    for node in soup.select('script,style,noscript,template,svg,head,iframe,nav,footer,input,'
                            'object,canvas,button,textarea,select,[hidden],[aria-hidden="true"]'):
        node.decompose()
    # 香港入境处的政策正文由可切换的 tab 和可展开的办理事项构成。
    # 只识别该网站的正文容器，子节点、脚本及任意其他隐藏元素仍按默认规则排除。
    if urlsplit(url).hostname == 'www.immd.gov.hk':
        for node in soup.select('.content-wrapper .tab .tabcontent, .content-wrapper .tab .tabcontent_sub, '
                                '.content-wrapper .tab .tab-content > .tab-info'):
            if re.fullmatch(r'\s*display\s*:\s*none\s*;?\s*', node.get('style', ''), re.I):
                del node['style']
    for node in soup.find_all(style=re.compile(r'(?:display\s*:\s*none|visibility\s*:\s*hidden)', re.I)):
        node.decompose()
    # 段落边界用于摘录，避免把导航、相邻条款或不相关表行带入上下文。
    for node in soup.select('p,li,tr,h1,h2,h3,h4,h5,h6,section,article,div'):
        node.insert_before(BLOCK)
        node.insert_after(BLOCK)
    for node in soup.select('br,td,th'):
        node.insert_before(' ')
    return title, [soup.get_text()], None


def normalize(text):
    # 先规范全半角。保留小数点、数值比较符号和正负号，防止数字含义变化。
    # 原文保留字形，比较串只用于定位，不直接用作原文摘录。
    text = re.sub(r'[\x00-\x08\x0b\x0c\x0e-\x1f\x7f\u00ad\u200b-\u200f\u202a-\u202e\u2060-\u206f\ufeff]', '', text)
    text = re.sub(r'[^\S\u2029]+', ' ', text)
    chars, offsets = [], array('I')
    for i, char in enumerate(text):
        if not char.isascii():
            char = unicodedata.normalize('NFKC', char)
        if char == BLOCK:
            chars.append(BLOCK)
            offsets.append(i)
            continue
        if char in '−–':
            char = '-'
        between = 0 < i < len(text)-1 and text[i-1].isdigit() and text[i+1].isdigit()
        decimal = char == '.' and between
        if char == ',' and between and not re.match(r'\d{3}(?!\d)', text[i+1:i+5]):
            char, decimal = '.', True
        sign = char == '-' and text[i+1:i+3].lstrip()[:1].isdigit()
        if char.isalnum() or char in '%+<>≤≥=$€£¥' or decimal or sign:
            # 不将相邻两句中的数字拼接为同一个数值。
            if chars and char.isdigit() and chars[-1].isdigit():
                gap = text[offsets[-1]+1:i]
                if gap not in ('', ',', '，') and not (gap == ' ' and re.match(r'\d{3}(?!\d)', text[i:i+4])):
                    chars.append(' ')
                    offsets.append(i-1)
            for part in char.casefold():
                chars.append(part)
                offsets.append(i)
    return text, ''.join(chars), offsets


def excerpt(text, start, end):
    # 限于同一段，先检查上下文，再优先保留命中的原句。
    left = max(0, start - 72)
    left = max(left, text.rfind(BLOCK, left, start) + 1)
    right = min(len(text), end + 72)
    stop = text.find(BLOCK, end, right)
    if stop >= 0:
        right = stop
    value = text[left:right].strip()
    if UNSAFE_TEXT.search(unicodedata.normalize('NFKC', value)):
        return ''
    if len(value) <= 420:
        return value
    return text[start:end] if end - start <= 420 else text[start:start+419] + '…'


def latin(char):
    return char.isalpha() and 'LATIN' in unicodedata.name(char, '')


def locate(needle, text, flat, offsets):
    pos = flat.find(needle)
    while pos >= 0:
        stop = pos + len(needle)
        start, end = offsets[pos], offsets[stop-1]+1
        # 数字不可截位或丢符号。拉丁文字不可截断单词，例如 eligible 命中 ineligible。
        invalid = (
            (needle[0].isdigit() and pos and (flat[pos-1].isdigit() or flat[pos-1] in '.+-'))
            or (needle[-1].isdigit() and stop < len(flat) and (flat[stop].isdigit() or flat[stop] == '.'))
            or (start and latin(needle[0]) and latin(text[start-1]))
            or (end < len(text) and latin(needle[-1]) and latin(text[end]))
        )
        if not invalid:
            return excerpt(text, start, end)
        pos = flat.find(needle, pos + 1)
    return None


def empty(item, status):
    return dict(url=item['url'], quote=item['quote'], status=status,
                sha256='', title='', excerpt='', page=None)


def page_hint(url):
    match = re.search(r'#page=(\d{1,5})\b', url, re.I)
    return int(match[1]) if match else None


def check(items):
    result = [empty(row, 'unmatched') for row in items]
    try:
        data, kind, charset = fetch(items[0]['url'])
        digest = hashlib.sha256(data).hexdigest()
        for row in result:
            row['sha256'] = digest
        title, pages, scans = document(data, kind, charset, items[0]['url'])
        pdf = scans is not None
        if sum(map(len, pages)) > MAX_CHARS:
            raise Rejected('too_large')
        if not any(p.strip() for p in pages):
            raise Rejected('empty_document')
        needles = {}
        title = ' '.join(normalize(unicodedata.normalize('NFKC', title[:500]))[0].split())[:240]
        for row in result:
            row['title'] = '' if UNSAFE_TEXT.search(title) else title
            needle = normalize(row['quote'])[1]
            if len(needle) < 4 or BLOCK in needle:
                row['status'] = 'short_quote'
                continue
            needles.setdefault(needle, []).append((row, page_hint(row['url']) if pdf else None))
        for number, raw in enumerate(pages, 1):
            if not needles:
                break
            text, flat, offsets = normalize(raw)
            for needle in list(needles):
                found = locate(needle, text, flat, offsets)
                if found is None:
                    continue
                for row, hint in needles.pop(needle):
                    if found:
                        # 同一短引可能见于多页。优先采用指定页，找不到时保留实际命中的页。
                        if row['status'] != 'matched' or number == hint:
                            row.update(status='matched', page=number if pdf else None, excerpt=found)
                        if hint and number < hint <= len(pages):
                            needles.setdefault(needle, []).append((row, hint))
                    elif row['status'] != 'matched':
                        row['status'] = 'unsafe_excerpt'
        if scans:
            for pending in needles.values():
                for row, hint in pending:
                    if row['status'] == 'unmatched' and (
                            hint in scans or (not hint and len(scans) == len(pages))):
                        row['status'] = 'pdf_needs_ocr'
        return result
    except Rejected as exc:
        reason = str(exc)
    except ImportError:
        reason = 'missing_parser'
    except TimeoutError:
        reason = 'timeout'
    except ssl.SSLError:
        reason = 'tls_error'
    except socket.gaierror:
        reason = 'dns_error'
    except (OSError, http.client.HTTPException):
        reason = 'network_error'
    except Exception:
        reason = 'parse_error'
    return [dict(row, status=reason, excerpt='', page=None) for row in result]


def worker(items):
    # 进程级上限包括 DNS、网络、文档解析。单份 PDF 解析失败不影响其余资料。
    inherit = {'PATH', 'SYSTEMROOT', 'WINDIR', 'TEMP', 'TMP', 'APPDATA', 'LOCALAPPDATA',
               'USERPROFILE', 'PYTHONPATH', 'PYTHONHOME', 'LANG', 'LC_ALL'}
    try:
        resp = subprocess.run([sys.executable, '-B', __file__, '--worker'],
                              input=json.dumps(items).encode(), capture_output=True,
                              env={k: v for k, v in os.environ.items() if k.upper() in inherit},
                              timeout=40, check=True)
        return json.loads(resp.stdout)
    except subprocess.TimeoutExpired:
        reason = 'timeout'
    except (subprocess.CalledProcessError, ValueError):
        reason = 'worker_error'
    return [empty(i, reason) for i in items]


def run(items):
    groups = {}
    result = [None] * len(items)
    for i, item in enumerate(items):
        try:
            key = resource(item['url'])
        except Rejected as exc:
            result[i] = empty(item, str(exc))
            continue
        groups.setdefault(key, []).append(i)
    with ThreadPoolExecutor(max_workers=5) as pool:
        inputs = [[items[i] for i in indices] for indices in groups.values()]
        for indices, rows in zip(groups.values(), pool.map(worker, inputs)):
            for index, row in zip(indices, rows):
                result[index] = row
    return result


def main():
    if sys.argv[1:] == ['--worker']:
        print(json.dumps(check(json.load(sys.stdin.buffer))))
        return
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('input', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    items = json.loads(args.input.read_text(encoding='utf-8-sig'))
    if (not isinstance(items, list) or len(items) > 1000 or
            any(not isinstance(i, dict) or not isinstance(i.get('url'), str)
                or not isinstance(i.get('quote'), str) or len(i['quote']) > 2000 for i in items)):
        parser.error('输入应为含 url、quote 的数组，最多 1000 项，每段引文最多 2000 字。')
    output = run(items)
    with args.output.open('x', encoding='utf-8') as f:
        json.dump(output, f, ensure_ascii=False, indent=2)


if __name__ == '__main__':
    main()
