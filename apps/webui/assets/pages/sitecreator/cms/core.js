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
  templateGroups: [],
  components: [],
  sections: [],
  componentsLoaded: false,
  assets: [],
  assetsTotal: 0,
  collections: [],
  content: { collection: '', route: '' },
  entry: null,
  entryDraft: null,
  entryVersion: 0,
  entryDirty: false,
  entryRoute: '',
  pendingContent: null,
  urlIntent: { project: '', route: '', locale: '' },
  switchTabImpl: null,
  basePath: '/sitecreator/cms',
  standaloneData: false,
  canvasNonce: 0,
  revisions: [],
  extraDirtyCheck: null,
  beforeSaveCheck: null,
  afterReload: null,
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

const LOCALE_LABELS = { 'en-US': 'English', 'zh-CN': '简体中文' };

export function releaseApprovalEnabled() {
  return !!(state.siteData && state.siteData.release_approval_enabled === true);
}

export function saveButtonLabel() {
  return releaseApprovalEnabled() ? '保存草稿' : '保存并生效';
}

export function enabledLocaleCodes() {
  const raw = state.siteData && Array.isArray(state.siteData.enabled_locales) ? state.siteData.enabled_locales : [];
  const codes = [];
  raw.forEach((item) => {
    const code = String(item || '').trim();
    if (LOCALE_LABELS[code] && !codes.includes(code)) codes.push(code);
  });
  return codes.length ? codes : ['en-US'];
}

export function hasMultipleLocales() {
  return enabledLocaleCodes().length > 1;
}

export function defaultLocale() {
  const allowed = enabledLocaleCodes();
  const draft = state.siteDraft || {};
  const declared = draft.default_locale || draft.language || '';
  return allowed.includes(declared) ? declared : allowed[0];
}

export function localeOptions() {
  const draft = state.siteDraft || {};
  const configured = new Map((Array.isArray(draft.locales) ? draft.locales : [])
    .filter((item) => item && item.code).map((item) => [item.code, item]));
  return enabledLocaleCodes().map((code) => {
    const found = configured.get(code) || {};
    return { code, label: found.label || LOCALE_LABELS[code], short_label: found.short_label || '' };
  });
}

