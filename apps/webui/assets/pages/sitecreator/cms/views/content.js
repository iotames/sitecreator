/**
 * 数据管理层：按集合（产品 / 产品分类 / 文章 / 单页）管理内容条目。
 * 独立菜单 /sitecreator/data 与站点装修并列；与页面模板共用同一份页面记录与保存/冲突机制。
 */
import {
  state, esc, formatTime, isWritable, onUiRefresh, emitUiRefresh, loadEntry, loadPage, markEntryDirty,
  updateDirtyUI, syncUrl, switchTab, errorText, saveAll, releaseApprovalEnabled, saveButtonLabel, askUnsavedChanges,
} from '../core.js';

const view = {
  host: null,
  project: '',
  list: { items: [], total: 0, page: 1, pageSize: 12, loading: false, q: '' },
  debounce: null,
};

function activeCollectionKey() {
  const key = state.content && state.content.collection;
  if (key && state.collections.some((item) => item.key === key)) return key;
  return 'products';
}

function collectionLabelOf(key) {
  const found = state.collections.find((item) => item.key === key);
  return found ? found.label : key;
}

function collectionDescriptionOf(key) {
  const found = state.collections.find((item) => item.key === key);
  return found ? found.description : '';
}

function previewStaticURL(raw) {
  const value = String(raw || '');
  return value.startsWith('/static/') ? '/api/sitecreator/cms/preview/static/' + value.slice('/static/'.length) : value;
}

function shellHTML() {
  return `<div class="cmsw-content">
    <aside class="card cmsv-pages cmsw-content-side" aria-label="内容集合与条目">
      <div class="cmsv-side-head"><strong>数据管理</strong><span class="muted" id="cmsw-content-count"></span></div>
      <div id="cmsw-content-collections" class="cmsw-collections" role="tablist" aria-label="内容集合"></div>
      <div class="cmsw-content-tools">
        <input id="cmsw-content-search" class="input" type="search" placeholder="搜索标题或路由" autocomplete="off" aria-label="搜索条目">
        <button type="button" class="btn btn-primary btn-sm" id="cmsw-content-new">新建条目</button>
        <div class="cms-inline-hint cmsw-hidden" id="cmsw-content-new-hint">单页请在“站点装修”中维护，此处不新建。</div>
      </div>
      <div id="cmsw-content-list" class="cmsv-page-list" role="listbox" aria-label="条目列表"></div>
      <div id="cmsw-content-pager" class="cmsw-content-pager" aria-label="分页"></div>
    </aside>
    <section class="cmsv-stage" aria-label="条目编辑">
      <div class="card cmsv-bar" id="cmsw-content-bar"></div>
      <div id="cmsw-content-editor" class="cmsw-content-editor"></div>
    </section>
  </div>`;
}

function renderCollections() {
  const host = view.host;
  if (!host) return;
  const container = host.querySelector('#cmsw-content-collections');
  if (!container) return;
  const active = activeCollectionKey();
  container.innerHTML = state.collections.map((item) =>
    `<button type="button" class="cmsw-collection${item.key === active ? ' active' : ''}" role="tab" aria-selected="${item.key === active ? 'true' : 'false'}" data-content-collection="${esc(item.key)}" title="${esc(item.description || '')}">
      <span>${esc(item.label)}</span><small>${esc(item.count)}</small>
    </button>`).join('');
  const newButton = host.querySelector('#cmsw-content-new');
  const newHint = host.querySelector('#cmsw-content-new-hint');
  const pagesCollection = active === 'pages';
  if (newButton) {
    newButton.classList.toggle('cmsw-hidden', pagesCollection);
    newButton.disabled = pagesCollection || !isWritable();
    newButton.title = pagesCollection ? '单页请在“站点装修”中维护' : '';
  }
  if (newHint) newHint.classList.toggle('cmsw-hidden', !pagesCollection);
}

