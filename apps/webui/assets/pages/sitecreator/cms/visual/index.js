const VIEWPORT_LABELS = { desktop: '桌面', tablet: '平板', mobile: '手机' };

const VIEWPORT_WIDTHS = { desktop: 1440, tablet: 768, mobile: 390 };

const state = {
  ctx: null,
  alive: false,
  project: '',
  sites: [],
  pages: [],
  pageSearch: '',
  siteData: null,
  siteDraft: null,
  siteVersion: 0,
  siteDirty: false,
  page: null,
  pageVersion: 0,
  draft: null,
  pageDirty: false,
  saving: false,
  locale: '',
  viewport: 'desktop',
  selectedKey: '',
  selectedNode: null,
  hoverKey: '',
  hoverNode: null,
  pendingMove: null,
  hoverFrame: 0,
  blockSearch: '',
  doc: null,
  textNodes: new Map(),
  frameSeq: 0,
  resizeObserver: null,
};

function esc(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (char) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[char]));
}

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function errorText(err) {
  return err && err.message ? err.message : String(err || '未知错误');
}

function isWritable() {
  return !!(state.ctx && state.ctx.perm && state.ctx.perm.can('sitecreator.cms.write'));
}

function isDirty() {
  return state.pageDirty || state.siteDirty;
}

function defaultLocale() {
  const draft = state.siteDraft || {};
  return draft.default_locale || draft.language || 'en-US';
}

function localeOptions() {
  const source = state.siteDraft && Array.isArray(state.siteDraft.locales) ? state.siteDraft.locales : [];
  const list = source.filter((item) => item && item.enabled !== false && ['en-US', 'zh-CN'].includes(item.code));
  if (list.length) return list;
  return [
    { code: 'en-US', label: 'English' },
    { code: 'zh-CN', label: '简体中文' },
  ];
}

function localeLabel(code) {
  const found = localeOptions().find((item) => item.code === code);
  return found ? (found.label || code) : code;
}

function pageByRoute(route) {
  return state.pages.find((item) => item.route === route) || null;
}

function pageBlocks() {
  return state.draft && state.draft.mirror && Array.isArray(state.draft.mirror.text_blocks)
    ? state.draft.mirror.text_blocks : [];
}

function siteBlocks() {
  return state.siteDraft && Array.isArray(state.siteDraft.mirror_blocks)
    ? state.siteDraft.mirror_blocks : [];
}

function blockEntries() {
  const entries = [];
  pageBlocks().forEach((block) => entries.push({ block, scope: 'page' }));
  siteBlocks().forEach((block) => entries.push({ block, scope: 'site' }));
  return entries;
}

function findBlock(key) {
  if (!key) return null;
  const pageIndex = pageBlocks().findIndex((block) => block.key === key);
  if (pageIndex >= 0) return { block: pageBlocks()[pageIndex], scope: 'page', index: pageIndex };
  const siteIndex = siteBlocks().findIndex((block) => block.key === key);
  if (siteIndex >= 0) return { block: siteBlocks()[siteIndex], scope: 'site', index: siteIndex };
  return null;
}

function translationOf(block, locale) {
  if (!block || !block.translations || typeof block.translations !== 'object') return '';
  const value = block.translations[locale];
  return typeof value === 'string' ? value : '';
}

function resolvedBlockValue(block) {
  if (!block) return '';
  if (state.locale && state.locale !== defaultLocale()) {
    const translated = translationOf(block, state.locale);
    if (translated.trim() !== '') return translated;
  }
  return typeof block.value === 'string' ? block.value : '';
}

function shellHTML() {
  return `
    <div class="cmsv-shell">
      <aside class="card cmsv-pages" aria-label="页面列表">
        <div class="cmsv-side-head"><strong>页面</strong><span class="muted" id="cmsv-page-count">0</span></div>
        <input id="cmsv-page-search" class="input" type="search" placeholder="搜索页面标题或路由" autocomplete="off">
        <div id="cmsv-page-list" class="cmsv-page-list"></div>
      </aside>
      <section class="cmsv-stage" aria-label="可视化预览">
        <div class="card cmsv-bar">
          <div class="cmsv-bar-main">
            <a class="btn btn-sm" id="cmsv-back" href="/sitecreator/cms">← 返回表单</a>
            <div class="cmsv-page-meta"><strong id="cmsv-page-title">加载中…</strong><code id="cmsv-page-route"></code></div>
            <span id="cmsv-dirty" class="cmsv-dirty cms-hidden">有未保存修改</span>
          </div>
          <div class="cmsv-bar-tools">
            <label class="cmsv-tool"><span>语言</span><select id="cmsv-locale" class="select cmsv-select" aria-label="预览语言"></select></label>
            <div class="cmsv-devices" role="group" aria-label="预览宽度">
              <button type="button" class="btn btn-sm" data-action="viewport" data-viewport="desktop" aria-pressed="true">桌面</button>
              <button type="button" class="btn btn-sm" data-action="viewport" data-viewport="tablet" aria-pressed="false">平板</button>
              <button type="button" class="btn btn-sm" data-action="viewport" data-viewport="mobile" aria-pressed="false">手机</button>
            </div>
            <button type="button" class="btn btn-sm" data-action="discard">放弃修改</button>
            <button type="button" class="btn btn-primary btn-sm" data-action="save">保存并发布</button>
          </div>
        </div>
        <div class="cmsv-preview" id="cmsv-preview">
          <div class="cmsv-device-stage" id="cmsv-device-stage">
            <div class="cmsv-device" id="cmsv-device" data-viewport="desktop">
              <iframe id="cmsv-frame" title="页面实时预览" sandbox="allow-same-origin"></iframe>
            </div>
            <div class="cmsv-hit-layer" id="cmsv-hit-layer" tabindex="0" aria-label="预览交互层"></div>
            <div class="cmsv-overlay cmsv-overlay-hover" id="cmsv-hover-box" aria-hidden="true"></div>
            <div class="cmsv-overlay cmsv-overlay-selected" id="cmsv-selected-box" aria-hidden="true"></div>
          </div>
          <div id="cmsv-preview-note" class="cmsv-preview-note cms-hidden"></div>
          <div class="cmsv-tip">点击预览中的文字即可编辑</div>
        </div>
      </section>
      <aside class="card cmsv-panel" aria-label="内容属性">
        <div id="cmsv-panel-body"></div>
      </aside>
    </div>`;
}

