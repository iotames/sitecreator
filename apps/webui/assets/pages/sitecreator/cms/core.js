/**
 * 站点装修工作台共享核心：状态、草稿/脏标记、保存编排、冲突处理、槽位与素材 API。
 * 所有域视图（页面装修 / 品牌与全局 / 素材库 / 站点设置）只通过本模块读写状态，不各自维护第二套状态机。
 */

export const state = {
  ctx: null,
  alive: false,
  tab: 'pages',
  project: '',
  sites: [],
  siteData: null,
  siteDraft: null,
  siteVersion: 0,
  siteDirty: false,
  pages: [],
  pageSearch: '',
  page: null,
  draft: null,
  pageVersion: 0,
  pageDirty: false,
  saving: false,
  conflict: '',
  locale: '',
  viewMode: 'visual',
  viewport: 'desktop',
  selectedKey: '',
  selectedSlotKey: '',
  blockSearch: '',
  slotSearch: '',
  slots: [],
  assets: [],
  canvasNonce: 0,
  revisions: [],
};

export const VIEWPORT_WIDTHS = { desktop: 1440, tablet: 768, mobile: 390 };

export function esc(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (char) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[char]));
}

export function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

export function errorText(err) {
  if (!err) return '未知错误';
  const details = err.details || {};
  const fields = details.fields && typeof details.fields === 'object' ? details.fields : null;
  if (fields) {
    const messages = [];
    Object.values(fields).forEach((value) => {
      (Array.isArray(value) ? value : [value]).forEach((item) => {
        const text = String(item || '').trim();
        if (text && !messages.includes(text)) messages.push(text);
      });
    });
    if (messages.length) return messages.join('；');
  }
  return err.message ? String(err.message) : String(err);
}

export function formatTime(value) {
  if (!value) return '—';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString();
}

export function previewHref(raw) {
  try {
    const url = new URL(raw);
    if (url.hostname === '127.0.0.1' || url.hostname === 'localhost') {
      url.hostname = window.location.hostname || '127.0.0.1';
    }
    return url.href;
  } catch (err) {
    return raw || '#';
  }
}

export function isWritable() {
  return !!(state.ctx && state.ctx.perm && state.ctx.perm.can('sitecreator.cms.write'));
}

export function defaultLocale() {
  const draft = state.siteDraft || {};
  return draft.default_locale || draft.language || 'en-US';
}

export function localeOptions() {
  const source = (state.siteDraft && Array.isArray(state.siteDraft.locales) ? state.siteDraft.locales : [])
    .filter((item) => item && item.enabled !== false && ['en-US', 'zh-CN'].includes(item.code));
  if (source.length) return source;
  return [{ code: 'en-US', label: 'English' }, { code: 'zh-CN', label: '简体中文' }];
}

export function localeLabel(code) {
  const found = localeOptions().find((item) => item.code === code);
  return found ? (found.label || code) : code;
}

export function pageByRoute(route) {
  return state.pages.find((item) => item.route === route) || null;
}

export function pageBlocks() {
  return state.draft && state.draft.mirror && Array.isArray(state.draft.mirror.text_blocks)
    ? state.draft.mirror.text_blocks : [];
}

export function siteBlocks() {
  return state.siteDraft && Array.isArray(state.siteDraft.mirror_blocks)
    ? state.siteDraft.mirror_blocks : [];
}

export function blockEntries() {
  const entries = [];
  pageBlocks().forEach((block) => entries.push({ block, scope: 'page' }));
  siteBlocks().forEach((block) => entries.push({ block, scope: 'site' }));
  return entries;
}

export function findBlock(key) {
  if (!key) return null;
  const pageIndex = pageBlocks().findIndex((block) => block.key === key);
  if (pageIndex >= 0) return { block: pageBlocks()[pageIndex], scope: 'page', index: pageIndex };
  const siteIndex = siteBlocks().findIndex((block) => block.key === key);
  if (siteIndex >= 0) return { block: siteBlocks()[siteIndex], scope: 'site', index: siteIndex };
  return null;
}

