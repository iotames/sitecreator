/**
 * 数据管理独立页面（/sitecreator/data）：结构化条目的 CRUD，与站点装修菜单并列。
 * 只维护数据层（标题、摘要、参数）；视图模板与版式在站点装修中统一维护。
 */
import { state, clone, esc, errorText } from './core.js';
import * as contentView from './views/content.js';

function pageShell(siteName, project) {
  const siteQuery = project ? '?project=' + encodeURIComponent(project) : '';
  return `<div class="cmsw data-page">
    <header class="cmsw-chrome data-chrome">
      <div class="cmsw-chrome-top">
        <div class="cmsw-brand-title">
          <strong>数据管理</strong>
          <span class="muted data-site-name">${esc(siteName || '')}</span>
          <span class="muted">产品、分类、文章等结构化内容 · 与页面模板分离维护</span>
        </div>
        <div class="cmsw-chrome-actions">
          <a class="btn btn-sm" href="/sitecreator/cms${siteQuery}">前往站点装修 →</a>
        </div>
      </div>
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

  ctx.setTitle('数据管理');
  ctx.setDescription('集中维护产品、产品分类与文章等结构化内容；与站点装修视图模板层分离，保存后公开站点立即生效');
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
      ctx.el.innerHTML = pageShell(current.name || project, project);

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
  void boot();

  ctx.onCleanup(() => {
    state.alive = false;
    state.standaloneData = false;
    state.basePath = '/sitecreator/cms';
    if (typeof contentCleanup === 'function') {
      try { contentCleanup(); } catch (err) { console.error('[sitecreator] 数据管理视图卸载失败', err); }
      contentCleanup = null;
    }
  });
}