function renderPageList() {
  const host = state.ctx.el.querySelector('#cmsv-page-list');
  const counter = state.ctx.el.querySelector('#cmsv-page-count');
  if (!host) return;
  if (counter) counter.textContent = String(state.pages.length);
  const keyword = state.pageSearch.trim().toLowerCase();
  const items = state.pages.filter((page) => !keyword ||
    String(page.title || '').toLowerCase().includes(keyword) || String(page.route || '').toLowerCase().includes(keyword));
  if (!items.length) {
    host.innerHTML = '<div class="cmsv-empty">没有匹配的页面</div>';
    return;
  }
  host.innerHTML = items.map((page) => {
    const active = state.page && state.page.route === page.route;
    return `<button type="button" class="cmsv-page-item${active ? ' active' : ''}" data-action="pick-page" data-route="${esc(page.route)}">
      <span class="cmsv-page-title">${esc(page.title || '未命名页面')}</span>
      <span class="cmsv-page-route">${esc(page.route)} · v${esc(page.version)}</span>
    </button>`;
  }).join('');
}

function selectedCardHTML(selected, disabled) {
  if (!selected) {
    return '<div class="cmsv-empty">在预览中点击任意文字，或在下方列表中选择一个文本块开始编辑。</div>';
  }
  const block = selected.block;
  const isDefault = state.locale === defaultLocale();
  const isSite = selected.scope === 'site';
  const currentValue = isDefault ? (block.value || '') : translationOf(block, state.locale);
  const placeholder = isDefault ? (block.original || '') : (block.value || block.original || '');
  const fieldLabel = isDefault ? '基础文案（默认语言）' : `翻译文案（${localeLabel(state.locale)}）`;
  const fieldHint = isDefault ? '当前预览为默认语言，修改的是基础文案。' : '留空时会回退到基础文案。';
  return `<div class="cmsv-selected-card" data-cmsv-block="${esc(block.key)}">
    <div class="cmsv-selected-top">
      <span class="badge">${isSite ? '全站通用（页头/页脚）' : '当前页面'}</span>
      <button type="button" class="btn btn-sm" data-action="locate-block">在预览中定位</button>
    </div>
    <div class="cmsv-selected-name">${esc(block.label || '未命名文本块')}</div>
    <code class="cmsv-key">${esc(block.key)}</code>
    ${block.original ? `<div class="cmsv-original">原文：${esc(block.original)}</div>` : ''}
    <label class="form-field"><span>${esc(fieldLabel)}</span>
      <textarea class="input" id="cmsv-block-value" rows="4" placeholder="${esc(placeholder)}"${disabled}>${esc(currentValue)}</textarea>
    </label>
    <div class="cmsv-inline-hint">${esc(fieldHint)}${isSite ? ' 保存时会同时写入站点设置。' : ''}</div>
    <div class="cmsv-selected-actions">
      <button type="button" class="btn btn-sm" data-action="${isDefault ? 'restore-original' : 'clear-translation'}"${disabled}>${isDefault ? '恢复原文' : '清空翻译（回退基础文案）'}</button>
    </div>
  </div>`;
}

function renderBlockList() {
  const host = state.ctx.el.querySelector('#cmsv-block-list');
  if (!host) return;
  const entries = blockEntries();
  const keyword = state.blockSearch.trim().toLowerCase();
  const filtered = entries.filter(({ block }) => {
    if (!keyword) return true;
    const current = resolvedBlockValue(block);
    const translations = Object.values(block.translations || {}).join(' ');
    return [block.label, block.original, block.value, block.key, current, translations]
      .filter(Boolean).join(' ').toLowerCase().includes(keyword);
  });
  host.innerHTML = filtered.map(({ block, scope }) => {
    const active = block.key === state.selectedKey;
    const current = resolvedBlockValue(block);
    return `<button type="button" class="cmsv-block-item${active ? ' active' : ''}" data-action="select-block" data-key="${esc(block.key)}" title="${esc(block.key)}">
      <span class="cmsv-block-label"><span class="cmsv-scope">${scope === 'site' ? '全站' : '页面'}</span>${esc(block.label || block.original || block.key)}</span>
      <span class="cmsv-block-current">${esc(current)}</span>
    </button>`;
  }).join('') || '<div class="cmsv-empty">没有匹配的文案</div>';
  const count = state.ctx.el.querySelector('#cmsv-block-count');
  if (count) count.textContent = keyword ? `匹配 ${filtered.length} / ${entries.length}` : `共 ${entries.length} 条`;
}