export function translationOf(block, locale) {
  if (!block || !block.translations || typeof block.translations !== 'object') return '';
  const value = block.translations[locale];
  return typeof value === 'string' ? value : '';
}

export function resolvedBlockValue(block) {
  if (!block) return '';
  if (state.locale && state.locale !== defaultLocale()) {
    const translated = translationOf(block, state.locale);
    if (translated.trim() !== '') return translated;
  }
  return typeof block.value === 'string' ? block.value : '';
}

export function isDirty() {
  return state.pageDirty || state.siteDirty;
}

const refreshHooks = new Set();

export function onUiRefresh(fn) {
  if (typeof fn !== 'function') return () => {};
  refreshHooks.add(fn);
  return () => refreshHooks.delete(fn);
}

export function emitUiRefresh() {
  refreshHooks.forEach((fn) => {
    try { fn(); } catch (err) { console.error('[sitecreator] 视图刷新失败', err); }
  });
}

export function markPageDirty() {
  state.pageDirty = true;
  updateDirtyUI();
}

export function markSiteDirty() {
  state.siteDirty = true;
  updateDirtyUI();
}

export function updateDirtyUI() {
  const ctx = state.ctx;
  if (!ctx || !ctx.el) return;
  const flag = ctx.el.querySelector('#cmsw-dirty');
  if (flag) flag.classList.toggle('cmsw-hidden', !isDirty());
  const save = ctx.el.querySelector('#cmsw-save');
  if (save) save.disabled = !isWritable() || state.saving || !isDirty();
  const discard = ctx.el.querySelector('#cmsw-discard');
  if (discard) discard.disabled = state.saving || !isDirty();
  const banner = ctx.el.querySelector('#cmsw-banner');
  if (banner) {
    banner.classList.toggle('cmsw-hidden', !state.conflict);
    if (state.conflict) {
      banner.innerHTML = `<span>${esc(state.conflict)}</span>
        <button type="button" class="btn btn-sm" data-cmsw-action="reload">重新加载最新内容</button>`;
    } else {
      banner.innerHTML = '';
    }
  }
}