function renderList() {
  const host = view.host;
  if (!host) return;
  const listHost = host.querySelector('#cmsw-content-list');
  const countHost = host.querySelector('#cmsw-content-count');
  if (!listHost) return;
  if (countHost) countHost.textContent = view.list.loading && !view.list.items.length ? '加载中…' : `${view.list.total} 条`;
  if (!view.list.items.length) {
    listHost.innerHTML = `<div class="cmsv-empty">${view.list.loading ? '正在加载…' : (view.list.q ? '没有匹配的条目' : '该集合暂无条目')}</div>`;
  } else {
    listHost.innerHTML = view.list.items.map((item) => {
      const active = state.entry && state.entry.route === item.route;
      return `<button type="button" class="cmsv-page-item${active ? ' active' : ''}" role="option" aria-selected="${active ? 'true' : 'false'}" data-content-entry="${esc(item.route)}">
        <span class="cmsw-entry-thumb">${item.thumbnail ? `<img src="${esc(previewStaticURL(item.thumbnail))}" alt="" loading="lazy">` : '<span class="cmsw-entry-thumb-empty" aria-hidden="true">无图</span>'}</span>
        <span class="cmsw-entry-info">
          <span class="cmsv-page-title">${esc(item.title || '未命名条目')}${item.created ? ' <em class="cmsw-tag-new">新建</em>' : ''}</span>
          <span class="cmsv-page-route">${esc(item.route)} · v${esc(item.version)}${item.updated_at ? ' · ' + esc(formatTime(item.updated_at)) : ''}</span>
        </span>
      </button>`;
    }).join('');
  }
  renderPager();
}

function renderPager() {
  const host = view.host && view.host.querySelector('#cmsw-content-pager');
  if (!host) return;
  const pages = Math.max(1, Math.ceil(view.list.total / view.list.pageSize));
  const current = Math.min(Math.max(1, view.list.page), pages);
  const sizes = [12, 24, 48].map((size) => `<option value="${size}"${size === view.list.pageSize ? ' selected' : ''}>${size} 条/页</option>`).join('');
  host.innerHTML = `<button type="button" class="btn btn-sm" data-action="content-page" data-page="${current - 1}"${view.list.loading || current <= 1 ? ' disabled' : ''}>上一页</button>
    <span class="muted" id="cmsw-content-pageinfo">第 ${current} / ${pages} 页 · 共 ${view.list.total} 条</span>
    <button type="button" class="btn btn-sm" data-action="content-page" data-page="${current + 1}"${view.list.loading || current >= pages ? ' disabled' : ''}>下一页</button>
    <select class="select" id="cmsw-content-pagesize" aria-label="每页条数">${sizes}</select>`;
}