function renderPanel() {
  const host = state.ctx.el.querySelector('#cmsv-panel-body');
  if (!host) return;
  if (!state.page || !state.draft) {
    host.innerHTML = '<div class="cmsv-empty">请选择左侧页面开始装修</div>';
    return;
  }
  const disabled = isWritable() ? '' : ' disabled';
  const selected = findBlock(state.selectedKey);
  const isMirror = !!(state.draft && state.draft.mirror);
  host.innerHTML = `
    <div class="cmsv-panel-head"><strong>内容属性</strong><span class="muted">点击预览文字即可编辑</span></div>
    ${isMirror ? '' : '<div class="cmsv-notice">当前页面不是镜像模板页面，无法在预览中直接点选文案；请返回表单使用结构化编辑。</div>'}
    <label class="form-field"><span>页面标题（SEO）</span><input class="input" id="cmsv-meta-title" value="${esc(state.draft.title || '')}"${disabled}></label>
    <label class="form-field"><span>页面摘要（SEO）</span><textarea class="input" id="cmsv-meta-desc" rows="2"${disabled}>${esc(state.draft.description || '')}</textarea></label>
    <div class="cmsv-divider"></div>
    ${selectedCardHTML(selected, disabled)}
    <div class="cmsv-divider"></div>
    <div class="cmsv-block-head"><strong>全部文案</strong><span class="muted" id="cmsv-block-count"></span></div>
    <input class="input" id="cmsv-block-search" type="search" placeholder="搜索原文、当前文案或 key" value="${esc(state.blockSearch)}" autocomplete="off">
    <div id="cmsv-block-list" class="cmsv-block-list"></div>`;
  renderBlockList();
  syncEditableFields();
}

function syncEditableFields() {
  if (!state.ctx || !state.ctx.el) return;
  const locked = !isWritable() || state.saving;
  state.ctx.el.querySelectorAll('#cmsv-meta-title, #cmsv-meta-desc, #cmsv-block-value').forEach((field) => {
    field.disabled = locked;
  });
  state.ctx.el.querySelectorAll('.cmsv-selected-actions .btn').forEach((button) => {
    button.disabled = locked;
  });
}

function renderToolbar() {
  const root = state.ctx.el;
  const title = root.querySelector('#cmsv-page-title');
  const route = root.querySelector('#cmsv-page-route');
  if (title) title.textContent = state.page ? (state.page.title || '未命名页面') : '—';
  if (route) route.textContent = state.page ? state.page.route : '';
  const back = root.querySelector('#cmsv-back');
  if (back) {
    const params = new URLSearchParams();
    if (state.project) params.set('project', state.project);
    if (state.page) params.set('route', state.page.route);
    const query = params.toString();
    back.href = '/sitecreator/cms' + (query ? '?' + query : '');
  }
  const localeSelect = root.querySelector('#cmsv-locale');
  if (localeSelect) {
    const options = localeOptions();
    localeSelect.innerHTML = options.map((item) =>
      `<option value="${esc(item.code)}"${item.code === state.locale ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`
    ).join('');
    localeSelect.disabled = options.length <= 1;
  }
  const device = root.querySelector('#cmsv-device');
  if (device) device.dataset.viewport = state.viewport;
  root.querySelectorAll('[data-action="viewport"]').forEach((button) => {
    const active = button.dataset.viewport === state.viewport;
    button.setAttribute('aria-pressed', active ? 'true' : 'false');
    button.title = VIEWPORT_LABELS[button.dataset.viewport] || '';
  });
  updateDirtyUI();
}

function renderAll() {
  renderPageList();
  renderToolbar();
  renderPanel();
}

function updateDirtyUI() {
  const root = state.ctx && state.ctx.el;
  if (!root) return;
  const dirty = isDirty();
  const badge = root.querySelector('#cmsv-dirty');
  if (badge) badge.classList.toggle('cms-hidden', !dirty);
  const save = root.querySelector('[data-action="save"]');
  if (save) {
    save.disabled = !isWritable() || state.saving || !dirty;
    save.textContent = state.saving ? '保存中…' : '保存并发布';
  }
  const discard = root.querySelector('[data-action="discard"]');
  if (discard) discard.disabled = !isWritable() || state.saving || !dirty;
  syncEditableFields();
}

function hideOverlayBoxes() {
  if (!state.ctx || !state.ctx.el) return;
  ['#cmsv-hover-box', '#cmsv-selected-box'].forEach((selector) => {
    const box = state.ctx.el.querySelector(selector);
    if (box) box.style.display = 'none';
  });
}

function showPreviewNote(text) {
  const note = state.ctx.el.querySelector('#cmsv-preview-note');
  const device = state.ctx.el.querySelector('#cmsv-device');
  const layer = state.ctx.el.querySelector('#cmsv-hit-layer');
  const tip = state.ctx.el.querySelector('.cmsv-tip');
  if (device) device.classList.add('cms-hidden');
  if (layer) layer.classList.add('cms-hidden');
  if (tip) tip.classList.add('cms-hidden');
  hideOverlayBoxes();
  if (note) {
    note.textContent = text;
    note.classList.remove('cms-hidden');
  }
  state.doc = null;
  state.textNodes = new Map();
  state.selectedNode = null;
  state.hoverNode = null;
}

function hidePreviewNote() {
  const note = state.ctx.el.querySelector('#cmsv-preview-note');
  const device = state.ctx.el.querySelector('#cmsv-device');
  const layer = state.ctx.el.querySelector('#cmsv-hit-layer');
  const tip = state.ctx.el.querySelector('.cmsv-tip');
  if (note) note.classList.add('cms-hidden');
  if (device) device.classList.remove('cms-hidden');
  if (layer) layer.classList.remove('cms-hidden');
  if (tip) tip.classList.remove('cms-hidden');
}

function previewURL() {
  const params = new URLSearchParams({ project: state.project, route: state.page.route, locale: state.locale });
  return '/api/sitecreator/cms/preview?' + params.toString();
}

function loadFrame() {
  const frame = state.ctx.el.querySelector('#cmsv-frame');
  if (!frame || !state.page) return;
  state.doc = null;
  state.textNodes = new Map();
  state.hoverKey = '';
  state.hoverNode = null;
  state.selectedNode = null;
  hideOverlayBoxes();
  hidePreviewNote();
  fitViewport();
  const seq = ++state.frameSeq;
  frame.onload = () => {
    if (!state.alive || seq !== state.frameSeq) return;
    onFrameLoad();
  };
  frame.src = previewURL();
}

