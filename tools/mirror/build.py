# -*- coding: utf-8 -*-
"""通过 127.0.0.1:7897 代理渲染 jianyetextiles.com 并生成站点镜像模板与本地静态资源。

用法：python tools/mirror/build.py [--only /,/about-us-3] [--proxy http://127.0.0.1:7897]
"""
from __future__ import annotations

import argparse
import hashlib
import html as html_lib
import json
import re
import shutil
import sys
import urllib.parse
from pathlib import Path

import requests
from lxml import etree, html
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]
RUNTIME_DIR = ROOT / "bin"
SITE_DIR = RUNTIME_DIR / "data" / "sites" / "jianyetextiles"
SOURCE_STATIC = SITE_DIR / "static" / "source"
MIRROR_TEMPLATES = SITE_DIR / "templates" / "mirror"
CONTENT_DIR = SITE_DIR / "content"

BASE = "https://jianyetextiles.com"
ORIGIN_HOSTS = {"jianyetextiles.com", "www.jianyetextiles.com"}
FONT_HOSTS = {"fonts.googleapis.com", "fonts.gstatic.com"}
EXTRA_ASSET_HOSTS = {"secure.gravatar.com"}
ASSET_HOSTS = ORIGIN_HOSTS | FONT_HOSTS | EXTRA_ASSET_HOSTS
EDGE = r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

EXCLUDE_EXACT = {
    "/cart", "/checkout", "/my-account", "/compare", "/shop", "/portfolio",
    "/wishlist", "/contact-us-4", "/sample", "/sample-request",
}
EXCLUDE_PREFIXES = (
    "/portfolio/", "/cart/", "/checkout/", "/my-account/", "/wishlist/", "/compare/",
    "/cms_block_cat/", "/project-cat/", "/product-tag/", "/post_tag/",
    "/wp-", "/feed", "/comments/feed",
)
EXTRA_ROUTES = {
    "/author/jianyetextiles",
    "/product-category/textured-essential-knit-fabrics/page/2",
}

ASSET_EXTS = {
    ".css", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".avif", ".bmp",
    ".woff", ".woff2", ".ttf", ".otf", ".eot", ".mp4", ".webm", ".mp3", ".json", ".js",
}
CONTENT_TYPE_EXT = {
    "text/css": ".css", "image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif",
    "image/webp": ".webp", "image/svg+xml": ".svg", "image/x-icon": ".ico", "image/vnd.microsoft.icon": ".ico",
    "image/avif": ".avif", "font/woff": ".woff", "font/woff2": ".woff2", "font/ttf": ".ttf",
    "font/otf": ".otf", "application/font-woff": ".woff", "application/vnd.ms-fontobject": ".eot",
    "video/mp4": ".mp4", "video/webm": ".webm", "audio/mpeg": ".mp3",
}
SKIP_TAGS = {"script", "style", "noscript", "template", "svg", "head"}
CSS_URL_RE = re.compile(r"url\(\s*([\"']?)([^\"')]+)\1\s*\)", re.I)
CSS_IMPORT_RE = re.compile(r"@import\s+([\"'])([^\"']+)\1", re.I)
CSS_SOURCE_MAP_RE = re.compile(r"/\*#\s*sourceMappingURL=[^*]*\*/", re.I)
CSS_SOURCE_URL_RE = re.compile(r"/\*[#@]\s*sourceURL=[^*]*\*/", re.I)


def log(message: str) -> None:
    print(message, flush=True)


def normalize_route_path(raw: str) -> str:
    parsed = urllib.parse.urlparse(html_lib.unescape(raw.strip()))
    path = parsed.path or "/"
    if not path.startswith("/"):
        path = "/" + path
    path = re.sub(r"/{2,}", "/", path)
    if len(path) > 1:
        path = path.rstrip("/")
    return path or "/"


def is_excluded_route(route: str) -> bool:
    if route in EXCLUDE_EXACT:
        return True
    return any(route.startswith(prefix) for prefix in EXCLUDE_PREFIXES)


def route_slug(route: str) -> str:
    if route == "/":
        return "home"
    slug = re.sub(r"[^a-z0-9]+", "-", route.strip("/").lower()).strip("-")
    if len(slug) > 80:
        slug = slug[:68] + "-" + hashlib.sha1(route.encode("utf-8")).hexdigest()[:8]
    return slug or "page"