function renderBar() {
  const host = view.host;
  if (!host) return;
  const bar = host.querySelector('#cmsw-content-bar');
  if (!bar) return;
  if (!state.entry || !state.entryDraft) {
    bar.innerHTML = `<div class="cmsv-bar-main"><strong>${esc(collectionLabelOf(activeCollectionKey()))}</strong><span class="muted">从左侧选择条目开始编辑，或点击“新建条目”</span></div>`;
    return;
  }
  const entry = state.entry;
  const dirty = state.entryDirty ? '<span class="cmsv-dirty">有未保存修改</span>' : '';
  const publicURL = (state.siteData && state.siteData.preview_url) || '';
  let publicHref = '';
  if (publicURL) {
    try { publicHref = new URL(entry.route.replace(/^\//, ''), publicURL.endsWith('/') ? publicURL : publicURL + '/').href; } catch (err) { publicHref = publicURL; }
  }
  const publicHint = releaseApprovalEnabled()
    ? (state.siteData && state.siteData.active_release
      ? '打开公开站点（当前显示已发布版本，未发布的工作区修改不会显示）'
      : '打开公开站点（尚未发布正式版本，当前直接显示工作区内容）')
    : '打开公开站点（当前保存即生效）';
  bar.innerHTML = `<div class="cmsv-bar-main">
      <div class="cmsv-page-meta"><strong id="cmsw-entry-heading">${esc(state.entryDraft.title || '未命名条目')}</strong>
        <code>${esc(entry.route)} · v${esc(entry.version)} · ${esc(entry.collection_label || collectionLabelOf(entry.collection))}</code></div>
      ${dirty}
    </div>
    <div class="cmsv-bar-tools">
      <button type="button" class="btn btn-sm" data-action="content-open-visual">在页面装修中编辑排版与正文</button>
      ${isWritable() ? `<button type="button" class="btn btn-primary btn-sm" data-action="content-save"${state.entryDirty && !state.saving ? '' : ' disabled'} title="${releaseApprovalEnabled() ? '保存到工作区草稿，发布审批通过后上线' : '保存后立即生效于公开站点'}">${esc(saveButtonLabel())}</button>` : ''}
      <a class="btn btn-sm" href="/api/sitecreator/cms/preview?project=${encodeURIComponent(state.project)}&route=${encodeURIComponent(entry.route)}" target="_blank" rel="noopener" title="只读预览当前编辑内容，不对外公开">预览草稿</a>
      ${publicHref ? `<a class="btn btn-sm" href="${esc(publicHref)}" target="_blank" rel="noopener" title="${esc(publicHint)}">查看公开站点</a>` : ''}
      ${entry.deletable ? '<button type="button" class="btn btn-sm cmsw-danger" data-action="content-delete">删除条目</button>' : (entry.delete_block_reason ? `<span class="cmsv-inline-hint" title="${esc(entry.delete_block_reason)}">不可删除：${esc(entry.delete_block_reason)}</span>` : '')}
    </div>`;
}

function fieldInputHTML(field) {
  const value = state.entryDraft.fields[field.key] || '';
  if (field.type === 'textarea') {
    return `<textarea class="input" id="cmsw-entry-field-${esc(field.key)}" data-entry-field="${esc(field.key)}" rows="4" ${isWritable() ? '' : 'disabled'}>${esc(value)}</textarea>`;
  }
  return `<input class="input" id="cmsw-entry-field-${esc(field.key)}" type="text" data-entry-field="${esc(field.key)}" value="${esc(value)}" ${isWritable() ? '' : 'disabled'}>`;
}

function renderEditor() {
  const host = view.host;
  if (!host) return;
  const editor = host.querySelector('#cmsw-content-editor');
  if (!editor) return;
  if (!state.entry || !state.entryDraft) {
    const key = activeCollectionKey();
    const liveCopy = releaseApprovalEnabled()
      ? '保存后站点装修与预览同步读取，公开站点在发布审批通过后更新。'
      : '保存后公开站点立即生效。';
    const createHint = key === 'pages' ? '单页请在“站点装修”中维护。' : '如需新增，点击左侧“新建条目”。';
    editor.innerHTML = `<div class="card cmsw-content-empty">
      <h3>${esc(collectionLabelOf(key))}</h3>
      <p class="muted">${esc(collectionDescriptionOf(key) || '集中管理该集合下的内容条目。')}</p>
      <p>从左侧选择一个条目进行编辑；${createHint}这里只维护内容数据（标题、摘要、参数），页面版式与模板由并列的“站点装修”统一管理，${liveCopy}</p>
    </div>`;
    return;
  }
  const disabled = isWritable() ? '' : ' disabled';
  const entry = state.entry;
  const fields = Array.isArray(entry.fields) ? entry.fields : [];
  const fieldsHTML = fields.length ? fields.map((field) => `<div class="cmsw-entry-field">
      <label for="cmsw-entry-field-${esc(field.key)}">${esc(field.label || field.key)}</label>
      ${fieldInputHTML(field)}
      ${field.original && field.original !== (state.entryDraft.fields[field.key] || '') ? `<span class="cmsv-inline-hint">原文：${esc(field.original)}</span>` : ''}
    </div>`).join('') : '<div class="cmsv-empty">本条目没有额外的内容字段；标题与摘要可直接修改。</div>';
  const syncCopy = releaseApprovalEnabled()
    ? '保存后站点装修与预览同步读取，公开站点在发布审批通过后更新'
    : '保存后站点装修、预览与公开站点同步读取';
  editor.innerHTML = `<div class="card cmsw-entry-card">
    <div class="cmsw-entry-grid">
      <div class="cmsw-entry-field">
        <label for="cmsw-entry-title">标题 <span class="muted">（浏览器标题与搜索结果标题）</span></label>
        <input class="input" id="cmsw-entry-title" type="text" value="${esc(state.entryDraft.title || '')}" maxlength="300"${disabled}>
      </div>
      <div class="cmsw-entry-field">
        <label for="cmsw-entry-desc">摘要 / SEO 描述 <span class="muted">（列表卡片与搜索结果摘要）</span></label>
        <textarea class="input" id="cmsw-entry-desc" rows="3" maxlength="1000" placeholder="一句话说明该条目的内容与卖点"${disabled}>${esc(state.entryDraft.description || '')}</textarea>
      </div>
    </div>
    <div class="cmsv-divider"></div>
    <div class="cmsv-panel-head"><strong>内容字段</strong><span class="muted">${fields.length ? '仅放常用参数；其余模板文案、图片与排版在站点装修中维护' : ''}</span></div>
    <div class="cmsw-entry-fields">${fieldsHTML}</div>
    <div class="cmsv-divider"></div>
    <div class="cmsv-notice">这里只修改当前条目的内容数据，${syncCopy}；所有商品共用同一套商品详情模板，不在此处修改版式。</div>
    <div class="cmsw-entry-foot">
      <span class="muted">最后更新：${esc(formatTime(entry.updated_at))}${entry.updated_by ? ' · ' + esc(entry.updated_by) : ''}</span>
      <button type="button" class="btn btn-sm" data-action="content-open-visual">在站点装修中打开此页面 →</button>
    </div>
  </div>`;
}

function render() {
  const host = view.host;
  if (!host) return;
  if (state.project && view.project !== state.project) {
    view.project = state.project;
    const pending = state.pendingContent || {};
    state.pendingContent = null;
    const params = new URLSearchParams(window.location.search);
    const requestedCollection = pending.collection || params.get('collection') || state.content.collection;
    const collection = state.collections.some((item) => item.key === requestedCollection) ? requestedCollection : 'products';
    const requestedRoute = pending.route || params.get('entry') || '';
    state.content = { collection, route: '' };
    view.list = { items: [], total: 0, page: 1, pageSize: view.list.pageSize || 12, loading: false, q: '' };
    const search = host.querySelector('#cmsw-content-search');
    if (search) search.value = '';
    void fetchList(true).then(() => {
      const target = requestedRoute || (view.list.items[0] ? view.list.items[0].route : '');
      if (target) void loadEntry(target, { collection, updateURL: false }).then(() => syncUrl());
      else { syncUrl(); emitUiRefresh(); }
    });
  }
  renderCollections();
  renderList();
  renderBar();
  renderEditor();
  updateDirtyUI();
}

async function fetchList(reset, targetPage) {
  if (view.list.loading) return;
  view.list.loading = true;
  if (reset) { view.list.page = 1; view.list.items = []; }
  const page = reset ? 1 : (targetPage || view.list.page);
  renderList();
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/content/entries', {
      query: { project: state.project, collection: activeCollectionKey(), q: view.list.q, page, page_size: view.list.pageSize },
      silent: true,
    });
    if (!state.alive) return;
    view.list.page = Number(data.page || page);
    view.list.total = Number(data.total || 0);
    view.list.items = Array.isArray(data.items) ? data.items : [];
    if (Array.isArray(data.collections) && data.collections.length) state.collections = data.collections;
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取条目列表失败：' + errorText(err));
  } finally {
    view.list.loading = false;
    if (state.alive) render();
  }
}