export function renderChrome() {
  const ctx = state.ctx;
  if (!ctx || !ctx.el) return;
  const select = ctx.el.querySelector('#cmsw-site-select');
  if (select) {
    select.innerHTML = state.sites.map((site) =>
      `<option value="${esc(site.project_key)}"${site.project_key === state.project ? ' selected' : ''}>${esc(site.name)} · ${esc(site.project_key)}</option>`).join('');
    select.disabled = state.sites.length <= 1;
  }
  ctx.el.querySelectorAll('[data-cmsw-tab]').forEach((button) => {
    const active = button.dataset.cmswTab === state.tab;
    button.classList.toggle('active', active);
    button.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  const link = ctx.el.querySelector('#cmsw-open-site');
  if (link) {
    const raw = (state.siteData && state.siteData.preview_url) || '';
    link.href = previewHref(raw);
    link.classList.toggle('cmsw-hidden', !raw);
  }
  updateDirtyUI();
}

export function syncUrl() {
  const params = new URLSearchParams();
  if (state.tab && state.tab !== 'pages') params.set('tab', state.tab);
  if (state.project) params.set('project', state.project);
  if (state.tab === 'pages') {
    if (state.page) params.set('route', state.page.route);
    if (state.viewMode && state.viewMode !== 'visual') params.set('view', state.viewMode);
  }
  if (state.tab === 'assets' || state.tab === 'brand') {
    if (state.locale && state.locale !== defaultLocale()) params.set('locale', state.locale);
  }
  const query = params.toString();
  window.history.replaceState(null, '', '/sitecreator/cms' + (query ? '?' + query : ''));
}

function handleError(err, fallback) {
  const message = errorText(err);
  if (err && err.status === 409) {
    state.conflict = '保存冲突：内容已被其他人更新，当前修改尚未保存。请重新加载最新内容后再编辑。';
    updateDirtyUI();
    state.ctx.notify.error('保存冲突：内容已被其他人更新');
    return;
  }
  state.ctx.notify.error(fallback + '：' + message);
}

export async function saveAll() {
  if (state.saving || !isWritable() || !isDirty()) return false;
  state.saving = true;
  state.conflict = '';
  updateDirtyUI();
  const saved = [];
  try {
    if (state.siteDirty && state.siteDraft) {
      const data = await state.ctx.api.put('/api/sitecreator/cms/site', {
        base_version: state.siteVersion,
        document: state.siteDraft,
      }, { query: { project: state.project } });
      if (!state.alive) return false;
      state.siteData = data.item;
      state.siteVersion = data.item.version;
      state.siteDraft = clone(data.item.document);
      state.siteDirty = false;
      const summary = state.sites.find((item) => item.project_key === state.project);
      if (summary) Object.assign(summary, { name: data.item.name, version: data.item.version });
      saved.push(data.preview_updated ? '站点设置已保存并同步公开站点' : '站点设置已保存');
    }
    if (state.pageDirty && state.page && state.draft) {
      const data = await state.ctx.api.put('/api/sitecreator/cms/page', {
        base_version: state.pageVersion,
        document: state.draft,
      }, { query: { project: state.project, route: state.page.route } });
      if (!state.alive) return false;
      state.page = data.item;
      state.pageVersion = data.item.version;
      state.draft = clone(data.item.document);
      state.pageDirty = false;
      updatePageSummary(data.item);
      saved.push(data.preview_updated ? '页面已保存，公开站点与静态预览已同步' : '页面已保存，公开站点已更新');
    }
    state.ctx.notify.success(saved.join('；') || '已保存');
    state.canvasNonce += 1;
    return true;
  } catch (err) {
    if (!state.alive) return false;
    const prefix = saved.length ? saved.join('；') + '；' : '';
    handleError(err, prefix + '保存失败');
    if (saved.length) emitUiRefresh();
    return false;
  } finally {
    state.saving = false;
    updateDirtyUI();
    if (state.alive) emitUiRefresh();
  }
}

export function updatePageSummary(item) {
  const index = state.pages.findIndex((page) => page.route === item.route);
  if (index < 0) return;
  state.pages[index] = Object.assign({}, state.pages[index], {
    title: item.title, template: item.template, version: item.version,
    updated_at: item.updated_at, updated_by: item.updated_by,
  });
}

export async function loadSlots() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/asset-slots', { query: { project: state.project }, silent: true });
    if (!state.alive) return;
    state.slots = Array.isArray(data.items) ? data.items : [];
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取图片槽位失败：' + errorText(err));
  }
}

export async function loadAssets() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/assets', { query: { project: state.project }, silent: true });
    if (!state.alive) return;
    state.assets = Array.isArray(data.items) ? data.items : [];
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取素材库失败：' + errorText(err));
  }
}

export async function applySlotBinding(slotKey, assetId) {
  if (!isWritable()) return null;
  try {
    const data = await state.ctx.api.put('/api/sitecreator/cms/asset-slots', {
      slot_key: slotKey,
      asset_id: assetId || 0,
    }, { query: { project: state.project } });
    if (!state.alive) return null;
    state.siteData = data.item;
    state.siteVersion = data.item.version;
    if (state.siteDirty && state.siteDraft) {
      state.siteDraft.asset_slots = clone(data.item.document.asset_slots || {});
    } else {
      state.siteDraft = clone(data.item.document);
    }
    if (Array.isArray(data.slots)) state.slots = data.slots;
    state.canvasNonce += 1;
    state.conflict = '';
    state.ctx.notify.success(assetId ? '图片已替换，公开站点与预览同步生效' : '已恢复原始图片');
    await loadAssets();
    emitUiRefresh();
    return data;
  } catch (err) {
    if (state.alive) handleError(err, '替换图片失败');
    return null;
  }
}