class AssetStore:
    def __init__(self, session: requests.Session):
        self.session = session
        self.memo: dict[str, str] = {}
        self.failed: list[str] = []
        self.external_hosts: set[str] = set()
        self.total_bytes = 0

    def canonical(self, raw: str, base: str) -> str:
        value = html_lib.unescape((raw or "").strip())
        if not value:
            return ""
        if value.startswith("//"):
            value = "https:" + value
        return urllib.parse.urljoin(base or (BASE + "/"), value)

    def ensure(self, raw: str, base: str) -> str:
        if not raw:
            return raw
        candidate = raw.strip()
        lowered = candidate.lower()
        if lowered.startswith(("data:", "#", "mailto:", "tel:", "javascript:", "blob:", "about:")):
            return raw
        url = self.canonical(candidate, base)
        parsed = urllib.parse.urlparse(url)
        if parsed.scheme not in ("http", "https"):
            return raw
        host = (parsed.hostname or "").lower()
        if not host or not (host in ASSET_HOSTS or host.endswith(".jianyetextiles.com") or host.endswith(".gstatic.com") or host.endswith(".gravatar.com")):
            self.external_hosts.add(host or "unknown")
            return url
        url = urllib.parse.urlunparse(parsed._replace(fragment=""))
        if url in self.memo:
            return self.memo[url]
        data, content_type = self.fetch(url)
        if data is None:
            self.failed.append(url)
            return "data:,"
        path = urllib.parse.urlparse(url).path
        ext = Path(urllib.parse.unquote(path)).suffix.lower()
        if ext not in ASSET_EXTS:
            ext = CONTENT_TYPE_EXT.get(content_type.split(";")[0].strip().lower(), ".bin")
        is_css = ext == ".css" or content_type.split(";")[0].strip().lower() == "text/css"
        digest = hashlib.sha1(url.encode("utf-8")).hexdigest()[:16]
        rel = f"static/source/{digest[:2]}/{digest}{ext}"
        local_url = "/" + rel
        # 先写入 memo，避免 CSS 自引用造成递归。
        self.memo[url] = local_url
        target = SITE_DIR / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        if is_css:
            text = data.decode("utf-8", errors="replace")
            text = self.rewrite_css(text, url)
            encoded = text.encode("utf-8")
            target.write_bytes(encoded)
            self.total_bytes += len(encoded)
        else:
            target.write_bytes(data)
            self.total_bytes += len(data)
        return local_url

    def fetch(self, url: str):
        cached = CAPTURED.get(url)
        if cached is not None:
            data, content_type = cached
            return data, content_type
        try:
            response = self.session.get(url, timeout=40)
            if response.status_code != 200:
                return None, ""
            return response.content, response.headers.get("content-type", "")
        except Exception:
            return None, ""

    def rewrite_css(self, text: str, css_url: str) -> str:
        text = CSS_SOURCE_MAP_RE.sub("", text)
        text = CSS_SOURCE_URL_RE.sub("", text)

        def replace_import(match):
            quote, ref = match.group(1), match.group(2).strip()
            local = self.ensure(ref, css_url)
            return f"@import {quote}{local}{quote}"

        text = CSS_IMPORT_RE.sub(replace_import, text)

        def replace_url(match):
            quote, ref = match.group(1), match.group(2).strip()
            local = self.ensure(ref, css_url)
            return f"url({quote}{local}{quote})"

        return CSS_URL_RE.sub(replace_url, text)

    def rewrite_html_style(self, text: str, page_url: str) -> str:
        if not text:
            return text
        text = CSS_SOURCE_URL_RE.sub("", text)
        if "url(" not in text.lower():
            return text
        return self.rewrite_css(text, page_url)


CAPTURED: dict[str, tuple[bytes, str]] = {}


def collect_sitemap_routes(session: requests.Session) -> list[str]:
    def fetch_locs(url: str) -> list[str]:
        response = session.get(url, timeout=40)
        response.raise_for_status()
        return re.findall(r"<loc>\s*(.*?)\s*</loc>", response.text)

    index_locs = fetch_locs(BASE + "/wp-sitemap.xml")
    routes: list[str] = []
    for loc in index_locs:
        if loc.endswith("wp-sitemap-users-1.xml"):
            continue
        for item in fetch_locs(html_lib.unescape(loc)):
            route = normalize_route_path(item)
            if is_excluded_route(route):
                continue
            if route not in routes:
                routes.append(route)
    for route in sorted(EXTRA_ROUTES):
        if not is_excluded_route(route) and route not in routes:
            routes.append(route)
    return routes