function canLeaveEntry() {
  if (!state.entryDirty) return true;
  return window.confirm('当前条目有未保存修改，切换后将放弃这些修改，确定继续吗？');
}

async function selectCollection(key) {
  if (key === activeCollectionKey()) return;
  if (!canLeaveEntry()) return;
  state.content = { collection: key, route: '' };
  state.entry = null;
  state.entryDraft = null;
  state.entryVersion = 0;
  state.entryDirty = false;
  state.entryRoute = '';
  view.list.q = '';
  view.list.page = 1;
  const search = view.host && view.host.querySelector('#cmsw-content-search');
  if (search) search.value = '';
  syncUrl();
  emitUiRefresh();
  await fetchList(true);
}

async function pickEntry(route) {
  if (!route || (state.entry && state.entry.route === route)) return;
  if (!canLeaveEntry()) return;
  await loadEntry(route, { collection: activeCollectionKey() });
}

function openCreateModal() {
  if (!isWritable()) return;
  const collection = activeCollectionKey();
  if (collection === 'pages') {
    state.ctx.notify.error('“单页”不在此处新建；请在页面装修中维护现有单页。');
    return;
  }
  const routePrefix = { products: '/product/', 'product-categories': '/product-category/', articles: '/blog/' }[collection] || '/';
  const liveCopy = releaseApprovalEnabled()
    ? '生成独立访问页面，提交发布并审批通过后上线；'
    : '生成独立访问页面并立即生效于公开站点；';
  const modal = document.createElement('div');
  modal.className = 'cmsw-modal-mask';
  modal.setAttribute('role', 'dialog');
  modal.setAttribute('aria-modal', 'true');
  modal.setAttribute('aria-label', '新建内容条目');
  modal.innerHTML = `<div class="card cmsw-modal cmsw-create-modal">
    <div class="cms-panel-head"><strong>新建${esc(collectionLabelOf(collection))}</strong><button type="button" class="btn btn-sm" data-create-close>关闭</button></div>
    <div class="cmsw-entry-field">
      <label for="cmsw-create-title">标题</label>
      <input class="input" id="cmsw-create-title" type="text" maxlength="300" placeholder="例如：新款提花针织面料">
    </div>
    <div class="cmsw-entry-field">
      <label for="cmsw-create-slug">URL 标识 <span class="muted">（小写字母、数字与连字符）</span></label>
      <input class="input" id="cmsw-create-slug" type="text" maxlength="60" placeholder="例如：new-jacquard-knit" autocomplete="off">
      <span class="cmsv-inline-hint" id="cmsw-create-route">访问路径：${esc(routePrefix)}…</span>
    </div>
    <div class="cmsv-notice">新条目会基于同集合中已有页面复制一份模板与文案，${liveCopy}创建后可在此修改内容字段，并前往页面装修完善正文与图片。已在页面装修中绑定集合区块的列表页（如首页产品区、博客列表）会自动收录新条目，无需手工加卡片；未绑定的静态列表可在页面装修 → 表单 →「集合区块（动态列表）」一键绑定。</div>
    <div class="cmsw-create-foot">
      <button type="button" class="btn btn-sm" data-create-close>取消</button>
      <button type="button" class="btn btn-primary btn-sm" id="cmsw-create-submit">创建条目</button>
    </div>
  </div>`;
  const close = () => { modal.remove(); document.removeEventListener('keydown', onKey); };
  const onKey = (event) => { if (event.key === 'Escape') close(); };
  const titleInput = modal.querySelector('#cmsw-create-title');
  const slugInput = modal.querySelector('#cmsw-create-slug');
  const routeHint = modal.querySelector('#cmsw-create-route');
  const submit = modal.querySelector('#cmsw-create-submit');
  const slugify = (value) => String(value || '').toLowerCase().trim().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
  let slugTouched = false;
  titleInput.addEventListener('input', () => {
    if (slugTouched) return;
    const auto = slugify(titleInput.value);
    if (auto) slugInput.value = auto;
    routeHint.textContent = '访问路径：' + routePrefix + (slugInput.value.trim() || '…');
  });
  slugInput.addEventListener('input', () => {
    slugTouched = true;
    slugInput.value = slugify(slugInput.value);
    routeHint.textContent = '访问路径：' + routePrefix + (slugInput.value.trim() || '…');
  });
  const doCreate = async () => {
    const title = titleInput.value.trim();
    const slug = slugInput.value.trim();
    if (!title) { state.ctx.notify.error('请填写标题'); titleInput.focus(); return; }
    if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug)) { state.ctx.notify.error('URL 标识只能包含小写字母、数字和连字符'); slugInput.focus(); return; }
    submit.disabled = true;
    try {
      const data = await state.ctx.api.post('/api/sitecreator/cms/content/entries', { collection, title, slug }, {
        query: { project: state.project }, loadingText: '创建条目中…',
      });
      if (!state.alive) return;
      close();
      state.ctx.notify.success('条目已创建：' + data.item.title);
      if (Array.isArray(data.item.fields)) {
        // 新条目已返回可直接编辑的详情；刷新列表与集合计数后加载编辑器。
      }
      view.list.q = '';
      view.list.page = 0;
      view.list.items = [];
      const search = view.host && view.host.querySelector('#cmsw-content-search');
      if (search) search.value = '';
      state.content = { collection, route: data.item.route };
      await fetchList(true);
      await loadEntry(data.item.route, { collection });
    } catch (err) {
      if (state.alive) state.ctx.notify.error('创建失败：' + errorText(err));
    } finally {
      submit.disabled = false;
    }
  };
  submit.addEventListener('click', () => { void doCreate(); });
  modal.addEventListener('click', (event) => {
    if (event.target === modal || event.target.closest('[data-create-close]')) close();
  });
  modal.addEventListener('keydown', (event) => { if (event.key === 'Enter' && event.target === titleInput) { event.preventDefault(); slugInput.focus(); } });
  document.addEventListener('keydown', onKey);
  document.body.appendChild(modal);
  setTimeout(() => { try { titleInput.focus(); } catch (err) { /* 忽略 */ } }, 0);
}