export async function uploadAsset(file) {
  if (!isWritable() || !file) return null;
  const form = new FormData();
  form.append('file', file, file.name || 'image');
  try {
    const data = await state.ctx.api.post('/api/sitecreator/cms/assets', form, {
      query: { project: state.project }, timeout: 60000, loadingText: '上传图片中…',
    });
    if (!state.alive) return null;
    state.ctx.notify.success(data.created ? '素材已上传：' + data.item.filename : '相同图片已存在，已复用素材：' + data.item.filename);
    await Promise.all([loadAssets(), loadSlots()]);
    emitUiRefresh();
    return data.item;
  } catch (err) {
    if (state.alive) state.ctx.notify.error('上传失败：' + errorText(err));
    return null;
  }
}

export async function deleteAsset(id) {
  if (!isWritable()) return false;
  try {
    await state.ctx.api.del(`/api/sitecreator/cms/assets/${id}`, { query: { project: state.project } });
    if (!state.alive) return false;
    state.ctx.notify.success('素材已删除');
    await loadAssets();
    emitUiRefresh();
    return true;
  } catch (err) {
    if (state.alive) state.ctx.notify.error('删除素材失败：' + errorText(err));
    return false;
  }
}

export async function loadPage(route, options) {
  const opts = options || {};
  if (!route) return;
  try {
    const pageData = await state.ctx.api.get('/api/sitecreator/cms/page', {
      query: { project: state.project, route }, loadingText: '读取页面内容…',
    });
    if (!state.alive) return;
    state.page = pageData;
    state.pageVersion = pageData.version;
    state.draft = clone(pageData.document);
    state.pageDirty = false;
    state.selectedKey = '';
    state.selectedSlotKey = '';
    state.revisions = Array.isArray(pageData.revisions) ? pageData.revisions : [];
    state.canvasNonce += 1;
    if (opts.updateURL !== false) syncUrl();
    emitUiRefresh();
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取页面失败：' + errorText(err));
  }
}

export async function selectSite(project, options) {
  const opts = options || {};
  state.project = project;
  try {
    const [siteData, pagesData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project }, loadingText: '读取站点内容…' }),
      state.ctx.api.get('/api/sitecreator/cms/pages', { query: { project } }),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = clone(siteData.document);
    state.siteDirty = false;
    state.conflict = '';
    state.pages = Array.isArray(pagesData.items) ? pagesData.items : [];
    const options2 = localeOptions();
    const requestedLocale = opts.locale || new URLSearchParams(window.location.search).get('locale') || '';
    state.locale = options2.some((item) => item.code === requestedLocale) ? requestedLocale : defaultLocale();
    if (!options2.some((item) => item.code === state.locale)) state.locale = options2[0] ? options2[0].code : 'en-US';
    state.page = null;
    state.draft = null;
    state.pageDirty = false;
    let route = opts.route && pageByRoute(opts.route) ? opts.route : '';
    if (!route) route = pageByRoute('/') ? '/' : (state.pages[0] ? state.pages[0].route : '');
    if (route) await loadPage(route, { updateURL: false });
    await Promise.all([loadSlots(), loadAssets()]);
    syncUrl();
    renderChrome();
    emitUiRefresh();
  } catch (err) {
    if (state.alive) state.ctx.notify.error('加载站点失败：' + errorText(err));
  }
}

export async function loadSites() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/sites', { loadingText: '读取站点列表…' });
    if (!state.alive) return;
    state.sites = Array.isArray(data.items) ? data.items : [];
    renderChrome();
    if (!state.sites.length) {
      emitUiRefresh();
      return;
    }
    const params = new URLSearchParams(window.location.search);
    const requested = params.get('project');
    const selected = state.sites.find((item) => item.project_key === requested) || state.sites[0];
    await selectSite(selected.project_key, { route: params.get('route') || '' });
  } catch (err) {
    if (state.alive) state.ctx.notify.error('加载站点列表失败：' + errorText(err));
  }
}