def launch_context(playwright, proxy: str):
    browser = playwright.chromium.launch(
        headless=True,
        executable_path=EDGE,
        proxy={"server": proxy},
        args=["--disable-blink-features=AutomationControlled", "--no-sandbox"],
    )
    context = browser.new_context(
        viewport={"width": 1440, "height": 900},
        user_agent=UA,
        locale="en-US",
        ignore_https_errors=True,
    )
    return browser, context


def render_page(context, route: str) -> str:
    url = BASE + route if route != "/" else BASE + "/"
    page = context.new_page()

    def on_response(response):
        try:
            if response.status != 200:
                return
            resource_type = response.request.resource_type
            headers = response.headers or {}
            content_type = headers.get("content-type", "")
            path = urllib.parse.urlparse(response.url).path.lower()
            ext = Path(path).suffix
            if resource_type in ("stylesheet", "image", "font", "media") or ext in ASSET_EXTS or "css" in content_type or "image/" in content_type or "font" in content_type:
                body = response.body()
                for key in {response.url, response.request.url}:
                    CAPTURED.setdefault(key, (body, content_type))
        except Exception:
            return

    page.on("response", on_response)
    page.goto(url, wait_until="domcontentloaded", timeout=90000)
    try:
        page.wait_for_load_state("networkidle", timeout=12000)
    except Exception:
        pass
    page.evaluate("""async () => {
        const step = Math.max(400, window.innerHeight * 0.8);
        let y = 0;
        const limit = Math.min(document.body.scrollHeight, 40000);
        while (y < limit) {
            window.scrollTo(0, y);
            y += step;
            await new Promise(r => setTimeout(r, 90));
        }
        window.scrollTo(0, document.body.scrollHeight);
        await new Promise(r => setTimeout(r, 500));
        window.scrollTo(0, 0);
        await new Promise(r => setTimeout(r, 300));
    }""")
    try:
        page.wait_for_load_state("networkidle", timeout=6000)
    except Exception:
        pass
    content = page.content()
    page.close()
    return content


def clean_swipers(doc):
    for wrapper in doc.xpath('//*[contains(concat(" ", normalize-space(@class), " "), " swiper-wrapper ")]'):
        container = wrapper.getparent()
        if container is None:
            continue
        settings_el = container
        settings_raw = ""
        while settings_el is not None and not settings_raw:
            settings_raw = settings_el.get("data-settings") or ""
            settings_el = settings_el.getparent()
        settings = {}
        if settings_raw:
            try:
                settings = json.loads(settings_raw)
            except Exception:
                settings = {}
        slides = [child for child in wrapper if isinstance(child.tag, str) and "swiper-slide" in (child.get("class") or "").split()]
        for slide in slides:
            if "swiper-slide-duplicate" in (slide.get("class") or "").split():
                wrapper.remove(slide)
        kept = [child for child in wrapper if isinstance(child.tag, str) and "swiper-slide" in (child.get("class") or "").split()]
        for slide in kept:
            style = slide.get("style")
            if style:
                cleaned = re.sub(r"(width|margin-right|margin-left|transform)\s*:[^;]+;?", "", style).strip()
                if cleaned:
                    slide.set("style", cleaned)
                else:
                    slide.attrib.pop("style", None)
            slide.attrib.pop("aria-hidden", None)
            slide.attrib.pop("inert", None)
        wrapper.attrib.pop("style", None)

        def slides_value(key, fallback):
            value = settings.get(key)
            try:
                number = int(float(value))
                return max(1, number)
            except Exception:
                return fallback

        desktop = slides_value("slides_to_show", slides_value("slides_per_view", len(kept) or 1))
        tablet = slides_value("slides_to_show_tablet", slides_value("slides_per_view_tablet", min(desktop, 3)))
        mobile = slides_value("slides_to_show_mobile", slides_value("slides_per_view_mobile", 1))
        gap = 0
        spacing = settings.get("image_spacing_custom")
        if isinstance(spacing, dict):
            try:
                gap = int(float(spacing.get("size") or 0))
            except Exception:
                gap = 0
        elif isinstance(spacing, (int, float)):
            gap = int(spacing)
        container.set("data-mirror-carousel", "1")
        container.set("data-carousel-settings", json.dumps({
            "desktop": desktop, "tablet": tablet, "mobile": mobile, "gap": gap,
        }, separators=(",", ":")))
        classes = [c for c in (container.get("class") or "").split() if c not in {"swiper-initialized", "swiper-horizontal", "swiper-pointer-events", "swiper-vertical"}]
        container.set("class", " ".join(classes))