async function deleteCurrentEntry() {
  const entry = state.entry;
  if (!entry || !entry.deletable) return;
  if (!window.confirm(`确认删除条目“${entry.title}”？\n\n该条目的页面模板与内容将被移除，公开站点对应页面将下线；已绑定集合区块的列表页会自动移除其卡片，静态页面中手工添加的链接需在页面装修中同步调整。该操作不可恢复。`)) return;
  try {
    await state.ctx.api.del('/api/sitecreator/cms/content/entry', { query: { project: state.project, route: entry.route } });
    if (!state.alive) return;
    state.ctx.notify.success('条目已删除，公开站点已同步下线该页面');
    state.entry = null;
    state.entryDraft = null;
    state.entryVersion = 0;
    state.entryDirty = false;
    state.content.route = '';
    view.list = { items: [], total: 0, page: 1, pageSize: view.list.pageSize, loading: false, q: view.list.q };
    await fetchList(true);
    if (view.list.items.length) await loadEntry(view.list.items[0].route, { collection: activeCollectionKey() });
    else { syncUrl(); emitUiRefresh(); }
  } catch (err) {
    if (state.alive) state.ctx.notify.error('删除失败：' + errorText(err));
  }
}

function resetEntryDraftFromEntry() {
  const entry = state.entry;
  if (!entry) return;
  const fields = {};
  (Array.isArray(entry.fields) ? entry.fields : []).forEach((field) => { fields[field.key] = field.value || ''; });
  state.entryDraft = { title: entry.title || '', description: entry.description || '', fields };
  state.entryDirty = false;
}