function updateVisualURL() {
  const params = new URLSearchParams();
  if (state.project) params.set('project', state.project);
  if (state.page) params.set('route', state.page.route);
  const query = params.toString();
  window.history.replaceState(null, '', '/sitecreator/cms/visual' + (query ? '?' + query : ''));
}

function decodeKey(hex) {
  if (!hex || hex.length % 2 !== 0 || /[^0-9a-f]/i.test(hex)) return '';
  const bytes = new Uint8Array(hex.length / 2);
  for (let index = 0; index < bytes.length; index += 1) {
    bytes[index] = parseInt(hex.slice(index * 2, index * 2 + 2), 16);
  }
  try {
    return new TextDecoder().decode(bytes);
  } catch (err) {
    return '';
  }
}

function prepareTextNodes(doc) {
  const map = new Map();
  const walker = doc.createTreeWalker(doc, 128);
  const comments = [];
  while (walker.nextNode()) comments.push(walker.currentNode);
  comments.forEach((comment) => {
    const data = typeof comment.data === 'string' ? comment.data : '';
    if (!data.startsWith('cms:')) return;
    const key = decodeKey(data.slice(4));
    if (!key) return;
    let node = comment.nextSibling;
    if (!node || node.nodeType !== 3) {
      node = doc.createTextNode('');
      comment.parentNode.insertBefore(node, comment.nextSibling);
    }
    if (!map.has(key)) map.set(key, []);
    map.get(key).push(node);
  });
  state.textNodes = map;
}

function applyDraftToFrame() {
  state.textNodes.forEach((nodes, key) => {
    const found = findBlock(key);
    if (!found) return;
    const value = resolvedBlockValue(found.block);
    nodes.forEach((node) => {
      if (node.nodeValue !== value) node.nodeValue = value;
    });
  });
}

function applyBlockToFrame(key) {
  const found = findBlock(key);
  const nodes = state.textNodes.get(key);
  if (!found || !nodes) return;
  const value = resolvedBlockValue(found.block);
  nodes.forEach((node) => {
    if (node.nodeValue !== value) node.nodeValue = value;
  });
  if (key === state.selectedKey) drawSelectedOverlay();
}

function textHitAtPoint(x, y) {
  const doc = state.doc;
  if (!doc) return null;
  if (typeof doc.caretRangeFromPoint === 'function') {
    const range = doc.caretRangeFromPoint(x, y);
    if (range && range.startContainer) return { node: range.startContainer };
  }
  if (typeof doc.caretPositionFromPoint === 'function') {
    const position = doc.caretPositionFromPoint(x, y);
    if (position && position.offsetNode) return { node: position.offsetNode };
  }
  return null;
}

function keyHitAtPoint(x, y) {
  const hit = textHitAtPoint(x, y);
  if (!hit || !hit.node || hit.node.nodeType !== 3) return null;
  const previous = hit.node.previousSibling;
  if (!previous || previous.nodeType !== 8) return null;
  const data = typeof previous.data === 'string' ? previous.data : '';
  if (!data.startsWith('cms:')) return null;
  const key = decodeKey(data.slice(4));
  return key ? { key, node: hit.node } : null;
}

function nodeViewportRect(node) {
  const doc = state.doc;
  if (!doc || !node) return null;
  const range = doc.createRange();
  range.selectNodeContents(node);
  const rects = range.getClientRects();
  if (!rects || !rects.length) {
    const rect = range.getBoundingClientRect();
    return rect && (rect.width > 0 || rect.height > 0) ? rect : null;
  }
  let left = rects[0].left;
  let top = rects[0].top;
  let right = rects[0].right;
  let bottom = rects[0].bottom;
  for (let index = 1; index < rects.length; index += 1) {
    left = Math.min(left, rects[index].left);
    top = Math.min(top, rects[index].top);
    right = Math.max(right, rects[index].right);
    bottom = Math.max(bottom, rects[index].bottom);
  }
  return { left, top, right, bottom, width: right - left, height: bottom - top };
}

function placeBox(box, node) {
  if (!box || !node || !state.ctx || !state.ctx.el) return false;
  const stage = state.ctx.el.querySelector('#cmsv-device-stage');
  const frame = state.ctx.el.querySelector('#cmsv-frame');
  if (!stage || !frame) return false;
  const rect = nodeViewportRect(node);
  if (!rect || rect.width <= 0 || rect.height <= 0) {
    box.style.display = 'none';
    return false;
  }
  const stageRect = stage.getBoundingClientRect();
  const frameRect = frame.getBoundingClientRect();
  const scale = frame.clientWidth ? frameRect.width / frame.clientWidth : 1;
  const left = frameRect.left - stageRect.left + rect.left * scale - 2;
  const top = frameRect.top - stageRect.top + rect.top * scale - 2;
  const width = rect.width * scale + 4;
  const height = Math.max(rect.height, 14) * scale + 4;
  const maxRight = frameRect.right - stageRect.left;
  const maxBottom = frameRect.bottom - stageRect.top;
  if (left + width <= 0 || top + height <= 0 || left >= maxRight || top >= maxBottom) {
    box.style.display = 'none';
    return false;
  }
  const x = Math.max(0, left);
  const y = Math.max(0, top);
  box.style.display = 'block';
  box.style.left = x + 'px';
  box.style.top = y + 'px';
  box.style.width = Math.max(0, Math.min(left + width, maxRight) - x) + 'px';
  box.style.height = Math.max(0, Math.min(top + height, maxBottom) - y) + 'px';
  return true;
}