export async function reloadFromServer() {
  try {
    const [siteData, pageData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project: state.project } }),
      state.page
        ? state.ctx.api.get('/api/sitecreator/cms/page', { query: { project: state.project, route: state.page.route } })
        : Promise.resolve(null),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = clone(siteData.document);
    state.siteDirty = false;
    if (pageData) {
      state.page = pageData;
      state.pageVersion = pageData.version;
      state.draft = clone(pageData.document);
      state.pageDirty = false;
    }
    state.conflict = '';
    state.selectedKey = '';
    state.selectedSlotKey = '';
    state.canvasNonce += 1;
    await Promise.all([loadSlots(), loadAssets()]);
    renderChrome();
    emitUiRefresh();
    state.ctx.notify.success('已重新加载最新内容');
  } catch (err) {
    if (state.alive) state.ctx.notify.error('重新加载失败：' + errorText(err));
  }
}

export async function discardAll() {
  if (!isDirty() || state.saving) return;
  if (!window.confirm('确定放弃所有未保存修改，恢复为已发布内容吗？')) return;
  await reloadFromServer();
}

export async function restorePageRevision(version) {
  if (!state.page || !version || !isWritable()) return;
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
    state.pageDirty = false;
    updatePageSummary(data.item);
    state.canvasNonce += 1;
    state.ctx.notify.success('已恢复到 v' + version + '，并生成新版本 v' + data.item.version);
    emitUiRefresh();
  } catch (err) {
    if (state.alive) handleError(err, '恢复历史版本失败');
  }
}

export async function loadRevisions() {
  if (!state.page) return;
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/page/revisions', {
      query: { project: state.project, route: state.page.route }, silent: true,
    });
    if (!state.alive) return;
    state.revisions = Array.isArray(data.items) ? data.items : [];
  } catch (err) {
    state.revisions = [];
  }
}

/** 打开素材库选择弹层，返回选中的素材 ID（取消返回 null）。 */
export function openAssetPicker() {
  return new Promise((resolve) => {
    const modal = document.createElement('div');
    modal.className = 'cmsw-modal-mask';
    modal.setAttribute('role', 'dialog');
    modal.setAttribute('aria-modal', 'true');
    modal.setAttribute('aria-label', '从素材库选择图片');
    const items = state.assets.map((asset) => {
      const preview = String(asset.url || '').replace('/static/', '/api/sitecreator/cms/preview/static/');
      return `<button type="button" class="cmsw-asset-pick" data-asset-id="${esc(asset.id)}">
        <img src="${esc(preview)}" alt="${esc(asset.filename)}">
        <span>${esc(asset.filename)}</span>
        <small>${esc(asset.width)}×${esc(asset.height)} · ${Math.max(1, Math.round(asset.size / 1024))} KB</small>
      </button>`;
    }).join('');
    modal.innerHTML = `<div class="card cmsw-modal">
      <div class="cms-panel-head"><strong>从素材库选择图片</strong><button type="button" class="btn btn-sm" data-pick-close>关闭</button></div>
      ${items || '<div class="cmsv-empty">素材库还是空的，请先在“素材库”中上传图片。</div>'}
    </div>`;
    const close = (value) => {
      modal.remove();
      document.removeEventListener('keydown', onKey);
      resolve(value);
    };
    const onKey = (event) => { if (event.key === 'Escape') close(null); };
    modal.addEventListener('click', (event) => {
      if (event.target === modal || event.target.closest('[data-pick-close]')) { close(null); return; }
      const pick = event.target.closest('[data-asset-id]');
      if (pick) close(Number(pick.dataset.assetId));
    });
    document.addEventListener('keydown', onKey);
    document.body.appendChild(modal);
  });
}
