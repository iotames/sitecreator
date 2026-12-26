const state = {
  ctx: null,
  alive: false,
  project: '',
  sites: [],
  pages: [],
  page: null,
  pageVersion: 0,
  draft: null,
  dirty: false,
  revisions: [],
  pageSearch: '',
  siteData: null,
  siteDraft: null,
  siteVersion: 0,
  sitePanelOpen: false,
  pageEditLocale: '',
  siteEditLocale: '',
};

function esc(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (char) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[char]));
}

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function splitLines(value) {
  return String(value || '').split(/\r?\n/).map((item) => item.trim()).filter(Boolean);
}

function errorText(err) {
  return err && err.message ? err.message : String(err || '未知错误');
}

function isWritable() {
  return !!(state.ctx && state.ctx.perm && state.ctx.perm.can('sitecreator.cms.write'));
}

function formatTime(value) {
  if (!value) return '—';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function previewHref(raw) {
  try {
    const url = new URL(raw);
    if (url.hostname === '127.0.0.1' || url.hostname === 'localhost') {
      url.hostname = window.location.hostname || '127.0.0.1';
    }
    return url.href;
  } catch (_) {
    return raw || '#';
  }
}

function pageByRoute(route) {
  return state.pages.find((item) => item.route === route) || null;
}

function localeOptions() {
  const source = (state.siteDraft && state.siteDraft.locales) || (state.siteData && state.siteData.document && state.siteData.document.locales) || [];
  return source.filter((item) => item && item.enabled !== false && ['en-US', 'zh-CN'].includes(item.code));
}

function localeLabel(code) {
  const found = localeOptions().find((item) => item.code === code);
  return found ? `${found.label || code}（${code}）` : code;
}

function pageEditorDocument() {
  if (!state.draft) return null;
  if (!state.pageEditLocale) return state.draft;
  if (!state.draft.translations || typeof state.draft.translations !== 'object') state.draft.translations = {};
  if (!state.draft.translations[state.pageEditLocale]) {
    state.draft.translations[state.pageEditLocale] = {
      title: '',
      description: '',
      sections: clone(Array.isArray(state.draft.sections) ? state.draft.sections : []),
    };
  }
  const translation = state.draft.translations[state.pageEditLocale];
  if (!Array.isArray(translation.sections)) translation.sections = clone(Array.isArray(state.draft.sections) ? state.draft.sections : []);
  return translation;
}

function siteEditorDocument() {
  if (!state.siteDraft) return null;
  if (!state.siteEditLocale) return state.siteDraft;
  if (!state.siteDraft.translations || typeof state.siteDraft.translations !== 'object') state.siteDraft.translations = {};
  if (!state.siteDraft.translations[state.siteEditLocale]) state.siteDraft.translations[state.siteEditLocale] = {};
  const translation = state.siteDraft.translations[state.siteEditLocale];
  if (!Array.isArray(translation.navigation)) translation.navigation = clone(Array.isArray(state.siteDraft.navigation) ? state.siteDraft.navigation : []);
  return translation;
}

function shellHTML() {
  return `
    <div class="cms-toolbar">
      <label class="form-field" style="margin:0">
        <span>管理站点</span>
        <select id="cms-site-select" class="select"></select>
      </label>
      <div class="cms-actions">
        <button class="btn" type="button" data-action="toggle-site-panel">站点设置</button>
        <a id="cms-preview-link" class="btn btn-primary" target="_blank" rel="noopener">打开仿站</a>
      </div>
    </div>
    <div id="cms-site-panel"></div>
    <div class="grid-main-side cms-layout">
      <aside class="card cms-sidebar">
        <div class="card-title">页面列表<span class="card-sub">共 <span id="cms-page-count">0</span> 页</span></div>
        <input id="cms-page-search" class="input" type="search" placeholder="搜索标题或路由">
        <div id="cms-page-list" class="cms-page-list"></div>
      </aside>
      <section class="cms-main">
        <div id="cms-editor"></div>
        <div id="cms-revisions"></div>
      </section>
    </div>`;
}

function renderSiteSelect() {
  const select = state.ctx.el.querySelector('#cms-site-select');
  if (!select) return;
  select.innerHTML = state.sites.map((site) =>
    `<option value="${esc(site.project_key)}"${site.project_key === state.project ? ' selected' : ''}>${esc(site.name)} · ${esc(site.project_key)}</option>`
  ).join('');
  select.disabled = state.sites.length <= 1;
}

function renderPreviewLink() {
  const link = state.ctx.el.querySelector('#cms-preview-link');
  if (!link) return;
  const raw = (state.siteData && state.siteData.preview_url) || '';
  link.href = previewHref(raw);
  link.classList.toggle('btn-disabled', !raw);
}

function renderPageList() {
  const host = state.ctx.el.querySelector('#cms-page-list');
  const counter = state.ctx.el.querySelector('#cms-page-count');
  if (!host) return;
  if (counter) counter.textContent = String(state.pages.length);
  const keyword = state.pageSearch.trim().toLowerCase();
  const items = state.pages.filter((page) => !keyword ||
    page.title.toLowerCase().includes(keyword) || page.route.toLowerCase().includes(keyword));
  if (!items.length) {
    host.innerHTML = '<div class="empty">没有匹配的页面</div>';
    return;
  }
  host.innerHTML = items.map((page) => {
    const active = state.page && state.page.route === page.route;
    return `<button type="button" class="cms-page-item${active ? ' active' : ''}" data-action="open-page" data-route="${esc(page.route)}">
      <span class="cms-page-title">${esc(page.title || '未命名页面')}</span>
      <span class="cms-page-route">${esc(page.route)} · ${esc(page.template)} · v${esc(page.version)}</span>
    </button>`;
  }).join('');
}

function sectionHTML(section, index, total) {
  const safe = section || {};
  const ctas = Array.isArray(safe.ctas) ? safe.ctas : [];
  const cards = Array.isArray(safe.cards) ? safe.cards : [];
  const disabled = isWritable() ? '' : ' disabled';
  const ctaRows = ctas.map((cta, ctaIndex) => `
    <div class="cms-row cms-cta-row" data-original-index="${ctaIndex}">
      <label class="form-field"><span>按钮文字</span><input class="input" data-cta-field="text" value="${esc(cta.text || '')}"${disabled}></label>
      <label class="form-field"><span>按钮链接</span><input class="input" data-cta-field="url" value="${esc(cta.url || '')}"${disabled}></label>
      <button class="btn btn-sm" type="button" data-action="remove-cta" data-index="${index}" data-item-index="${ctaIndex}"${disabled}>移除</button>
    </div>`).join('');
  const cardRows = cards.map((card, cardIndex) => `
    <div class="cms-row cms-row-card cms-card-row" data-original-index="${cardIndex}">
      <label class="form-field"><span>卡片标题</span><input class="input" data-card-field="title" value="${esc(card.title || '')}"${disabled}></label>
      <label class="form-field"><span>卡片正文</span><input class="input" data-card-field="text" value="${esc(card.text || '')}"${disabled}></label>
      <label class="form-field"><span>卡片链接</span><input class="input" data-card-field="link" value="${esc(card.link || '')}"${disabled}></label>
      <button class="btn btn-sm" type="button" data-action="remove-card" data-index="${index}" data-item-index="${cardIndex}"${disabled}>移除</button>
    </div>`).join('');
  return `
    <div class="cms-section" data-section-index="${index}">
      <div class="cms-section-head">
        <div><strong>区块 ${index + 1}</strong> <span class="badge">${esc(safe.kind || 'section')}</span> <span class="muted">#${esc(safe.key || '')}</span></div>
        <div class="cms-section-actions">
          <button class="btn btn-sm" type="button" data-action="move-section-up" data-index="${index}"${index === 0 || !isWritable() ? ' disabled' : ''}>上移</button>
          <button class="btn btn-sm" type="button" data-action="move-section-down" data-index="${index}"${index === total - 1 || !isWritable() ? ' disabled' : ''}>下移</button>
          <button class="btn btn-sm" type="button" data-action="remove-section" data-index="${index}"${disabled}>删除</button>
        </div>
      </div>
      <label class="form-field"><span>区块标题</span><input class="input" data-section-field="heading" value="${esc(safe.heading || '')}"${disabled}></label>
      <label class="form-field"><span>正文（每行一段）</span><textarea class="input" rows="3" data-section-field="text"${disabled}>${esc((safe.text || []).join('\n'))}</textarea></label>
      <label class="form-field"><span>子标题（每行一项）</span><textarea class="input" rows="2" data-section-field="subheadings"${disabled}>${esc((safe.subheadings || []).join('\n'))}</textarea></label>
      <div class="cms-subgrid">
        <div class="cms-panel-head"><strong>按钮</strong><button class="btn btn-sm" type="button" data-action="add-cta" data-index="${index}"${disabled}>新增按钮</button></div>
        ${ctaRows || '<div class="cms-inline-hint">暂无按钮</div>'}
      </div>
      <div class="cms-subgrid">
        <div class="cms-panel-head"><strong>卡片</strong><button class="btn btn-sm" type="button" data-action="add-card" data-index="${index}"${disabled}>新增卡片</button></div>
        ${cardRows || '<div class="cms-inline-hint">此区块没有卡片（复杂表格、FAQ、图片与表单在高级 JSON 中保留）</div>'}
      </div>
    </div>`;
}

function mirrorBlocksOf(documentDraft) {
  if (!documentDraft || !documentDraft.mirror || !Array.isArray(documentDraft.mirror.text_blocks)) return [];
  return documentDraft.mirror.text_blocks;
}

function mirrorRowHTML(block, index, locale, disabled, rowClass) {
  const translations = (block && block.translations && typeof block.translations === 'object') ? block.translations : {};
  const baseValue = typeof block.value === 'string' ? block.value : '';
  const current = locale ? (typeof translations[locale] === 'string' ? translations[locale] : '') : baseValue;
  const placeholder = locale ? baseValue : (block.original || '');
  const label = block.label || block.original || block.key;
  const searchText = [block.original, baseValue, label, block.key, current].filter(Boolean).join(' ').toLowerCase();
  return `<div class="cms-row cms-mirror-row ${rowClass}" data-block-key="${esc(block.key)}" data-mirror-index="${index}" data-search="${esc(searchText)}">
    <div class="cms-mirror-meta"><span class="muted">${esc(label)}</span><code>${esc(block.key)}</code></div>
    <textarea class="input" data-mirror-field="value" rows="2" placeholder="${esc(placeholder)}"${disabled}>${esc(current)}</textarea>
  </div>`;
}

function mirrorEditorHTML(blocks, locale, disabled) {
  const rows = blocks.map((block, index) => mirrorRowHTML(block, index, locale, disabled, 'cms-page-mirror-row')).join('') ||
    '<div class="empty">当前页面没有可编辑文案</div>';
  return `<div class="cms-panel-head" style="margin-top:14px">
      <div><strong>页面文案</strong><span class="muted"> 共 ${blocks.length} 条可编辑文本，直接替换源站镜像页面上的对应文字</span></div>
    </div>
    <div class="cms-mirror-tools">
      <input class="input" id="cms-mirror-search" type="search" placeholder="搜索文案（原文、当前值或 key）"${disabled}>
      <span class="muted" id="cms-mirror-count" data-total="${blocks.length}">${blocks.length} 条</span>
    </div>
    <div id="cms-mirror-blocks">${rows}</div>`;
}

function editorHTML() {
  if (!state.page || !state.draft) {
    return '<div class="card"><div class="empty">请选择左侧页面开始管理</div></div>';
  }
  const documentDraft = pageEditorDocument();
  const sections = Array.isArray(documentDraft.sections) ? documentDraft.sections : [];
  const disabled = isWritable() ? '' : ' disabled';
  const visualHref = `/sitecreator/cms/visual?project=${encodeURIComponent(state.project)}&route=${encodeURIComponent(state.page.route)}`;
  const localeSelect = `<select class="select" id="cms-page-locale" aria-label="编辑语言"${disabled}>
    <option value=""${state.pageEditLocale === '' ? ' selected' : ''}>基础内容（未翻译时回退）</option>
    ${localeOptions().map((item) => `<option value="${esc(item.code)}"${state.pageEditLocale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('')}
  </select>`;
  return `
    <div class="card">
      <div class="cms-editor-head">
        <div class="cms-editor-meta">
          <span class="badge">${esc(state.draft.template || state.page.template)}</span>
          <code>${esc(state.page.route)}</code>
          <span class="muted">版本 v${esc(state.pageVersion)}</span>
          <span class="cms-save-state${state.dirty ? ' cms-dirty' : ''}" id="cms-save-state">${state.dirty ? '有未保存修改' : '已保存'}</span>
        </div>
        <div class="cms-actions"><a class="btn" href="${esc(visualHref)}">可视化装修</a>${localeSelect}<button class="btn btn-primary" type="button" data-action="save-page"${disabled}>保存页面</button></div>
      </div>
      ${state.pageEditLocale ? `<div class="cms-inline-hint">正在编辑 ${esc(localeLabel(state.pageEditLocale))} 翻译；标题、摘要和区块仅覆盖该语言，留空标题或摘要会回退基础内容。</div>` : ''}
      <div class="form-grid">
        <label class="form-field"><span>页面标题</span><input class="input" id="cms-page-title" value="${esc(documentDraft.title || '')}"${disabled}></label>
        <label class="form-field"><span>页面摘要</span><textarea class="input" id="cms-page-description" rows="2"${disabled}>${esc(documentDraft.description || '')}</textarea></label>
      </div>
      ${state.draft.mirror ? mirrorEditorHTML(mirrorBlocksOf(state.draft), state.pageEditLocale, disabled) : `
      <div class="cms-panel-head" style="margin-top:14px">
        <div><strong>页面区块</strong><span class="muted"> 共 ${sections.length} 个</span></div>
        <button class="btn btn-sm" type="button" data-action="add-section"${disabled}>新增区块</button>
      </div>
      <div id="cms-sections">${sections.map((section, index) => sectionHTML(section, index, sections.length)).join('') || '<div class="empty">当前页面没有区块</div>'}</div>`}
      <details class="cms-advanced">
        <summary>高级 JSON（完整页面结构）</summary>
        <div class="cms-inline-hint">表格、FAQ、图片、表单等复杂字段可通过此入口精确编辑；应用后仍需点击“保存页面”。</div>
        <textarea id="cms-json" rows="16"${disabled}>${esc(JSON.stringify(state.draft, null, 2))}</textarea>
        <button class="btn btn-sm" type="button" data-action="apply-json"${disabled}>应用 JSON 到编辑器</button>
      </details>
    </div>`;
}

function renderEditor() {
  const host = state.ctx.el.querySelector('#cms-editor');
  if (host) host.innerHTML = editorHTML();
}

function revisionsHTML() {
  if (!state.page) return '';
  const rows = state.revisions.map((item) => {
    const current = item.version === state.pageVersion;
    const restoreDisabled = current || !isWritable() ? ' disabled' : '';
    return `<div class="cms-revision-row">
      <div><strong>v${esc(item.version)}</strong>${current ? ' <span class="badge">当前</span>' : ''}
        <span class="muted"> · ${esc(formatTime(item.created_at))}${item.created_by ? ' · ' + esc(item.created_by) : ''}</span></div>
      <button class="btn btn-sm" type="button" data-action="restore-revision" data-version="${esc(item.version)}"${restoreDisabled}>恢复此版本</button>
    </div>`;
  }).join('');
  return `<div class="card cms-revisions">
    <div class="card-title">版本历史<span class="card-sub">保存或恢复都会生成新版本，历史记录只追加</span></div>
    ${rows || '<div class="empty">暂无历史版本</div>'}
  </div>`;
}

function renderRevisions() {
  const host = state.ctx.el.querySelector('#cms-revisions');
  if (host) host.innerHTML = revisionsHTML();
}

function sitePanelHTML() {
  if (!state.sitePanelOpen || !state.siteDraft) return '';
  const target = siteEditorDocument();
  const navigation = Array.isArray(target.navigation) ? target.navigation : [];
  const disabled = isWritable() ? '' : ' disabled';
  const defaultLocale = state.siteDraft.default_locale || state.siteDraft.language || 'en-US';
  const configured = new Map((Array.isArray(state.siteDraft.locales) ? state.siteDraft.locales : []).map((item) => [item.code, item]));
  const rows = navigation.map((item, index) => `
    <div class="cms-row cms-row-nav cms-nav-row" data-original-index="${index}">
      <label class="form-field"><span>文字</span><input class="input" data-nav-field="text" value="${esc(item.text || '')}"${disabled}></label>
      <label class="form-field"><span>链接</span><input class="input" data-nav-field="url" value="${esc(item.url || '')}"${disabled}></label>
      <label class="form-field"><span>区域</span><input class="input" data-nav-field="region" value="${esc(item.region || 'header')}"${disabled}></label>
      <button class="btn btn-sm" type="button" data-action="remove-nav" data-index="${index}"${disabled}>移除</button>
    </div>`).join('');
  const localeChecks = ['en-US', 'zh-CN'].map((code) => {
    const item = configured.get(code) || {};
    const checked = item.enabled !== false || code === defaultLocale;
    return `<label class="cms-check"><input type="checkbox" data-locale-enabled="${code}"${checked ? ' checked' : ''}${code === defaultLocale || !isWritable() ? ' disabled' : ''}> ${esc(item.label || (code === 'zh-CN' ? '简体中文' : 'English'))}（${esc(code)}）</label>`;
  }).join('');
  const editSelect = `<select class="select" id="cms-site-edit-locale" aria-label="站点内容编辑语言"${disabled}>
    <option value=""${state.siteEditLocale === '' ? ' selected' : ''}>基础内容（未翻译时回退）</option>
    ${localeOptions().map((item) => `<option value="${esc(item.code)}"${state.siteEditLocale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('')}
  </select>`;
  return `<div class="card cms-panel">
    <div class="cms-panel-head">
      <div class="card-title" style="margin:0">站点设置<span class="card-sub">保存后所有页面立即使用新设置</span></div>
      <div class="cms-actions">
        <button class="btn btn-sm" type="button" data-action="add-nav"${disabled}>新增导航</button>
        <button class="btn btn-sm" type="button" data-action="toggle-site-panel">收起</button>
        <button class="btn btn-primary btn-sm" type="button" data-action="save-site"${disabled}>保存站点设置</button>
      </div>
    </div>
    <div class="form-grid" style="margin-top:12px">
      <label class="form-field"><span>默认语言</span>
        <select class="select" id="cms-site-default-locale"${disabled}>
          <option value="en-US"${defaultLocale === 'en-US' ? ' selected' : ''}>English（en-US）</option>
          <option value="zh-CN"${defaultLocale === 'zh-CN' ? ' selected' : ''}>简体中文（zh-CN）</option>
        </select>
      </label>
      <label class="form-field"><span>启用语言（仅支持中英双语）</span><div class="cms-check-row">${localeChecks}</div></label>
    </div>
    <div class="form-grid" style="margin-top:12px">
      <label class="form-field"><span>内容编辑语言</span>${editSelect}</label>
      <label class="form-field"><span>${state.siteEditLocale ? '该语言站点名称' : '基础站点名称'}</span><input class="input" id="cms-site-name" value="${esc(target.name || '')}" placeholder="${state.siteEditLocale ? '留空则回退基础名称' : ''}"${disabled}></label>
    </div>
    <div class="cms-subgrid">
      <strong>${state.siteEditLocale ? esc(localeLabel(state.siteEditLocale)) + ' 导航项' : '基础导航项'}</strong>
      ${rows || '<div class="cms-inline-hint">暂无导航项</div>'}
    </div>
    ${(() => {
      const globals = Array.isArray(state.siteDraft.mirror_blocks) ? state.siteDraft.mirror_blocks : [];
      if (!globals.length) return '';
      const globalRows = globals.map((block, index) => mirrorRowHTML(block, index, state.siteEditLocale, disabled, 'cms-site-mirror-row')).join('');
      return `<div class="cms-subgrid">
        <div class="cms-panel-head"><strong>页头 / 页脚全局文案</strong><span class="muted"> 共 ${globals.length} 条 · 修改后全站所有页面生效</span></div>
        <div class="cms-mirror-tools">
          <input class="input" id="cms-site-mirror-search" type="search" placeholder="搜索全局文案（原文、当前值或 key）"${disabled}>
          <span class="muted" id="cms-site-mirror-count" data-total="${globals.length}">${globals.length} 条</span>
        </div>
        <div id="cms-site-mirror-blocks">${globalRows}</div>
      </div>`;
    })()}
    <details class="cms-advanced">
      <summary>高级 JSON（默认语言、语言配置、页脚与完整站点结构）</summary>
      <div class="cms-inline-hint">可精确编辑 footer、translations、locales 等完整字段；应用后仍需点击“保存站点设置”。</div>
      <textarea id="cms-site-json" rows="12"${disabled}>${esc(JSON.stringify(state.siteDraft, null, 2))}</textarea>
      <button class="btn btn-sm" type="button" data-action="apply-site-json"${disabled}>应用 JSON 到站点设置</button>
    </details>
  </div>`;
}

function renderSitePanel() {
  const host = state.ctx.el.querySelector('#cms-site-panel');
  if (host) host.innerHTML = sitePanelHTML();
}

function markDirty() {
  state.dirty = true;
  const indicator = state.ctx.el.querySelector('#cms-save-state');
  if (indicator) {
    indicator.textContent = '有未保存修改';
    indicator.classList.add('cms-dirty');
  }
}

function syncDraftFromEditor() {
  const host = state.ctx.el.querySelector('#cms-editor');
  if (!host || !state.draft || !state.page) return;
  const documentDraft = clone(state.draft);
  const active = state.pageEditLocale
    ? (documentDraft.translations[state.pageEditLocale] = documentDraft.translations[state.pageEditLocale] || { sections: [] })
    : documentDraft;
  const title = host.querySelector('#cms-page-title');
  const description = host.querySelector('#cms-page-description');
  if (title) active.title = title.value;
  if (description) active.description = description.value;
  const sections = Array.isArray(active.sections) ? active.sections : [];
  host.querySelectorAll('.cms-section').forEach((element) => {
    const sectionIndex = Number(element.dataset.sectionIndex);
    const section = sections[sectionIndex];
    if (!section) return;
    const heading = element.querySelector('[data-section-field="heading"]');
    const text = element.querySelector('[data-section-field="text"]');
    const subheadings = element.querySelector('[data-section-field="subheadings"]');
    section.heading = heading ? heading.value : section.heading;
    section.text = text ? splitLines(text.value) : section.text;
    section.subheadings = subheadings ? splitLines(subheadings.value) : section.subheadings;
    const oldCTAs = Array.isArray(section.ctas) ? section.ctas : [];
    const ctas = Array.from(element.querySelectorAll('.cms-cta-row')).map((row) => {
      const originalIndex = Number(row.dataset.originalIndex);
      const source = originalIndex >= 0 ? (oldCTAs[originalIndex] || {}) : {};
      const textInput = row.querySelector('[data-cta-field="text"]');
      const urlInput = row.querySelector('[data-cta-field="url"]');
      return Object.assign({}, source, { text: textInput ? textInput.value : '', url: urlInput ? urlInput.value : '' });
    });
    section.ctas = ctas;
    const oldCards = Array.isArray(section.cards) ? section.cards : [];
    const cards = Array.from(element.querySelectorAll('.cms-card-row')).map((row) => {
      const originalIndex = Number(row.dataset.originalIndex);
      const source = originalIndex >= 0 ? (oldCards[originalIndex] || {}) : {};
      const titleInput = row.querySelector('[data-card-field="title"]');
      const textInput = row.querySelector('[data-card-field="text"]');
      const linkInput = row.querySelector('[data-card-field="link"]');
      return Object.assign({}, source, {
        title: titleInput ? titleInput.value : '',
        text: textInput ? textInput.value : '',
        link: linkInput ? linkInput.value : '',
      });
    });
    section.cards = cards;
  });
  const mirrorBlocks = mirrorBlocksOf(documentDraft);
  if (mirrorBlocks.length) {
    const byKey = new Map(mirrorBlocks.map((block) => [block.key, block]));
    host.querySelectorAll('.cms-mirror-row').forEach((row) => {
      const block = byKey.get(row.dataset.blockKey);
      const textarea = row.querySelector('[data-mirror-field="value"]');
      if (!block || !textarea) return;
      if (!state.pageEditLocale) {
        block.value = textarea.value;
      } else {
        if (!block.translations || typeof block.translations !== 'object') block.translations = {};
        block.translations[state.pageEditLocale] = textarea.value;
      }
    });
  }
  state.draft = documentDraft;
  markDirty();
}

function syncSiteDraftFromPanel() {
  const host = state.ctx.el.querySelector('#cms-site-panel');
  if (!host || !state.siteDraft) return;
  const draft = clone(state.siteDraft);
  const defaultSelect = host.querySelector('#cms-site-default-locale');
  if (defaultSelect && ['en-US', 'zh-CN'].includes(defaultSelect.value)) {
    draft.default_locale = defaultSelect.value;
    draft.language = defaultSelect.value;
  }
  const defaultLocale = draft.default_locale || draft.language || 'en-US';
  const existingLocales = new Map((Array.isArray(draft.locales) ? draft.locales : []).map((item) => [item.code, item]));
  draft.locales = ['en-US', 'zh-CN'].map((code) => {
    const input = host.querySelector(`[data-locale-enabled="${code}"]`);
    const fallback = existingLocales.get(code) || {};
    const label = code === 'zh-CN' ? '简体中文' : 'English';
    const shortLabel = code === 'zh-CN' ? '中文' : 'EN';
    return Object.assign({}, fallback, {
      code,
      label: fallback.label || label,
      short_label: fallback.short_label || shortLabel,
      enabled: code === defaultLocale ? true : !!(input && input.checked),
    });
  });
  let target = draft;
  if (state.siteEditLocale) {
    if (!draft.translations || typeof draft.translations !== 'object') draft.translations = {};
    target = draft.translations[state.siteEditLocale] || (draft.translations[state.siteEditLocale] = {});
  }
  const name = host.querySelector('#cms-site-name');
  if (name) target.name = name.value;
  const oldItems = Array.isArray(target.navigation) ? target.navigation : [];
  target.navigation = Array.from(host.querySelectorAll('.cms-nav-row')).map((row) => {
    const originalIndex = Number(row.dataset.originalIndex);
    const source = originalIndex >= 0 ? (oldItems[originalIndex] || {}) : {};
    const textInput = row.querySelector('[data-nav-field="text"]');
    const urlInput = row.querySelector('[data-nav-field="url"]');
    const regionInput = row.querySelector('[data-nav-field="region"]');
    return Object.assign({}, source, {
      text: textInput ? textInput.value : '',
      url: urlInput ? urlInput.value : '',
      region: regionInput ? regionInput.value : 'header',
    });
  });
  if (Array.isArray(draft.mirror_blocks)) {
    const byKey = new Map(draft.mirror_blocks.map((block) => [block.key, block]));
    host.querySelectorAll('.cms-site-mirror-row').forEach((row) => {
      const block = byKey.get(row.dataset.blockKey);
      const textarea = row.querySelector('[data-mirror-field="value"]');
      if (!block || !textarea) return;
      if (!state.siteEditLocale) {
        block.value = textarea.value;
      } else {
        if (!block.translations || typeof block.translations !== 'object') block.translations = {};
        block.translations[state.siteEditLocale] = textarea.value;
      }
    });
  }
  state.siteDraft = draft;
}

async function loadRevisions(route) {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/page/revisions', {
      query: { project: state.project, route },
    });
    if (!state.alive) return;
    state.revisions = Array.isArray(data.items) ? data.items : [];
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取版本历史失败：' + errorText(err));
    state.revisions = [];
  }
  renderRevisions();
}