// normalizeSiteLocales 按当前允许语言集合归一化站点文档：允许语言置为启用，
// 其余语言保留原配置但置为停用，默认语言不在允许集合时回退为第一个允许语言。
export function normalizeSiteLocales(draft) {
  if (!draft || typeof draft !== 'object') return draft;
  const allowed = enabledLocaleCodes();
  const existing = new Map((Array.isArray(draft.locales) ? draft.locales : [])
    .filter((item) => item && item.code).map((item) => [item.code, item]));
  const locales = allowed.map((code) => {
    const base = existing.get(code) || {};
    return Object.assign({}, base, {
      code,
      label: base.label || LOCALE_LABELS[code],
      short_label: base.short_label || '',
      enabled: true,
    });
  });
  existing.forEach((item, code) => {
    if (!allowed.includes(code)) locales.push(Object.assign({}, item, { enabled: false }));
  });
  draft.locales = locales;
  if (!allowed.includes(draft.default_locale)) draft.default_locale = allowed[0];
  draft.language = draft.default_locale;
  return draft;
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

export function mirrorTextDigest(key) {
  const raw = String(key || '');
  const index = raw.lastIndexOf(':');
  if (index < 0) return '';
  const digest = raw.slice(index + 1);
  return /^[0-9a-f]{10}$/.test(digest) ? digest : '';
}

export function pageBlockOverridden(block) {
  if (!block) return false;
  if (String(block.value == null ? '' : block.value) !== String(block.original == null ? '' : block.original)) return true;
  const translations = block.translations && typeof block.translations === 'object' ? block.translations : {};
  return Object.values(translations).some((value) => {
    const text = String(value == null ? '' : value);
    return text.trim() !== '' && text !== String(block.original == null ? '' : block.original);
  });
}

export function templateGroupForCurrentPage() {
  const summary = state.page ? pageByRoute(state.page.route) : null;
  const collection = (state.draft && state.draft.collection) || (state.page && state.page.collection) || (summary && summary.collection) || '';
  if (!collection) return null;
  return (state.templateGroups || []).find((group) => group.collection === collection) || null;
}

export function templateTextForBlock(block) {
  const group = templateGroupForCurrentPage();
  const digest = mirrorTextDigest(block && block.key);
  if (!group || !digest) return null;
  return (group.text_blocks || []).find((item) => item.key === digest) || null;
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
  if (!pageBlockOverridden(block)) {
    const shared = templateTextForBlock(block);
    if (shared) {
      if (state.locale && state.locale !== defaultLocale()) {
        const translated = shared.translations && shared.translations[state.locale];
        if (typeof translated === 'string' && translated.trim() !== '') return translated;
      }
      return typeof shared.value === 'string' ? shared.value : '';
    }
  }
  return typeof block.value === 'string' ? block.value : '';
}

export function isDirty() {
  return state.pageDirty || state.siteDirty || state.entryDirty;
}

export function extraDirty() {
  return typeof state.extraDirtyCheck === 'function' ? !!state.extraDirtyCheck() : false;
}

export function anyDirty() {
  return isDirty() || extraDirty();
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

export function markEntryDirty() {
  state.entryDirty = true;
  updateDirtyUI();
}

export function switchTab(tab) {
  if (typeof state.switchTabImpl === 'function') state.switchTabImpl(tab);
}

export function openContentEntry(route) {
  const summary = pageByRoute(route);
  const params = new URLSearchParams();
  if (state.project) params.set('project', state.project);
  if (summary && summary.collection) params.set('collection', summary.collection);
  if (route) params.set('entry', route);
  window.location.href = '/sitecreator/data' + (params.toString() ? '?' + params.toString() : '');
}

export function openContentCollection(collection) {
  const params = new URLSearchParams();
  if (state.project) params.set('project', state.project);
  if (collection) params.set('collection', collection);
  window.location.href = '/sitecreator/data' + (params.toString() ? '?' + params.toString() : '');
}

export function updateDirtyUI() {
  const ctx = state.ctx;
  if (!ctx || !ctx.el) return;
  const dirty = isDirty();
  const extra = extraDirty();
  const flag = ctx.el.querySelector('#cmsw-dirty');
  if (flag) flag.classList.toggle('cmsw-hidden', !dirty && !extra);
  const save = ctx.el.querySelector('#cmsw-save');
  if (save) {
    save.disabled = !isWritable() || state.saving || !dirty;
    save.textContent = saveButtonLabel();
    save.title = releaseApprovalEnabled()
      ? '保存到工作区草稿，发布审批通过后上线'
      : '保存后立即生效于公开站点';
  }
  const contentSave = ctx.el.querySelector('[data-action="content-save"]');
  if (contentSave) {
    contentSave.disabled = !isWritable() || state.saving || !state.entryDirty;
    contentSave.textContent = saveButtonLabel();
    contentSave.title = releaseApprovalEnabled()
      ? '保存到工作区草稿，发布审批通过后上线'
      : '保存后立即生效于公开站点';
  }
  const discard = ctx.el.querySelector('#cmsw-discard');
  if (discard) discard.disabled = state.saving || (!dirty && !extra);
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
  const pick = ctx.el.querySelector('#cmsw-site-pick');
  const staticSite = ctx.el.querySelector('#cmsw-site-static');
  const currentSite = state.sites.find((site) => site.project_key === state.project) || state.sites[0] || null;
  const multiSite = state.sites.length > 1;
  if (select) {
    select.innerHTML = state.sites.map((site) =>
      `<option value="${esc(site.project_key)}"${site.project_key === state.project ? ' selected' : ''}>${esc(site.name)} · ${esc(site.project_key)}</option>`).join('');
    select.disabled = state.sites.length <= 1;
  }
  if (pick) pick.classList.toggle('cmsw-hidden', !multiSite);
  if (staticSite) {
    staticSite.classList.toggle('cmsw-hidden', !(state.sites.length === 1 && currentSite));
    staticSite.textContent = currentSite ? `站点：${currentSite.name || currentSite.project_key}` : '';
  }
  const readonly = ctx.el.querySelector('#cmsw-readonly');
  if (readonly) readonly.classList.toggle('cmsw-hidden', isWritable());
  ctx.el.querySelectorAll('[data-cmsw-tab]').forEach((button) => {
    const hidden = button.dataset.cmswTab === 'publish' && !releaseApprovalEnabled();
    button.hidden = hidden;
    button.classList.toggle('cmsw-hidden', hidden);
    const active = button.dataset.cmswTab === state.tab;
    button.classList.toggle('active', active);
    button.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  if (state.tab === 'publish' && !releaseApprovalEnabled() && state.switchTabImpl) {
    state.switchTabImpl('pages');
    return;
  }
  const link = ctx.el.querySelector('#cmsw-open-site');
  if (link) {
    const raw = (state.siteData && state.siteData.preview_url) || '';
    link.href = previewHref(raw);
    link.classList.toggle('cmsw-hidden', !raw);
    link.textContent = '查看公开站点';
    link.title = releaseApprovalEnabled()
      ? (state.siteData && state.siteData.active_release
        ? '打开公开站点（当前显示已发布版本，未发布的工作区修改不会显示）'
        : '打开公开站点（尚未发布正式版本，当前直接显示工作区内容）')
      : '打开公开站点（当前保存即生效）';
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
  if (state.tab === 'content') {
    if (state.content.collection) params.set('collection', state.content.collection);
    if (state.content.route) params.set('entry', state.content.route);
  }
  const query = params.toString();
  window.history.replaceState(null, '', (state.basePath || '/sitecreator/cms') + (query ? '?' + query : ''));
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
  if (typeof state.beforeSaveCheck === 'function' && state.beforeSaveCheck()) return false;
  state.saving = true;
  state.conflict = '';
  updateDirtyUI();
  const saved = [];
  const draftLabel = releaseApprovalEnabled() ? '草稿已保存' : '已保存';
  try {
    if (state.siteDirty && state.siteDraft) {
      const data = await state.ctx.api.put('/api/sitecreator/cms/site', {
        base_version: state.siteVersion,
        document: state.siteDraft,
      }, { query: { project: state.project } });
      if (!state.alive) return false;
      state.siteData = data.item;
      state.siteVersion = data.item.version;
      state.siteDraft = normalizeSiteLocales(clone(data.item.document));
      state.siteDirty = false;
      const summary = state.sites.find((item) => item.project_key === state.project);
      if (summary) Object.assign(summary, { name: data.item.name, version: data.item.version });
      saved.push('站点设置' + draftLabel);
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
      saved.push('页面' + draftLabel);
    }
    if (state.entryDirty && state.entry && state.entryDraft) {
      const data = await state.ctx.api.put('/api/sitecreator/cms/content/entry', {
        base_version: state.entryVersion,
        title: state.entryDraft.title,
        description: state.entryDraft.description,
        fields: state.entryDraft.fields || {},
      }, { query: { project: state.project, route: state.entry.route } });
      if (!state.alive) return false;
      applyEntryPayload(data.item);
      state.entryDirty = false;
      updatePageSummary(data.item);
      saved.push('内容条目' + draftLabel);
    }
    state.ctx.notify.success((saved.join('；') || '已保存') + publishHint());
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

function publishHint() {
  if (!releaseApprovalEnabled()) {
    return '；已即时生效于公开站点';
  }
  if (state.siteData && state.siteData.active_release) {
    return '；公开站点仍渲染已发布版本，需在“发布与审批”中提交并审批';
  }
  return '；当前尚未发布正式版本，公开站点直接渲染工作区草稿';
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
    const data = await state.ctx.api.get('/api/sitecreator/cms/assets', { query: { project: state.project, page: 1, page_size: 60 }, silent: true });
    if (!state.alive) return;
    state.assets = Array.isArray(data.items) ? data.items : [];
    state.assetsTotal = Number(data.total || state.assets.length);
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取素材库失败：' + errorText(err));
  }
}

export async function loadTemplateGroups() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/template-groups', { query: { project: state.project }, silent: true });
    if (!state.alive) return;
    state.templateGroups = Array.isArray(data.items) ? data.items : [];
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取模板组失败：' + errorText(err));
  }
}

export async function loadComponents() {
  if (state.componentsLoaded) return;
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/components', { query: { project: state.project }, silent: true });
    if (!state.alive) return;
    state.components = Array.isArray(data.components) ? data.components : [];
    state.sections = Array.isArray(data.sections) ? data.sections : [];
    state.componentsLoaded = true;
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取组件目录失败：' + errorText(err));
  }
}

function applyEntryPayload(item) {
  state.entry = item;
  state.entryVersion = item.version;
  state.entryRoute = item.route;
  state.entryCollection = item.collection || '';
  const fields = {};
  (Array.isArray(item.fields) ? item.fields : []).forEach((field) => { fields[field.key] = field.value || ''; });
  state.entryDraft = { title: item.title || '', description: item.description || '', fields };
  state.content = { collection: item.collection || '', route: item.route };
}

export async function loadEntry(route, options) {
  const opts = options || {};
  if (!route) return null;
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/content/entry', {
      query: { project: state.project, route }, loadingText: '读取内容条目…',
    });
    if (!state.alive) return null;
    applyEntryPayload(data.item);
    state.entryDirty = false;
    if (opts.collection) state.content.collection = opts.collection;
    if (opts.updateURL !== false) syncUrl();
    emitUiRefresh();
    return data.item;
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取内容条目失败：' + errorText(err));
    return null;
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
      state.siteDraft = normalizeSiteLocales(clone(data.item.document));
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
    const [siteData, pagesData, collectionsData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project }, loadingText: '读取站点内容…' }),
      state.ctx.api.get('/api/sitecreator/cms/pages', { query: { project } }),
      state.ctx.api.get('/api/sitecreator/cms/content/collections', { query: { project }, silent: true }),
      loadComponents(),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = normalizeSiteLocales(clone(siteData.document));
    state.siteDirty = false;
    state.conflict = '';
    state.pages = Array.isArray(pagesData.items) ? pagesData.items : [];
    state.collections = Array.isArray(collectionsData.items) ? collectionsData.items : [];
    state.entry = null;
    state.entryDraft = null;
    state.entryVersion = 0;
    state.entryDirty = false;
    state.entryRoute = '';
    state.content = { collection: '', route: '' };
    const options2 = localeOptions();
    const requestedLocale = opts.locale || state.urlIntent.locale || new URLSearchParams(window.location.search).get('locale') || '';
    state.locale = options2.some((item) => item.code === requestedLocale) ? requestedLocale : defaultLocale();
    if (!options2.some((item) => item.code === state.locale)) state.locale = options2[0] ? options2[0].code : 'en-US';
    state.page = null;
    state.draft = null;
    state.pageDirty = false;
    let route = opts.route && pageByRoute(opts.route) ? opts.route : '';
    if (!route) route = pageByRoute('/') ? '/' : (state.pages[0] ? state.pages[0].route : '');
    if (route) await loadPage(route, { updateURL: false });
    await Promise.all([loadSlots(), loadAssets(), loadTemplateGroups()]);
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
    const requested = state.urlIntent.project || params.get('project');
    const selected = state.sites.find((item) => item.project_key === requested) || state.sites[0];
    await selectSite(selected.project_key, { route: state.urlIntent.route || params.get('route') || '' });
  } catch (err) {
    if (state.alive) state.ctx.notify.error('加载站点列表失败：' + errorText(err));
  }
}