def rewrite_srcset(store: AssetStore, value: str, base: str) -> str:
    parts = []
    for item in value.split(","):
        bits = item.strip().split()
        if not bits:
            continue
        bits[0] = store.ensure(bits[0], base)
        parts.append(" ".join(bits))
    return ", ".join(parts)


def transform_document(store: AssetStore, raw_html: str, route: str, slug: str) -> tuple[str, list[dict], list[dict], dict]:
    page_url = BASE + (route if route != "/" else "/")
    parser = html.HTMLParser(remove_comments=True, encoding="utf-8")
    doc = html.document_fromstring(raw_html.encode("utf-8"), parser=parser)
    head = doc.find("head")
    body = doc.find("body")

    # 删除源站脚本、noscript 与 Chaty 注入物，后续由受控镜像脚本接管交互。
    for el in doc.xpath("//script | //noscript"):
        el.drop_tree()
    for el in doc.xpath('//*[starts-with(@id,"chaty") or starts-with(@class,"chaty") or contains(@class," chaty-")]'):
        el.drop_tree()
    for style in doc.xpath('//style[contains(@class,"gtranslate_css") or contains(@id,"chaty")]'):
        style.drop_tree()
    for link in doc.xpath("//link[@href]"):
        rel = (link.get("rel") or "").lower()
        href = link.get("href") or ""
        if any(token in href for token in ("/plugins/chaty-pro/", "/plugins/gtranslate/")):
            link.drop_tree()
            continue
        if "stylesheet" in rel:
            link.set("href", store.ensure(href, page_url))
            continue
        if "icon" in rel:
            link.set("href", store.ensure(href, page_url))
            continue
        link.drop_tree()
    for meta in doc.xpath('//meta[@http-equiv] | //meta[@property="og:url"]'):
        meta.drop_tree()

    # 计数器直接写最终值，避免快照处于动画中间态。
    for el in doc.xpath('//*[contains(concat(" ", normalize-space(@class), " "), " counter-value ") and @data-final]'):
        el.text = el.get("data-final")
        el.set("data-state", "finished")

    clean_swipers(doc)

    # 替换 GTranslate 为受控语言切换占位符。
    for wrapper in doc.xpath('//*[contains(concat(" ", normalize-space(@class), " "), " gtranslate_wrapper ")]'):
        for child in list(wrapper):
            wrapper.remove(child)
        wrapper.text = "@@CMS:locale-switcher@@"

    # 移除所有内联事件处理器。
    for el in doc.xpath("//*"):
        for attr in list(el.attrib):
            if attr.lower().startswith("on"):
                del el.attrib[attr]

    # 重写 HTML 上的资源属性。
    src_attrs = ("src", "data-src", "data-lazy-src", "data-original", "data-bg", "data-bg-image", "data-background", "data-large_image", "data-thumb", "data-src-large", "poster")
    for el in doc.xpath("//*"):
        for attr in src_attrs:
            value = el.get(attr)
            if not value:
                continue
            local = store.ensure(value, page_url)
            el.set(attr, local)
            if attr in ("data-src", "data-lazy-src", "data-original"):
                current = el.get("src") or ""
                if el.tag == "img" and (not current or current.startswith("data:")):
                    el.set("src", local)
            if attr in ("data-bg", "data-bg-image", "data-background") and local.startswith("/static/"):
                style = el.get("style") or ""
                if "background" not in style:
                    prefix = style.rstrip(";") + ";" if style.strip() else ""
                    el.set("style", prefix + f"background-image:url('{local}')")
        for attr in ("srcset", "data-srcset", "data-lazy-srcset"):
            value = el.get(attr)
            if value:
                el.set(attr, rewrite_srcset(store, value, page_url))
        if el.get("href") is not None:
            href = el.get("href") or ""
            el.set("href", store.ensure(href, page_url) if False else html_lib.unescape(href))

    # 内联样式里的 url() 与 @import。
    for style in doc.xpath("//style"):
        if style.text:
            style.text = store.rewrite_html_style(style.text, page_url)
    for el in doc.xpath("//*[@style]"):
        style = el.get("style") or ""
        if style:
            el.set("style", store.rewrite_html_style(style, page_url))

    # 表单仅作展示，不提交到源站。
    for form in doc.xpath("//form"):
        form.set("action", "#")
        form.set("method", "get")

    # 内部链接改为站内路由。
    for anchor in doc.xpath("//a[@href]"):
        href = (anchor.get("href") or "").strip()
        if not href:
            continue
        lowered = href.lower()
        if lowered.startswith(("mailto:", "tel:", "javascript:")):
            if lowered.startswith("javascript:"):
                anchor.set("href", "#")
            continue
        if href.startswith("#"):
            continue
        absolute = store.canonical(href, page_url)
        parsed = urllib.parse.urlparse(absolute)
        host = (parsed.hostname or "").lower()
        if host in ORIGIN_HOSTS or host == "":
            path = normalize_route_path(parsed.path)
            if path == "/product":
                path = "/production-center"
            page_one = re.match(r"^(/product-category/[^/]+)/page/1$", path)
            if page_one:
                path = page_one.group(1)
            if path.startswith("/wp-content/") or path.startswith("/wp-includes/"):
                anchor.set("href", store.ensure(absolute, page_url))
            else:
                suffix = ""
                if parsed.query:
                    suffix += "?" + parsed.query
                if parsed.fragment:
                    suffix += "#" + parsed.fragment
                anchor.set("href", (path if path != "/" else "/") + suffix)
        else:
            anchor.set("href", absolute)

    # 页面标题与描述也交给 CMS 管理。
    title_el = doc.find(".//title")
    title_text = ""
    if title_el is not None:
        title_text = re.sub(r"\s+", " ", title_el.text or "").strip()
        title_el.text = "@@CMS:title@@"
    description_el = doc.xpath('//meta[translate(@name,"DESCRIPTION","description")="description"]')
    description_text = ""
    if description_el:
        description_text = (description_el[0].get("content") or "").strip()
        description_el[0].set("content", "@@CMS:description@@")
    elif head is not None:
        meta = etree.SubElement(head, "meta")
        meta.set("name", "description")
        meta.set("content", "@@CMS:description@@")

    # 抽取正文文本块并写入占位标记。
    page_blocks: list[dict] = []
    global_blocks: list[dict] = []
    page_seen: dict[str, dict] = {}
    global_seen: dict[str, dict] = {}
    marker_re = re.compile(r"^@@CMS:[^@]+@@$")

    def register_block(raw_text: str, parent, in_global: bool) -> str:
        normalized = re.sub(r"\s+", " ", raw_text).strip()
        if not normalized or not any(ch.isalnum() for ch in normalized) or marker_re.match(normalized):
            return raw_text
        if in_global:
            seen = global_seen
            bucket = global_blocks
            prefix = "g"
        else:
            seen = page_seen
            bucket = page_blocks
            prefix = f"p:{slug}"
        existing = seen.get(normalized)
        if existing is not None:
            key = existing["key"]
        else:
            digest = hashlib.sha1(normalized.encode("utf-8")).hexdigest()[:10]
            key = f"{prefix}:{digest}"
            tag_name = (parent.tag if parent is not None and isinstance(parent.tag, str) else "span").lower()
            label = f"{tag_name.upper()} · {normalized[:70]}"
            block = {
                "key": key,
                "label": label,
                "original": normalized,
                "value": normalized,
                "translations": {"zh-CN": normalized},
            }
            seen[normalized] = block
            bucket.append(block)
        match = re.match(r"^(\s*)(.*?)(\s*)$", raw_text, re.S)
        leading, _, trailing = match.groups()
        return leading + "@@CMS:" + key + "@@" + trailing

    def is_global_parent(node) -> bool:
        current = node
        while current is not None:
            if isinstance(current.tag, str) and current.tag.lower() in ("header", "footer"):
                return True
            current = current.getparent()
        return False

    def is_skipped_parent(node) -> bool:
        current = node
        while current is not None:
            if isinstance(current.tag, str):
                if current.tag.lower() in SKIP_TAGS:
                    return True
                classes = (current.get("class") or "").split()
                if "screen-reader-text" in classes or "gtranslate_wrapper" in classes:
                    return True
            current = current.getparent()
        return False

    if body is not None:
        nodes = list(body.iter())
        for node in nodes:
            if not isinstance(node.tag, str):
                continue
            if node.text and node.text.strip():
                if not is_skipped_parent(node):
                    node.text = register_block(node.text, node, is_global_parent(node))
            if node.tail and node.tail.strip():
                parent = node.getparent()
                if parent is not None and not is_skipped_parent(parent):
                    node.tail = register_block(node.tail, parent, is_global_parent(parent))

    # 统一 HTML lang，运行时会根据当前语言替换。
    html_el = doc.find("html")
    if html_el is not None:
        html_el.set("lang", "en-US")

    # 注入受控的镜像样式与交互脚本（源站脚本已全部移除）。
    if head is not None:
        # 源站未声明 favicon，显式给空图标，避免浏览器默认请求 /favicon.ico 造成 404。
        if not doc.xpath('//link[contains(concat(" ", normalize-space(@rel), " "), " icon ")]'):
            icon_link = etree.SubElement(head, "link")
            icon_link.set("rel", "icon")
            icon_link.set("href", "data:,")
        style_link = etree.SubElement(head, "link")
        style_link.set("rel", "stylesheet")
        style_link.set("href", "/static/css/mirror.css")
        script_el = etree.SubElement(head, "script")
        script_el.set("src", "/static/js/mirror.js")
        script_el.set("defer", "defer")

    output = html.tostring(doc, encoding="unicode", method="html", doctype="<!DOCTYPE html>")
    meta = {
        "title": title_text or slug,
        "description": description_text,
        "source_url": page_url,
    }
    return output, page_blocks, global_blocks, meta