async function loadPage(route) {
  const editor = state.ctx.el.querySelector('#cms-editor');
  if (editor) editor.innerHTML = '<div class="card"><div class="empty">加载页面中…</div></div>';
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/page', {
      query: { project: state.project, route },
    });
    if (!state.alive) return;
    state.page = data;
    state.pageVersion = data.version;
    state.draft = clone(data.document);
    if (state.pageEditLocale && !localeOptions().some((item) => item.code === state.pageEditLocale)) state.pageEditLocale = '';
    state.dirty = false;
    renderPageList();
    renderEditor();
    await loadRevisions(route);
  } catch (err) {
    if (!state.alive) return;
    state.page = null;
    state.draft = null;
    state.revisions = [];
    renderEditor();
    renderRevisions();
    state.ctx.notify.error('读取页面失败：' + errorText(err));
  }
}

async function selectSite(project) {
  if (!project) return;
  state.project = project;
  renderSiteSelect();
  try {
    const [siteData, pagesData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project } }),
      state.ctx.api.get('/api/sitecreator/cms/pages', { query: { project } }),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = clone(siteData.document);
    state.siteEditLocale = '';
    state.pageEditLocale = '';
    state.sitePanelOpen = false;
    state.pages = Array.isArray(pagesData.items) ? pagesData.items : [];
    renderPreviewLink();
    renderSitePanel();
    renderPageList();
    const params = new URLSearchParams(window.location.search);
    const requested = params.get('route');
    let route = requested && pageByRoute(requested) ? requested : '';
    if (!route) route = pageByRoute('/') ? '/' : (state.pages[0] ? state.pages[0].route : '');
    if (route) await loadPage(route);
    else {
      state.page = null;
      state.draft = null;
      renderEditor();
      renderRevisions();
    }
  } catch (err) {
    if (state.alive) state.ctx.notify.error('加载站点失败：' + errorText(err));
  }
}