function drawSelectedOverlay() {
  if (!state.doc || !state.ctx || !state.ctx.el) return;
  const box = state.ctx.el.querySelector('#cmsv-selected-box');
  if (!box) return;
  if (!state.selectedKey) {
    box.style.display = 'none';
    return;
  }
  const nodes = state.textNodes.get(state.selectedKey) || [];
  const node = state.selectedNode && nodes.includes(state.selectedNode) ? state.selectedNode : nodes[0];
  if (!node || !placeBox(box, node)) box.style.display = 'none';
}

function hideHoverOverlay() {
  state.hoverKey = '';
  state.hoverNode = null;
  if (!state.ctx || !state.ctx.el) return;
  const box = state.ctx.el.querySelector('#cmsv-hover-box');
  const layer = state.ctx.el.querySelector('#cmsv-hit-layer');
  if (box) box.style.display = 'none';
  if (layer) layer.style.cursor = '';
}

function updateHoverAt(x, y) {
  const doc = state.doc;
  if (!doc || !state.ctx || !state.ctx.el) return;
  const hit = keyHitAtPoint(x, y);
  const key = hit ? hit.key : '';
  if (key === state.hoverKey && (!hit || hit.node === state.hoverNode)) return;
  state.hoverKey = key;
  state.hoverNode = hit ? hit.node : null;
  const box = state.ctx.el.querySelector('#cmsv-hover-box');
  const layer = state.ctx.el.querySelector('#cmsv-hit-layer');
  if (!box || !layer) return;
  if (!hit || !placeBox(box, hit.node)) {
    box.style.display = 'none';
    layer.style.cursor = '';
    return;
  }
  layer.style.cursor = 'pointer';
}

function previewPoint(event) {
  if (!state.ctx || !state.ctx.el) return null;
  const frame = state.ctx.el.querySelector('#cmsv-frame');
  if (!frame) return null;
  const rect = frame.getBoundingClientRect();
  if (!rect.width) return null;
  const scale = frame.clientWidth ? rect.width / frame.clientWidth : 1;
  return {
    x: (event.clientX - rect.left) / scale,
    y: (event.clientY - rect.top) / scale,
  };
}

function onLayerMove(event) {
  const point = previewPoint(event);
  if (!point) return;
  state.pendingMove = point;
  if (state.hoverFrame) return;
  state.hoverFrame = window.requestAnimationFrame(() => {
    state.hoverFrame = 0;
    const next = state.pendingMove;
    state.pendingMove = null;
    if (next && state.alive) updateHoverAt(next.x, next.y);
  });
}

function onLayerLeave() {
  hideHoverOverlay();
}

function onLayerWheel(event) {
  event.preventDefault();
  const win = state.doc && state.doc.defaultView;
  if (!win) return;
  hideHoverOverlay();
  win.scrollBy(event.deltaX, event.deltaY);
  drawSelectedOverlay();
  window.requestAnimationFrame(drawSelectedOverlay);
}

function onLayerKeydown(event) {
  const win = state.doc && state.doc.defaultView;
  if (!win) return;
  const page = Math.max(120, Math.round(win.innerHeight * 0.85));
  let dy = 0;
  if (event.key === 'ArrowDown') dy = 80;
  else if (event.key === 'ArrowUp') dy = -80;
  else if (event.key === 'PageDown' || event.key === ' ') dy = page;
  else if (event.key === 'PageUp') dy = -page;
  else if (event.key === 'Home') {
    event.preventDefault();
    win.scrollTo(0, 0);
    drawSelectedOverlay();
    return;
  } else if (event.key === 'End') {
    event.preventDefault();
    win.scrollTo(0, win.document.documentElement.scrollHeight);
    drawSelectedOverlay();
    return;
  } else {
    return;
  }
  event.preventDefault();
  hideHoverOverlay();
  win.scrollBy(0, dy);
  drawSelectedOverlay();
  window.requestAnimationFrame(drawSelectedOverlay);
}

function routeFromHref(pathname) {
  if (!pathname || !pathname.startsWith('/')) return '';
  let route = pathname;
  const prefixes = localeOptions().map((item) => '/' + String(item.code).split('-')[0].toLowerCase());
  for (const prefix of prefixes) {
    if (route === prefix) {
      route = '/';
      break;
    }
    if (route.startsWith(prefix + '/')) {
      route = route.slice(prefix.length);
      break;
    }
  }
  if (route.length > 1 && route.endsWith('/')) route = route.slice(0, -1);
  return route || '/';
}

function onLayerClick(event) {
  if (!state.doc) return;
  const point = previewPoint(event);
  if (!point) return;
  event.preventDefault();
  const hit = keyHitAtPoint(point.x, point.y);
  if (hit && hit.key) {
    state.selectedNode = hit.node;
    selectBlock(hit.key, { keepNode: true, scrollFrame: false });
    return;
  }
  const target = state.doc.elementFromPoint(point.x, point.y);
  const anchor = target && target.closest ? target.closest('a[href]') : null;
  if (!anchor) return;
  const rawHref = anchor.getAttribute('href') || '';
  if (!rawHref || rawHref.startsWith('#')) return;
  if (/^(mailto:|tel:)/i.test(rawHref)) {
    window.location.href = rawHref;
    return;
  }
  if (/^https?:\/\//i.test(rawHref)) {
    let parsed = null;
    try { parsed = new URL(rawHref); } catch (err) { parsed = null; }
    if (!parsed) return;
    if (parsed.origin === window.location.origin) {
      state.ctx.notify.info('预览中不执行后台链接，请直接在浏览器打开：' + rawHref);
      return;
    }
    window.open(rawHref, '_blank', 'noopener');
    return;
  }
  if (!rawHref.startsWith('/')) return;
  const pathname = rawHref.split('#')[0].split('?')[0];
  const route = routeFromHref(pathname);
  if (!route) return;
  if (pageByRoute(route)) {
    void pickPage(route);
  } else {
    state.ctx.notify.info('该链接不在可编辑页面列表中：' + route);
  }
}