export async function reloadFromServer() {
  if (extraDirty() && !window.confirm('当前有未应用的模板设置或高级 JSON 修改，重新加载会放弃这些修改，确定继续吗？')) return;
  try {
    const entryRoute = state.entry ? state.entry.route : '';
    const [siteData, pageData, entryData] = await Promise.all([
      state.ctx.api.get('/api/sitecreator/cms/site', { query: { project: state.project } }),
      state.page
        ? state.ctx.api.get('/api/sitecreator/cms/page', { query: { project: state.project, route: state.page.route } })
        : Promise.resolve(null),
      entryRoute
        ? state.ctx.api.get('/api/sitecreator/cms/content/entry', { query: { project: state.project, route: entryRoute } })
        : Promise.resolve(null),
    ]);
    if (!state.alive) return;
    state.siteData = siteData;
    state.siteVersion = siteData.version;
    state.siteDraft = normalizeSiteLocales(clone(siteData.document));
    state.siteDirty = false;
    if (pageData) {
      state.page = pageData;
      state.pageVersion = pageData.version;
      state.draft = clone(pageData.document);
      state.pageDirty = false;
    }
    if (entryData && entryData.item) {
      applyEntryPayload(entryData.item);
      state.entryDirty = false;
    }
    state.conflict = '';
    state.selectedKey = '';
    state.selectedSlotKey = '';
    state.canvasNonce += 1;
    if (typeof state.afterReload === 'function') state.afterReload();
    await Promise.all([loadSlots(), loadAssets(), loadTemplateGroups()]);
    renderChrome();
    emitUiRefresh();
    state.ctx.notify.success('已重新加载最新内容');
  } catch (err) {
    if (state.alive) state.ctx.notify.error('重新加载失败：' + errorText(err));
  }
}