async function loadSites() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/sites');
    if (!state.alive) return;
    state.sites = Array.isArray(data.items) ? data.items : [];
    if (!state.sites.length) {
      state.ctx.el.querySelector('#cms-editor').innerHTML = '<div class="card"><div class="empty">尚未生成可管理的站点内容</div></div>';
      return;
    }
    const params = new URLSearchParams(window.location.search);
    const requested = params.get('project');
    const selected = state.sites.find((item) => item.project_key === requested) || state.sites[0];
    await selectSite(selected.project_key);
  } catch (err) {
    if (state.alive) state.ctx.notify.error('加载站点列表失败：' + errorText(err));
  }
}

function confirmDiscard() {
  return !state.dirty || window.confirm('当前页面有未保存修改，确定放弃吗？');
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

async function savePage() {
  if (!state.page) return;
  syncDraftFromEditor();
  const button = state.ctx.el.querySelector('[data-action="save-page"]');
  if (button) button.disabled = true;
  try {
    const data = await state.ctx.api.put('/api/sitecreator/cms/page', {
      base_version: state.pageVersion,
      document: state.draft,
    }, { query: { project: state.project, route: state.page.route } });
    if (!state.alive) return;
    state.page = data.item;
    state.pageVersion = data.item.version;
    state.draft = clone(data.item.document);
    state.dirty = false;
    updatePageSummary(data.item);
    renderPageList();
    renderEditor();
    await loadRevisions(data.item.route);
    state.ctx.notify.success(data.preview_updated ? '页面已保存，公开站点与静态预览已同步' : '页面已保存，公开站点已更新');
  } catch (err) {
    if (state.alive) state.ctx.notify.error('保存页面失败：' + errorText(err));
  } finally {
    if (button && button.isConnected) button.disabled = !isWritable();
  }
}

async function saveSite() {
  syncSiteDraftFromPanel();
  try {
    const data = await state.ctx.api.put('/api/sitecreator/cms/site', {
      base_version: state.siteVersion,
      document: state.siteDraft,
    }, { query: { project: state.project } });
    if (!state.alive) return;
    state.siteData = data.item;
    state.siteVersion = data.item.version;
    state.siteDraft = clone(data.item.document);
    const site = state.sites.find((item) => item.project_key === state.project);
    if (site) Object.assign(site, { name: data.item.name, version: data.item.version });
    renderSiteSelect();
    renderSitePanel();
    renderPreviewLink();
    state.ctx.notify.success(data.preview_updated ? '站点设置已保存并同步' : '站点设置已保存，公开站点已更新');
  } catch (err) {
    if (state.alive) state.ctx.notify.error('保存站点设置失败：' + errorText(err));
  }
}

async function restoreRevision(version) {
  if (!state.page || !version) return;
  if (!window.confirm('确认把页面恢复到 v' + version + '？这会生成一个新的当前版本。')) return;
  try {
    const data = await state.ctx.api.post('/api/sitecreator/cms/page/restore', {
      base_version: state.pageVersion,
      revision_version: version,
    }, { query: { project: state.project, route: state.page.route } });
    if (!state.alive) return;
    state.page = data.item;
    state.pageVersion = data.item.version;
    state.draft = clone(data.item.document);
    state.dirty = false;
    updatePageSummary(data.item);
    renderPageList();
    renderEditor();
    await loadRevisions(data.item.route);
    state.ctx.notify.success('已恢复到 v' + version + '，并生成新版本 v' + data.item.version);
  } catch (err) {
    if (state.alive) state.ctx.notify.error('恢复历史版本失败：' + errorText(err));
  }
}

function handleClick(event) {
  const button = event.target.closest('[data-action]');
  if (!button || !state.ctx.el.contains(button) || button.disabled) return;
  const action = button.dataset.action;
  const index = Number(button.dataset.index);
  if (action === 'open-page') {
    const route = button.dataset.route || '';
    if (!route || (state.page && state.page.route === route) || !confirmDiscard()) return;
    void loadPage(route);
    return;
  }
  if (action === 'save-page') {
    void savePage();
    return;
  }
  if (action === 'restore-revision') {
    void restoreRevision(Number(button.dataset.version));
    return;
  }
  if (action === 'toggle-site-panel') {
    state.sitePanelOpen = !state.sitePanelOpen;
    if (state.sitePanelOpen && state.siteData) {
      state.siteDraft = clone(state.siteData.document);
      state.siteEditLocale = '';
    }
    renderSitePanel();
    return;
  }
  if (action === 'save-site') {
    void saveSite();
    return;
  }
  if (action === 'add-section') {
    syncDraftFromEditor();
    const target = pageEditorDocument();
    if (!target) return;
    if (!Array.isArray(target.sections)) target.sections = [];
    target.sections.push({ key: 'section-' + Date.now(), kind: 'rich_text', heading: '', text: [] });
    markDirty();
    renderEditor();
    return;
  }
  if (action === 'apply-json') {
    const textarea = state.ctx.el.querySelector('#cms-json');
    if (!textarea) return;
    try {
      const parsed = JSON.parse(textarea.value);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('页面 JSON 必须是对象');
      if (!Array.isArray(parsed.sections)) throw new Error('页面 JSON 必须包含 sections 数组');
      state.draft = parsed;
      state.pageEditLocale = '';
      markDirty();
      renderEditor();
      state.ctx.notify.success('已应用到编辑器，请点击“保存页面”提交');
    } catch (err) {
      state.ctx.notify.error('JSON 无效：' + errorText(err));
    }
    return;
  }
  if (action === 'apply-site-json') {
    const textarea = state.ctx.el.querySelector('#cms-site-json');
    if (!textarea || !state.siteDraft) return;
    try {
      const parsed = JSON.parse(textarea.value);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('站点 JSON 必须是对象');
      if (!Array.isArray(parsed.navigation)) throw new Error('站点 JSON 必须包含 navigation 数组');
      if (parsed.default_locale && !['en-US', 'zh-CN'].includes(parsed.default_locale)) throw new Error('默认语言仅支持 en-US 或 zh-CN');
      state.siteDraft = parsed;
      state.siteEditLocale = '';
      state.dirty = true;
      renderSitePanel();
      state.ctx.notify.success('已应用到站点设置，请点击“保存站点设置”提交');
    } catch (err) {
      state.ctx.notify.error('站点 JSON 无效：' + errorText(err));
    }
    return;
  }
  if (action === 'add-nav') {
    syncSiteDraftFromPanel();
    const target = siteEditorDocument();
    if (!target) return;
    if (!Array.isArray(target.navigation)) target.navigation = [];
    target.navigation.push({ text: '', url: '/', region: 'header', internal: true });
    state.dirty = true;
    renderSitePanel();
    return;
  }
  if (action === 'remove-nav') {
    syncSiteDraftFromPanel();
    const target = siteEditorDocument();
    if (target && Array.isArray(target.navigation)) {
      target.navigation.splice(index, 1);
    }
    state.dirty = true;
    renderSitePanel();
    return;
  }
  if (!state.draft) return;
  syncDraftFromEditor();
  const target = pageEditorDocument();
  if (!target || !Array.isArray(target.sections)) return;
  const section = target.sections[index];
  if (!section) return;
  if (action === 'remove-section') {
    if (!window.confirm('确认删除区块 ' + (index + 1) + '？保存页面后才会写入公开站点。')) return;
    target.sections.splice(index, 1);
  } else if (action === 'move-section-up' && index > 0) {
    [target.sections[index - 1], target.sections[index]] = [target.sections[index], target.sections[index - 1]];
  } else if (action === 'move-section-down' && index < target.sections.length - 1) {
    [target.sections[index + 1], target.sections[index]] = [target.sections[index], target.sections[index + 1]];
  } else if (action === 'add-cta') {
    if (!Array.isArray(section.ctas)) section.ctas = [];
    section.ctas.push({ text: '', url: '' });
  } else if (action === 'remove-cta') {
    if (Array.isArray(section.ctas)) section.ctas.splice(Number(button.dataset.itemIndex), 1);
  } else if (action === 'add-card') {
    if (!Array.isArray(section.cards)) section.cards = [];
    section.cards.push({ title: '', text: '', link: '' });
  } else if (action === 'remove-card') {
    if (Array.isArray(section.cards)) section.cards.splice(Number(button.dataset.itemIndex), 1);
  } else {
    return;
  }
  markDirty();
  renderEditor();
}

function handleInput(event) {
  const target = event.target;
  if (!target || !(target instanceof Element)) return;
  if (target.id === 'cms-json') return;
  if (target.id === 'cms-site-json') return;
  if (target.id === 'cms-page-locale') {
    syncDraftFromEditor();
    state.pageEditLocale = target.value;
    renderEditor();
    return;
  }
  if (target.id === 'cms-site-edit-locale') {
    syncSiteDraftFromPanel();
    state.siteEditLocale = target.value;
    renderSitePanel();
    return;
  }
  if (target.id === 'cms-mirror-search' || target.id === 'cms-site-mirror-search') {
    const isPage = target.id === 'cms-mirror-search';
    const listHost = state.ctx.el.querySelector(isPage ? '#cms-mirror-blocks' : '#cms-site-mirror-blocks');
    const countHost = state.ctx.el.querySelector(isPage ? '#cms-mirror-count' : '#cms-site-mirror-count');
    if (!listHost || !countHost) return;
    const rows = Array.from(listHost.querySelectorAll('.cms-mirror-row'));
    const keyword = target.value.trim().toLowerCase();
    let visible = 0;
    rows.forEach((row) => {
      const matched = !keyword || (row.dataset.search || '').includes(keyword);
      row.classList.toggle('cms-hidden', !matched);
      if (matched) visible += 1;
    });
    const total = rows.length;
    countHost.textContent = keyword ? '匹配 ' + visible + ' / ' + total : total + ' 条';
    return;
  }
  if (target.id === 'cms-site-default-locale') {
    syncSiteDraftFromPanel();
    renderSitePanel();
    return;
  }
  if (target.closest('#cms-editor')) syncDraftFromEditor();
  else if (target.closest('#cms-site-panel')) syncSiteDraftFromPanel();
}

export function mount(ctx) {
  state.ctx = ctx;
  state.alive = true;
  state.project = '';
  state.sites = [];
  state.pages = [];
  state.page = null;
  state.pageVersion = 0;
  state.draft = null;
  state.dirty = false;
  state.revisions = [];
  state.pageSearch = '';
  state.siteData = null;
  state.siteDraft = null;
  state.siteVersion = 0;
  state.sitePanelOpen = false;
  state.pageEditLocale = '';
  state.siteEditLocale = '';

  ctx.setTitle('站点内容管理');
  ctx.setDescription('管理仿站页面与站点设置；保存后公开站点立即生效');
  ctx.el.innerHTML = shellHTML();

  ctx.onCleanup(() => {
    state.alive = false;
  });
  ctx.el.addEventListener('click', handleClick);
  ctx.el.addEventListener('input', handleInput);
  const select = ctx.el.querySelector('#cms-site-select');
  if (select) {
    select.addEventListener('change', () => {
      if (!confirmDiscard()) {
        renderSiteSelect();
        return;
      }
      state.dirty = false;
      void selectSite(select.value);
    });
  }
  const search = ctx.el.querySelector('#cms-page-search');
  if (search) {
    search.addEventListener('input', () => {
      state.pageSearch = search.value || '';
      renderPageList();
    });
  }
  void loadSites();
}

export function unmount() {
  state.alive = false;
}

export default { mount, unmount };