async function openInVisualEditor() {
  if (!state.entry) return;
  if (state.entryDirty) {
    const choice = await askUnsavedChanges('当前条目有未保存修改，是否保存后再前往页面装修？');
    if (choice === 'cancel') return;
    if (choice === 'save') {
      const ok = await saveAll();
      if (!ok) return;
    } else if (choice === 'discard') {
      resetEntryDraftFromEntry();
      updateDirtyUI();
    }
  }
  const route = state.entry.route;
  if (state.standaloneData) {
    const params = new URLSearchParams({ project: state.project || '', route, view: 'visual' });
    window.location.href = '/sitecreator/cms?' + params.toString();
    return;
  }
  await loadPage(route, { updateURL: false });
  state.viewMode = 'visual';
  syncUrl();
  switchTab('pages');
}

function handleClick(event) {
  const host = view.host;
  if (!host || !host.contains(event.target)) return;
  const collection = event.target.closest('[data-content-collection]');
  if (collection) { void selectCollection(collection.dataset.contentCollection || ''); return; }
  const entry = event.target.closest('[data-content-entry]');
  if (entry) { void pickEntry(entry.dataset.contentEntry || ''); return; }
  if (event.target.closest('#cmsw-content-new')) { openCreateModal(); return; }
  const action = event.target.closest('[data-action]');
  if (!action || action.disabled) return;
  if (action.dataset.action === 'content-open-visual') { void openInVisualEditor(); return; }
  if (action.dataset.action === 'content-save') {
    void saveAll().then((ok) => { if (ok) void fetchList(false, view.list.page); });
    return;
  }
  if (action.dataset.action === 'content-page') {
    const page = Number(action.dataset.page || 1);
    if (page >= 1) void fetchList(false, page);
    return;
  }
  if (action.dataset.action === 'content-delete') { void deleteCurrentEntry(); }
}

function handleChange(event) {
  const target = event.target;
  if (target && target.id === 'cmsw-content-pagesize') {
    view.list.pageSize = Number(target.value || 12);
    void fetchList(true);
  }
}

function handleInput(event) {
  const target = event.target;
  if (!target || !view.host || !view.host.contains(target)) return;
  if (target.id === 'cmsw-content-search') {
    if (view.debounce) clearTimeout(view.debounce);
    view.debounce = setTimeout(() => { view.list.q = target.value.trim(); void fetchList(true); }, 220);
    return;
  }
  if (!state.entry || !state.entryDraft) return;
  if (target.id === 'cmsw-entry-title') {
    state.entryDraft.title = target.value;
    markEntryDirty();
    const heading = view.host.querySelector('#cmsw-entry-heading');
    if (heading) heading.textContent = target.value || '未命名条目';
    return;
  }
  if (target.id === 'cmsw-entry-desc') {
    state.entryDraft.description = target.value;
    markEntryDirty();
    return;
  }
  if (target.dataset && target.dataset.entryField) {
    state.entryDraft.fields[target.dataset.entryField] = target.value;
    markEntryDirty();
  }
}

export function mount(host) {
  view.host = host;
  host.innerHTML = shellHTML();
  host.addEventListener('click', handleClick);
  host.addEventListener('input', handleInput);
  host.addEventListener('change', handleChange);
  const off = onUiRefresh(() => render());
  render();
  return () => {
    off();
    if (view.debounce) clearTimeout(view.debounce);
    host.removeEventListener('click', handleClick);
    host.removeEventListener('input', handleInput);
    host.removeEventListener('change', handleChange);
    view.host = null;
  };
}