function onFrameLoad() {
  const frame = state.ctx.el.querySelector('#cmsv-frame');
  if (!frame) return;
  let doc = null;
  try {
    doc = frame.contentDocument;
  } catch (err) {
    doc = null;
  }
  if (!doc || !doc.documentElement) {
    showPreviewNote('无法读取预览页面，请刷新后重试。');
    return;
  }
  state.doc = doc;
  try {
    prepareTextNodes(doc);
    if (!state.textNodes.size) {
      showPreviewNote('当前页面没有可在预览中定位的文案块，请返回表单编辑器。');
      return;
    }
    applyDraftToFrame();
    hidePreviewNote();
    fitViewport();
    drawSelectedOverlay();
  } catch (err) {
    console.error('[sitecreator] visual preview init failed', err);
    showPreviewNote('预览初始化失败：' + errorText(err));
  }
}

function selectBlock(key, options) {
  const opts = options || {};
  const found = findBlock(key);
  if (!found) return;
  state.selectedKey = key;
  if (!opts.keepNode) state.selectedNode = null;
  const nodes = state.textNodes.get(key) || [];
  if (opts.scrollFrame && nodes.length) {
    state.selectedNode = nodes[0];
    const parent = nodes[0].parentElement;
    if (parent && typeof parent.scrollIntoView === 'function') {
      parent.scrollIntoView({ block: 'center', behavior: 'smooth' });
    }
    window.setTimeout(drawSelectedOverlay, 350);
  }
  renderPanel();
  renderBlockList();
  drawSelectedOverlay();
}

function locateSelectedBlock() {
  if (!state.selectedKey) return;
  const nodes = state.textNodes.get(state.selectedKey) || [];
  if (!nodes.length) {
    state.ctx.notify.info('该文案未出现在当前页面模板中');
    return;
  }
  state.selectedNode = nodes[0];
  const parent = nodes[0].parentElement;
  if (parent && typeof parent.scrollIntoView === 'function') {
    parent.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }
  window.setTimeout(drawSelectedOverlay, 350);
}

function updateBlockListItem(key) {
  const host = state.ctx.el.querySelector('#cmsv-block-list');
  const found = findBlock(key);
  if (!host || !found) return;
  const current = resolvedBlockValue(found.block);
  host.querySelectorAll('.cmsv-block-item').forEach((item) => {
    if (item.dataset.key === key) {
      const span = item.querySelector('.cmsv-block-current');
      if (span) span.textContent = current;
    }
  });
}

function markPageDirty() {
  state.pageDirty = true;
  updateDirtyUI();
}

function markSiteDirty() {
  state.siteDirty = true;
  updateDirtyUI();
}

function onBlockValueInput(value) {
  const found = findBlock(state.selectedKey);
  if (!found) return;
  if (state.locale === defaultLocale()) {
    found.block.value = value;
  } else {
    if (!found.block.translations || typeof found.block.translations !== 'object') found.block.translations = {};
    found.block.translations[state.locale] = value;
  }
  if (found.scope === 'site') markSiteDirty();
  else markPageDirty();
  applyBlockToFrame(found.block.key);
  updateBlockListItem(found.block.key);
}

function restoreSelectedBlock() {
  const found = findBlock(state.selectedKey);
  if (!found) return;
  if (state.locale === defaultLocale()) {
    found.block.value = found.block.original || '';
  } else {
    if (!found.block.translations || typeof found.block.translations !== 'object') found.block.translations = {};
    found.block.translations[state.locale] = '';
  }
  if (found.scope === 'site') markSiteDirty();
  else markPageDirty();
  applyBlockToFrame(found.block.key);
  updateBlockListItem(found.block.key);
  renderPanel();
}

function setLocale(code) {
  if (!code || code === state.locale) return;
  state.locale = code;
  state.selectedKey = '';
  state.selectedNode = null;
  state.hoverKey = '';
  state.hoverNode = null;
  renderToolbar();
  renderPanel();
  if (state.draft && state.draft.mirror) loadFrame();
}

function setViewport(viewport) {
  if (!VIEWPORT_LABELS[viewport] || viewport === state.viewport) return;
  state.viewport = viewport;
  hideHoverOverlay();
  const device = state.ctx.el.querySelector('#cmsv-device');
  if (device) device.dataset.viewport = viewport;
  state.ctx.el.querySelectorAll('[data-action="viewport"]').forEach((button) => {
    button.setAttribute('aria-pressed', button.dataset.viewport === viewport ? 'true' : 'false');
  });
  fitViewport();
  window.setTimeout(drawSelectedOverlay, 120);
}

function fitViewport() {
  if (!state.ctx || !state.ctx.el) return;
  const preview = state.ctx.el.querySelector('#cmsv-preview');
  const stage = state.ctx.el.querySelector('#cmsv-device-stage');
  const device = state.ctx.el.querySelector('#cmsv-device');
  if (!preview || !stage || !device) return;
  const style = window.getComputedStyle(preview);
  const padX = (parseFloat(style.paddingLeft) || 0) + (parseFloat(style.paddingRight) || 0);
  const padY = (parseFloat(style.paddingTop) || 0) + (parseFloat(style.paddingBottom) || 0);
  const availableW = Math.max(180, preview.clientWidth - padX);
  const availableH = Math.max(260, preview.clientHeight - padY);
  const logicalW = VIEWPORT_WIDTHS[state.viewport] || VIEWPORT_WIDTHS.desktop;
  const scale = Math.min(1, availableW / logicalW);
  stage.style.width = Math.max(1, Math.round(logicalW * scale)) + 'px';
  stage.style.height = Math.round(availableH) + 'px';
  device.style.width = logicalW + 'px';
  device.style.height = Math.max(260, Math.round(availableH / scale)) + 'px';
  device.style.transform = 'scale(' + scale + ')';
  device.dataset.scale = String(scale);
  if (state.doc) window.requestAnimationFrame(drawSelectedOverlay);
}

