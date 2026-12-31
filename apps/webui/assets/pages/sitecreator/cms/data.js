/**
 * 数据管理独立页面（/sitecreator/data）：内容条目的 CRUD，与站点装修菜单并列。
 * 只维护数据层（标题、摘要、参数）；视图模板与版式在站点装修中统一维护。
 */
import { state, clone, esc, errorText, askUnsavedChanges, saveAll, isWritable } from './core.js';
import * as contentView from './views/content.js';

function pageShell(siteName, project, sites) {
  const siteQuery = project ? '?project=' + encodeURIComponent(project) : '';
  const siteList = Array.isArray(sites) ? sites : [];
  const siteControl = siteList.length > 1
    ? `<label class="cmsw-site-pick" id="data-site-pick"><span>站点</span><select id="data-site-select" class="select">${siteList.map((site) =>
      `<option value="${esc(site.project_key)}"${site.project_key === project ? ' selected' : ''}>${esc(site.name)} · ${esc(site.project_key)}</option>`).join('')}</select></label>`
    : (siteName ? `<span class="cmsw-site-pick">站点：${esc(siteName)}</span>` : '');
  return `<div class="cmsw data-page">
    <header class="cmsw-chrome data-chrome">
      <div class="cmsw-chrome-top">
        <div class="cmsw-brand-title">
          <strong>数据管理</strong>
          ${siteControl}
          <span class="muted">产品、分类、文章等内容数据 · 与页面模板分离维护</span>
        </div>
        <div class="cmsw-chrome-actions">
          <a class="btn btn-sm" id="data-open-cms" href="/sitecreator/cms${siteQuery}">前往站点装修 →</a>
        </div>
      </div>
      <div id="data-readonly" class="cmsw-banner cmsw-readonly cmsw-hidden" role="status">当前账号为只读权限，可以浏览内容，但无法保存或修改。</div>
    </header>
    <div id="data-content-host" class="data-content-host"></div>
  </div>`;
}

export function mount(ctx) {
  let contentCleanup = null;
  const params = new URLSearchParams(window.location.search);

  state.ctx = ctx;
  state.alive = true;
  state.basePath = '/sitecreator/data';
  state.standaloneData = true;
  state.tab = 'content';
  state.project = '';
  state.sites = [];
  state.siteData = null;
  state.siteDraft = null;
  state.siteVersion = 0;
  state.collections = [];
  state.content = { collection: '', route: '' };
  state.entry = null;
  state.entryDraft = null;
  state.entryVersion = 0;
  state.entryDirty = false;
  state.entryRoute = '';
  state.pendingContent = {
    collection: params.get('collection') || '',
    route: params.get('entry') || '',
  };
  state.pageDirty = false;
  state.siteDirty = false;
  state.extraDirtyCheck = null;
  state.beforeSaveCheck = null;
  state.afterReload = null;

  ctx.setTitle('数据管理');
  ctx.setDescription('集中维护产品、产品分类与文章等内容数据；与站点装修视图模板层分离，保存后按当前发布模式生效');
  ctx.el.innerHTML = pageShell('', '');

  const boot = async () => {
    try {
      const data = await ctx.api.get('/api/sitecreator/cms/sites', { query: {}, silent: true, loadingText: '读取站点…' });
      if (!state.alive) return;
      const sites = Array.isArray(data.items) ? data.items : [];
      let project = params.get('project') || (sites[0] && sites[0].project_key) || '';
      if (!sites.some((item) => item.project_key === project)) project = (sites[0] && sites[0].project_key) || project;
      if (!project) throw new Error('尚未初始化站点');
      state.project = project;
      state.sites = sites;
      const current = sites.find((item) => item.project_key === project) || {};
      state.siteData = current;
      state.siteDraft = clone(current.document || {});
      state.siteVersion = current.version || 0;
      ctx.el.innerHTML = pageShell(current.name || project, project, sites);
      const readonly = ctx.el.querySelector('#data-readonly');
      if (readonly) readonly.classList.toggle('cmsw-hidden', !!(ctx.perm && ctx.perm.can('sitecreator.cms.write')));

      const collections = await ctx.api.get('/api/sitecreator/cms/content/collections', { query: { project }, silent: true });
      if (!state.alive) return;
      state.collections = Array.isArray(collections.items) ? collections.items : [];
      const host = ctx.el.querySelector('#data-content-host');
      if (host) contentCleanup = contentView.mount(host);
    } catch (err) {
      if (state.alive) {
        const host = ctx.el.querySelector('#data-content-host');
        if (host) host.innerHTML = `<div class="card cmsw-content-empty"><h3>数据管理加载失败</h3><p class="muted">${esc(errorText(err))}</p></div>`;
      }
    }
  };
  const onSiteChange = (event) => {
    const target = event.target;
    if (!target || target.id !== 'data-site-select') return;
    const project = target.value;
    if (!project || project === state.project) return;
    if (state.entryDirty && !window.confirm('当前条目有未保存修改，切换站点会放弃修改，确定继续吗？')) {
      target.value = state.project;
      return;
    }
    const params = new URLSearchParams({ project });
    if (state.content && state.content.collection) params.set('collection', state.content.collection);
    window.location.href = '/sitecreator/data?' + params.toString();
  };
  const onOpenCms = async (event) => {
    if (!event.target || !event.target.closest) return;
    const link = event.target.closest('#data-open-cms');
    if (!link || !state.entryDirty) return;
    event.preventDefault();
    const choice = await askUnsavedChanges('当前条目有未保存修改，是否保存后再前往站点装修？');
    if (choice === 'cancel') return;
    if (choice === 'save') {
      const ok = await saveAll();
      if (!ok) return;
    } else if (choice === 'discard') {
      state.entryDirty = false;
      state.entryDraft = null;
    }
    window.location.href = link.getAttribute('href') || '/sitecreator/cms';
  };
  const onKeyDown = (event) => {
    if (!(event.ctrlKey || event.metaKey) || String(event.key || '').toLowerCase() !== 's') return;
    event.preventDefault();
    if (!state.alive || state.saving || !state.entryDirty || !isWritable()) return;
    void saveAll();
  };
  ctx.el.addEventListener('change', onSiteChange);
  ctx.el.addEventListener('click', onOpenCms);
  window.addEventListener('keydown', onKeyDown);
  void boot();

  ctx.onCleanup(() => {
    window.removeEventListener('keydown', onKeyDown);
    ctx.el.removeEventListener('change', onSiteChange);
    ctx.el.removeEventListener('click', onOpenCms);
    state.alive = false;
    state.standaloneData = false;
    state.basePath = '/sitecreator/cms';
    if (typeof contentCleanup === 'function') {
      try { contentCleanup(); } catch (err) { console.error('[sitecreator] 数据管理视图卸载失败', err); }
      contentCleanup = null;
    }
  });
}