export async function discardAll() {
  if ((!isDirty() && !extraDirty()) || state.saving) return;
  const suffix = releaseApprovalEnabled() ? '草稿' : '内容';
  if (!window.confirm(`确定放弃所有未保存修改，恢复为服务器上的当前${suffix}吗？`)) return;
  if (extraDirty() && typeof state.afterReload === 'function') state.afterReload();
  await reloadFromServer();
}

/**
 * 未保存修改离开确认：返回 save / discard / cancel。
 * 用于跨入口跳转（如页面装修 ↔ 数据管理）时避免只报错、强迫用户手动二次操作。
 */
export function askUnsavedChanges(text) {
  return new Promise((resolve) => {
    const modal = document.createElement('div');
    modal.className = 'cmsw-modal-mask';
    modal.setAttribute('role', 'dialog');
    modal.setAttribute('aria-modal', 'true');
    modal.setAttribute('aria-label', '有未保存的修改');
    modal.innerHTML = `<div class="card cmsw-modal cmsw-confirm-modal">
      <div class="cms-panel-head"><strong>有未保存的修改</strong></div>
      <p class="muted">${esc(text || '当前修改尚未保存，请选择接下来的操作。')}</p>
      <div class="cmsw-confirm-actions">
        <button type="button" class="btn btn-sm" data-choice="cancel">取消</button>
        <button type="button" class="btn btn-sm cmsw-danger" data-choice="discard">放弃修改并继续</button>
        <button type="button" class="btn btn-primary btn-sm" data-choice="save">保存并继续</button>
      </div>
    </div>`;
    let closed = false;
    const close = (choice) => {
      if (closed) return;
      closed = true;
      modal.remove();
      document.removeEventListener('keydown', onKey);
      resolve(choice);
    };
    const onKey = (event) => { if (event.key === 'Escape') close('cancel'); };
    modal.addEventListener('click', (event) => {
      if (event.target === modal) { close('cancel'); return; }
      const button = event.target.closest('[data-choice]');
      if (button) close(button.dataset.choice || 'cancel');
    });
    document.addEventListener('keydown', onKey);
    document.body.appendChild(modal);
    const primary = modal.querySelector('[data-choice="save"]');
    if (primary) primary.focus();
  });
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

/**
 * 统一素材选择器：服务端搜索、引用筛选、排序、分页加载、键盘导航与弹窗内上传。
 * 返回选中的素材 ID（取消返回 null）；options.currentAssetId 标记当前已绑定素材。
 */
export function openAssetPicker(options) {
  const opts = options || {};
  const currentId = Number(opts.currentAssetId || 0);
  return new Promise((resolve) => {
    const modal = document.createElement('div');
    modal.className = 'cmsw-modal-mask';
    modal.setAttribute('role', 'dialog');
    modal.setAttribute('aria-modal', 'true');
    modal.setAttribute('aria-label', '从素材库选择图片');
    modal.innerHTML = `<div class="card cmsw-modal cmsw-picker">
      <div class="cms-panel-head cmsw-picker-head">
        <strong>从素材库选择图片</strong>
        <span id="cmsw-picker-count" class="muted"></span>
        <button type="button" class="btn btn-sm" data-pick-close>关闭</button>
      </div>
      <div class="cmsw-picker-toolbar">
        <input id="cmsw-picker-search" class="input" type="search" placeholder="搜索文件名或素材编号…" autocomplete="off" aria-label="搜索素材">
        <select id="cmsw-picker-usage" class="select" aria-label="按使用情况筛选">
          <option value="">全部素材</option>
          <option value="used">已被页面使用</option>
          <option value="unused">未被使用</option>
        </select>
        <select id="cmsw-picker-sort" class="select" aria-label="排序方式">
          <option value="recent">最近上传</option>
          <option value="name">按文件名</option>
          <option value="size">按文件大小</option>
        </select>
        <label class="btn btn-primary btn-sm cmsw-upload-btn">上传新图片
          <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" id="cmsw-picker-upload">
        </label>
      </div>
      <div id="cmsw-picker-grid" class="cmsw-asset-grid cmsw-picker-grid" role="listbox" aria-label="素材列表"></div>
      <div class="cmsw-picker-foot">
        <span id="cmsw-picker-status" class="muted" role="status"></span>
        <button type="button" class="btn btn-sm" id="cmsw-picker-more">加载更多</button>
      </div>
    </div>`;
    const $ = (selector) => modal.querySelector(selector);
    const grid = $('#cmsw-picker-grid');
    const searchInput = $('#cmsw-picker-search');
    const usageSelect = $('#cmsw-picker-usage');
    const sortSelect = $('#cmsw-picker-sort');
    const statusEl = $('#cmsw-picker-status');
    const moreBtn = $('#cmsw-picker-more');
    const countEl = $('#cmsw-picker-count');
    const pageSize = 24;
    const picker = { items: [], total: 0, page: 0, loading: false, keyword: '', usage: '', sort: 'recent', activeIndex: -1 };
    let debounce = null;
    let closed = false;
    const close = (value) => {
      if (closed) return;
      closed = true;
      if (debounce) clearTimeout(debounce);
      modal.remove();
      document.removeEventListener('keydown', onKey);
      resolve(value);
    };
    const previewURL = (asset) => String(asset.url || '').replace('/static/', '/api/sitecreator/cms/preview/static/');
    const hasMore = () => picker.items.length < picker.total;
    const cardHTML = (asset, index) => {
      const used = Number(asset.slot_count || 0);
      const selected = Number(asset.id) === currentId;
      return `<button type="button" class="cmsw-asset-pick${selected ? ' is-current' : ''}${index === picker.activeIndex ? ' is-active' : ''}" role="option" aria-selected="${index === picker.activeIndex ? 'true' : 'false'}" data-asset-id="${esc(asset.id)}" data-pick-index="${index}">
        <img src="${esc(previewURL(asset))}" alt="${esc(asset.filename)}" loading="lazy">
        <span>${esc(asset.filename)}</span>
        <small>${esc(asset.width)}×${esc(asset.height)} · ${Math.max(1, Math.round(asset.size / 1024))} KB${used ? ' · 已用 ' + used + ' 处' : ''}${selected ? ' · 当前使用' : ''}</small>
      </button>`;
    };
    const renderGrid = () => {
      grid.innerHTML = picker.items.length
        ? picker.items.map(cardHTML).join('')
        : `<div class="cmsv-empty">${picker.keyword || picker.usage ? '没有匹配的素材，试试其他关键词或筛选条件。' : '素材库还是空的，可直接点击“上传新图片”，上传后会自动纳入素材库并选中。'}</div>`;
      countEl.textContent = picker.total ? `共 ${picker.total} 个素材` : '';
      statusEl.textContent = picker.loading ? '加载中…' : (picker.items.length ? `已显示 ${picker.items.length} / ${picker.total} · 鼠标点击或方向键选择，Enter 确认` : '');
      moreBtn.classList.toggle('cmsw-hidden', picker.loading || !hasMore());
    };
    const fetchPage = async (reset) => {
      if (picker.loading) return;
      picker.loading = true;
      if (reset) { picker.page = 0; picker.items = []; picker.activeIndex = -1; }
      renderGrid();
      try {
        const data = await state.ctx.api.get('/api/sitecreator/cms/assets', {
          query: { project: state.project, q: picker.keyword, usage: picker.usage, sort: picker.sort, page: picker.page + 1, page_size: pageSize },
          silent: true,
        });
        if (closed) return;
        picker.page += 1;
        picker.total = Number(data.total || 0);
        picker.items = picker.items.concat(Array.isArray(data.items) ? data.items : []);
      } catch (err) {
        if (!closed && state.ctx.notify) state.ctx.notify.error('读取素材失败：' + errorText(err));
      } finally {
        picker.loading = false;
        if (!closed) renderGrid();
      }
    };
    const moveActive = (delta) => {
      if (!picker.items.length) return;
      picker.activeIndex = Math.max(0, Math.min(picker.items.length - 1, picker.activeIndex + delta));
      renderGrid();
      const card = grid.querySelector(`[data-pick-index="${picker.activeIndex}"]`);
      if (card && card.scrollIntoView) card.scrollIntoView({ block: 'nearest' });
    };
    const resolveAsset = (asset) => (asset ? (opts.returnAsset ? asset : Number(asset.id)) : null);
    const confirmActive = () => {
      const asset = picker.items[picker.activeIndex] || picker.items[0];
      if (asset) close(resolveAsset(asset));
    };
    const onKey = (event) => {
      if (event.key === 'Escape') { event.preventDefault(); close(null); return; }
      if (event.key === 'ArrowDown' || event.key === 'ArrowRight') { event.preventDefault(); moveActive(1); return; }
      if (event.key === 'ArrowUp' || event.key === 'ArrowLeft') { event.preventDefault(); moveActive(-1); return; }
      if (event.key === 'Enter' && document.activeElement !== moreBtn) {
        event.preventDefault();
        confirmActive();
      }
    };
    modal.addEventListener('click', (event) => {
      if (event.target === modal || event.target.closest('[data-pick-close]')) { close(null); return; }
      if (event.target.closest('#cmsw-picker-more')) { void fetchPage(false); return; }
      const pick = event.target.closest('[data-asset-id]');
      if (pick) {
        const asset = picker.items.find((item) => Number(item.id) === Number(pick.dataset.assetId));
        close(resolveAsset(asset));
      }
    });
    searchInput.addEventListener('input', () => {
      if (debounce) clearTimeout(debounce);
      debounce = setTimeout(() => { picker.keyword = searchInput.value.trim(); void fetchPage(true); }, 220);
    });
    usageSelect.addEventListener('change', () => { picker.usage = usageSelect.value; void fetchPage(true); });
    sortSelect.addEventListener('change', () => { picker.sort = sortSelect.value; void fetchPage(true); });
    const uploadInput = $('#cmsw-picker-upload');
    uploadInput.addEventListener('change', () => {
      const file = uploadInput.files && uploadInput.files[0];
      uploadInput.value = '';
      if (!file) return;
      statusEl.textContent = '上传中…';
      void uploadAsset(file).then((asset) => {
        if (asset) close(resolveAsset(asset));
        else if (!closed) statusEl.textContent = '';
      });
    });
    document.addEventListener('keydown', onKey);
    document.body.appendChild(modal);
    void fetchPage(true);
    setTimeout(() => { try { searchInput.focus(); } catch (err) { /* 忽略聚焦失败 */ } }, 0);
  });
}