async function loadPage(route, options) {
  const opts = options || {};
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/page', {
      query: { project: state.project, route },
    });
    if (!state.alive) return;
    state.page = data;
    state.pageVersion = data.version;
    state.draft = clone(data.document);
    state.pageDirty = false;
    state.selectedKey = '';
    state.selectedNode = null;
    state.hoverKey = '';
    state.hoverNode = null;
    state.blockSearch = '';
    if (opts.updateURL !== false) updateVisualURL();
    renderAll();
    if (state.draft && state.draft.mirror) {
      loadFrame();
    } else {
      showPreviewNote('当前页面是结构化页面，不支持在预览中直接点选文案。请点击“返回表单”使用结构化编辑器。');
    }
  } catch (err) {
    if (!state.alive) return;
    state.page = null;
    state.draft = null;
    renderAll();
    showPreviewNote('读取页面失败：' + errorText(err));
    state.ctx.notify.error('读取页面失败：' + errorText(err));
  }
}

async function pickPage(route) {
  if (!route || (state.page && state.page.route === route)) return;
  if (state.pageDirty && !window.confirm('当前页面有未保存修改，确定切换页面吗？未保存的页面修改会被放弃。')) return;
  state.pageDirty = false;
  await loadPage(route);
}

async function selectSite(project, requestedRoute) {
  state.project = project;
  try {
    const [siteData, pagesData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project } }),
      state.ctx.api.get('/api/sitecreator/cms/pages', { query: { project } }),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = clone(siteData.document);
    state.siteDirty = false;
    state.pages = Array.isArray(pagesData.items) ? pagesData.items : [];
    const options = localeOptions();
    state.locale = defaultLocale();
    if (!options.some((item) => item.code === state.locale)) state.locale = options[0] ? options[0].code : 'en-US';
    let route = requestedRoute && pageByRoute(requestedRoute) ? requestedRoute : '';
    if (!route) route = pageByRoute('/') ? '/' : (state.pages[0] ? state.pages[0].route : '');
    if (route) {
      await loadPage(route, { updateURL: false });
      updateVisualURL();
    } else {
      state.page = null;
      state.draft = null;
      renderAll();
      showPreviewNote('该站点尚未生成可编辑页面。');
    }
  } catch (err) {
    if (!state.alive) return;
    state.ctx.notify.error('加载站点失败：' + errorText(err));
  }
}

async function loadSites() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/sites');
    if (!state.alive) return;
    state.sites = Array.isArray(data.items) ? data.items : [];
    if (!state.sites.length) {
      renderPageList();
      showPreviewNote('尚未生成可管理的站点内容。');
      return;
    }
    const params = new URLSearchParams(window.location.search);
    const requestedProject = params.get('project');
    const selected = state.sites.find((item) => item.project_key === requestedProject) || state.sites[0];
    await selectSite(selected.project_key, params.get('route') || '');
  } catch (err) {
    if (!state.alive) return;
    state.ctx.notify.error('加载站点列表失败：' + errorText(err));
  }
}async function reloadFromServer() {
  try {
    const [siteData, pageData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project: state.project } }),
      state.ctx.api.get('/api/sitecreator/cms/page', { query: { project: state.project, route: state.page.route } }),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = clone(siteData.document);
    state.siteDirty = false;
    state.page = pageData;
    state.pageVersion = pageData.version;
    state.draft = clone(pageData.document);
    state.pageDirty = false;
    state.selectedKey = '';
    state.selectedNode = null;
    state.hoverKey = '';
    state.hoverNode = null;
    const options = localeOptions();
    if (!options.some((item) => item.code === state.locale)) state.locale = defaultLocale();
    renderAll();
    if (state.draft && state.draft.mirror) loadFrame();
    else showPreviewNote('当前页面是结构化页面，不支持在预览中直接点选文案。请点击“返回表单”使用结构化编辑器。');
    state.ctx.notify.success('已恢复为已发布内容');
  } catch (err) {
    if (state.alive) state.ctx.notify.error('重新加载失败：' + errorText(err));
  }
}

async function discardChanges() {
  if (!isDirty() || state.saving) return;
  if (!window.confirm('确定放弃所有未保存修改，恢复为已发布内容吗？')) return;
  await reloadFromServer();
}

function updatePageSummary(item) {
  const index = state.pages.findIndex((page) => page.route === item.route);
  if (index < 0) return;
  state.pages[index] = Object.assign({}, state.pages[index], {
    title: item.title,
    template: item.template,
    version: item.version,
    updated_at: item.updated_at,
    updated_by: item.updated_by,
  });
}