def merge_site(site_path: Path, global_blocks: list[dict]) -> None:
    site = json.loads(site_path.read_text(encoding="utf-8"))
    site["mirror_blocks"] = global_blocks
    site_path.write_text(json.dumps(site, ensure_ascii=False, indent=2), encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--proxy", default="http://127.0.0.1:7897")
    parser.add_argument("--only", default="", help="逗号分隔的仅生成路由，用于调试")
    parser.add_argument("--skip-sitemap", action="store_true")
    args = parser.parse_args()

    SITE_DIR.mkdir(parents=True, exist_ok=True)
    session = requests.Session()
    session.proxies = {"http": args.proxy, "https": args.proxy}
    session.headers.update({"User-Agent": UA, "Accept": "*/*", "Accept-Language": "en-US,en;q=0.9"})

    routes = collect_sitemap_routes(session)
    if args.only:
        wanted = [normalize_route_path(item.strip()) for item in args.only.split(",") if item.strip()]
        routes = [route for route in routes if route in wanted] or wanted
    log(f"routes: {len(routes)}")

    store = AssetStore(session)
    if not args.only:
        if SOURCE_STATIC.exists():
            shutil.rmtree(SOURCE_STATIC)
        if MIRROR_TEMPLATES.exists():
            shutil.rmtree(MIRROR_TEMPLATES)
    SOURCE_STATIC.mkdir(parents=True, exist_ok=True)
    MIRROR_TEMPLATES.mkdir(parents=True, exist_ok=True)

    pages_path = CONTENT_DIR / "pages.json"
    manifest_path = SITE_DIR / "runtime-manifest.json"
    site_path = CONTENT_DIR / "site.json"
    existing_pages = {}
    if pages_path.exists():
        try:
            for item in json.loads(pages_path.read_text(encoding="utf-8")):
                existing_pages[normalize_route_path(item.get("route", "/"))] = item
        except Exception:
            existing_pages = {}
    manifest = json.loads(manifest_path.read_text(encoding="utf-8")) if manifest_path.exists() else {}
    # 全量重建时丢弃旧模板映射，避免已排除路由残留造成运行时加载失败。
    mirror_templates = dict(manifest.get("mirror_templates") or {}) if args.only else {}
    existing_site = json.loads(site_path.read_text(encoding="utf-8")) if site_path.exists() else {}
    global_blocks_map: dict[str, dict] = {b["key"]: b for b in existing_site.get("mirror_blocks") or []}

    pages: list[dict] = []
    with sync_playwright() as playwright:
        browser, context = launch_context(playwright, args.proxy)
        try:
            for index, route in enumerate(routes, 1):
                slug = route_slug(route)
                log(f"[{index}/{len(routes)}] {route}")
                try:
                    raw_html = render_page(context, route)
                except Exception as exc:
                    log(f"  render failed: {exc}")
                    old = existing_pages.get(route)
                    if old is not None:
                        pages.append(old)
                    continue
                output, page_blocks, global_blocks, meta = transform_document(store, raw_html, route, slug)
                (MIRROR_TEMPLATES / f"{slug}.html").write_text(output, encoding="utf-8")
                for block in global_blocks:
                    previous_global = global_blocks_map.get(block["key"])
                    if previous_global:
                        block["value"] = previous_global.get("value", block["value"])
                        if isinstance(previous_global.get("translations"), dict):
                            block["translations"] = previous_global["translations"]
                    global_blocks_map[block["key"]] = block
                # 合并旧页面中已编辑的文本值，避免重复采集覆盖 CMS 内容。
                old_page = existing_pages.get(route)
                if old_page and isinstance(old_page.get("mirror"), dict):
                    old_blocks = {b.get("key"): b for b in old_page["mirror"].get("text_blocks", []) if isinstance(b, dict)}
                    for block in page_blocks:
                        previous = old_blocks.get(block["key"])
                        if previous:
                            block["value"] = previous.get("value", block["value"])
                            if isinstance(previous.get("translations"), dict):
                                block["translations"] = previous["translations"]
                template_name = f"mirror-{slug}"
                mirror_templates[template_name] = f"templates/mirror/{slug}.html"
                page_doc = {
                    "schema_version": "1",
                    "route": route,
                    "template": template_name,
                    "title": meta["title"],
                    "description": meta["description"],
                    "translations": {
                        "zh-CN": {"title": meta["title"], "description": meta["description"]},
                    },
                    "source_url": meta["source_url"],
                    "sections": [],
                    "mirror": {"template": template_name, "text_blocks": page_blocks},
                }
                old = existing_pages.get(route)
                if old and old.get("template") == template_name:
                    if isinstance(old.get("translations"), dict) and isinstance(old["translations"].get("zh-CN"), dict):
                        page_doc["translations"]["zh-CN"] = old["translations"]["zh-CN"]
                    if isinstance(old.get("translations"), dict) and isinstance(old["translations"].get("en-US"), dict):
                        page_doc["translations"]["en-US"] = old["translations"]["en-US"]
                pages.append(page_doc)
        finally:
            context.close()
            browser.close()

    # 合并全局文本块（保留已编辑值）。
    old_global_texts = {b["key"]: b for b in global_blocks_map.values()}
    merged_global = []
    for key, block in sorted(old_global_texts.items()):
        merged_global.append(block)

    if args.only:
        # 调试模式只写回受影响页面与模板清单。
        by_route = {normalize_route_path(item.get("route", "/")): item for item in (json.loads(pages_path.read_text(encoding="utf-8")) if pages_path.exists() else [])}
        for page in pages:
            by_route[page["route"]] = page
        pages = [by_route[route] for route in sorted(by_route, key=lambda r: (r != "/", r))]
    else:
        merge_site(site_path, merged_global)

    content = json.dumps(pages, ensure_ascii=False, indent=2)
    pages_path.write_text(content, encoding="utf-8")
    manifest["mirror_templates"] = mirror_templates
    manifest["routes"] = [{"path": page["route"], "template": page["template"], "title": page["title"]} for page in pages]
    manifest["templates"] = {}
    manifest["partials"] = []
    manifest["content_files"] = {
        "site": "content/site.json",
        "pages": "content/pages.json",
        "assets": "content/assets.json",
    }
    manifest["generated_at"] = __import__("datetime").datetime.now(__import__("datetime").timezone.utc).isoformat().replace("+00:00", "Z")

    # 静态资源清单（带内容摘要），便于验收时检查完整度。
    assets = []
    for path in sorted((SITE_DIR / "static").rglob("*")):
        if path.is_file():
            assets.append({
                "path": "/" + path.relative_to(SITE_DIR).as_posix(),
                "size": path.stat().st_size,
            })
    manifest["static_files"] = [item["path"].lstrip("/") for item in assets]
    manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf-8")
    (CONTENT_DIR / "assets.json").write_text(json.dumps(assets, ensure_ascii=False, indent=2), encoding="utf-8")

    log(f"pages: {len(pages)} assets: {len(assets)} bytes: {store.total_bytes}")
    log(f"external hosts left as-is: {sorted(store.external_hosts)}")
    log(f"failed assets: {len(store.failed)}")
    for item in store.failed[:20]:
        log("  FAIL " + item)
    return 0


if __name__ == "__main__":
    sys.exit(main())