async function saveAll() {
  if (!state.page || state.saving || !isWritable() || !isDirty()) return;
  state.saving = true;
  updateDirtyUI();
  const savedParts = [];
  try {
    if (state.siteDirty) {
      const siteData = await state.ctx.api.put('/api/sitecreator/cms/site', {
        base_version: state.siteVersion,
        document: state.siteDraft,
      }, { query: { project: state.project } });
      if (!state.alive) return;
      state.siteData = siteData.item;
      state.siteVersion = siteData.item.version;
      state.siteDraft = clone(siteData.item.document);
      state.siteDirty = false;
      const site = state.sites.find((item) => item.project_key === state.project);
      if (site) Object.assign(site, { name: siteData.item.name, version: siteData.item.version });
      savedParts.push('站点全局文案已保存');
    }
    if (state.pageDirty) {
      const pageData = await state.ctx.api.put('/api/sitecreator/cms/page', {
        base_version: state.pageVersion,
        document: state.draft,
      }, { query: { project: state.project, route: state.page.route } });
      if (!state.alive) return;
      state.page = pageData.item;
      state.pageVersion = pageData.item.version;
      state.draft = clone(pageData.item.document);
      state.pageDirty = false;
      updatePageSummary(pageData.item);
      savedParts.push(pageData.preview_updated ? '页面已保存，公开站点与静态预览已同步' : '页面已保存，公开站点已更新');
    }
    renderPageList();
    renderToolbar();
    renderPanel();
    applyDraftToFrame();
    if (state.doc) state.doc.title = state.draft.title || state.doc.title;
    state.ctx.notify.success(savedParts.join('；') || '已保存');
  } catch (err) {
    if (!state.alive) return;
    const prefix = savedParts.length ? savedParts.join('；') + '；' : '';
    state.ctx.notify.error(prefix + '保存失败：' + errorText(err));
  } finally {
    state.saving = false;
    if (state.alive) updateDirtyUI();
  }
}

function handleClick(event) {
  const button = event.target.closest('[data-action]');
  if (!button || !state.ctx.el.contains(button) || button.disabled) return;
  const action = button.dataset.action;
  if (action === 'pick-page') {
    void pickPage(button.dataset.route || '');
    return;
  }
  if (action === 'viewport') {
    setViewport(button.dataset.viewport || 'desktop');
    return;
  }
  if (action === 'select-block') {
    selectBlock(button.dataset.key || '', { scrollFrame: true });
    return;
  }
  if (action === 'locate-block') {
    locateSelectedBlock();
    return;
  }
  if (action === 'restore-original' || action === 'clear-translation') {
    restoreSelectedBlock();
    return;
  }
  if (action === 'discard') {
    void discardChanges();
    return;
  }
  if (action === 'save') {
    void saveAll();
  }
}

function handleInput(event) {
  const target = event.target;
  if (!target || !target.id) return;
  if (target.id === 'cmsv-page-search') {
    state.pageSearch = target.value || '';
    renderPageList();
    return;
  }
  if (target.id === 'cmsv-block-search') {
    state.blockSearch = target.value || '';
    renderBlockList();
    return;
  }
  if (target.id === 'cmsv-block-value') {
    onBlockValueInput(target.value);
    return;
  }
  if (target.id === 'cmsv-meta-title') {
    if (!state.draft) return;
    state.draft.title = target.value;
    markPageDirty();
    const heading = state.ctx.el.querySelector('#cmsv-page-title');
    if (heading) heading.textContent = target.value || '未命名页面';
    if (state.doc) state.doc.title = target.value;
    return;
  }
  if (target.id === 'cmsv-meta-desc') {
    if (!state.draft) return;
    state.draft.description = target.value;
    markPageDirty();
    if (state.doc) {
      const meta = state.doc.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute('content', target.value);
    }
  }
}

function handleChange(event) {
  const target = event.target;
  if (!target || !target.id) return;
  if (target.id === 'cmsv-locale') setLocale(target.value);
}

function onBeforeUnload(event) {
  if (!isDirty()) return undefined;
  event.preventDefault();
  event.returnValue = '';
  return '';
}

export function mount(ctx) {
  state.ctx = ctx;
  state.alive = true;
  state.project = '';
  state.sites = [];
  state.pages = [];
  state.pageSearch = '';
  state.siteData = null;
  state.siteDraft = null;
  state.siteVersion = 0;
  state.siteDirty = false;
  state.page = null;
  state.pageVersion = 0;
  state.draft = null;
  state.pageDirty = false;
  state.saving = false;
  state.locale = '';
  state.viewport = 'desktop';
  state.selectedKey = '';
  state.selectedNode = null;
  state.hoverKey = '';
  state.hoverNode = null;
  state.blockSearch = '';
  state.doc = null;
  state.textNodes = new Map();
  state.frameSeq = 0;
  state.resizeObserver = null;

  ctx.setTitle('可视化装修');
  ctx.setDescription('点击预览中的文字直接修改并即时查看效果；保存后公开站点立即生效');
  ctx.el.innerHTML = shellHTML();
  const layer = ctx.el.querySelector('#cmsv-hit-layer');
  if (layer) {
    layer.addEventListener('mousemove', onLayerMove, { passive: true });
    layer.addEventListener('mouseleave', onLayerLeave);
    layer.addEventListener('wheel', onLayerWheel, { passive: false });
    layer.addEventListener('click', onLayerClick);
    layer.addEventListener('keydown', onLayerKeydown);
  }
  ctx.el.addEventListener('click', handleClick);
  ctx.el.addEventListener('input', handleInput);
  ctx.el.addEventListener('change', handleChange);
  window.addEventListener('beforeunload', onBeforeUnload);
  ctx.onCleanup(() => {
    state.alive = false;
    state.frameSeq += 1;
    if (state.resizeObserver) state.resizeObserver.disconnect();
    state.resizeObserver = null;
    window.removeEventListener('beforeunload', onBeforeUnload);
    state.doc = null;
    state.textNodes = new Map();
  });
  if (typeof ResizeObserver === 'function') {
    const preview = ctx.el.querySelector('#cmsv-preview');
    if (preview) {
      state.resizeObserver = new ResizeObserver(() => fitViewport());
      state.resizeObserver.observe(preview);
    }
  }
  void loadSites();
}

export function unmount() {
  state.alive = false;
}

export default { mount, unmount };
