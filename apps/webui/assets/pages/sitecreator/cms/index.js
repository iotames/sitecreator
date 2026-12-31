/**
 * 站点装修工作台入口（/sitecreator/cms）：负责视图模板层、全局品牌、素材与站点设置。
 * 内容数据 CRUD 独立在并列菜单“数据管理”（/sitecreator/data）；草稿、脏状态、保存与冲突处理由 core 统一编排。
 */
import {
  state, isDirty, anyDirty, extraDirty, isWritable, saveAll, discardAll, reloadFromServer, loadSites, selectSite,
  renderChrome, syncUrl, releaseApprovalEnabled, loadTemplateGroups,
} from './core.js';
import * as pagesView from './views/pages.js';
import * as brandView from './views/brand.js';
import * as assetsView from './views/assets.js';
import * as settingsView from './views/settings.js';
import * as agentView from './views/agent.js';
import * as publishView from './views/publish.js';

const VIEWS = { pages: pagesView, brand: brandView, assets: assetsView, settings: settingsView, publish: publishView, agent: agentView };

let viewCleanup = null;

function chromeHTML() {
  return `<div class="cmsw">
    <div class="cmsw-chrome">
      <div class="cmsw-chrome-top">
        <div class="cmsw-brand-title"><strong>站点装修</strong>
          <label class="cmsw-site-pick" id="cmsw-site-pick"><span>站点</span><select id="cmsw-site-select" class="select"></select></label>
          <span id="cmsw-site-static" class="cmsw-site-pick cmsw-hidden"></span>
        </div>
        <nav class="cmsw-tabs" role="tablist" aria-label="工作台域">
          <button type="button" class="cmsw-tab" role="tab" aria-selected="false" data-cmsw-tab="pages">页面装修</button>
          <button type="button" class="cmsw-tab" role="tab" aria-selected="false" data-cmsw-tab="brand">品牌与全局</button>
          <button type="button" class="cmsw-tab" role="tab" aria-selected="false" data-cmsw-tab="assets">素材库</button>
          <button type="button" class="cmsw-tab" role="tab" aria-selected="false" data-cmsw-tab="settings">站点设置</button>
          <button type="button" class="cmsw-tab" role="tab" aria-selected="false" data-cmsw-tab="publish">发布与审批</button>
          <button type="button" class="cmsw-tab" role="tab" aria-selected="false" data-cmsw-tab="agent">智能助手</button>
        </nav>
        <div class="cmsw-chrome-actions">
          <span id="cmsw-dirty" class="cmsw-dirty cmsw-hidden">有未保存修改</span>
          <button type="button" class="btn btn-sm" id="cmsw-discard" disabled>放弃修改</button>
          <button type="button" class="btn btn-primary btn-sm" id="cmsw-save" disabled>保存并生效</button>
          <a id="cmsw-open-site" class="btn btn-sm cmsw-hidden" target="_blank" rel="noopener">查看公开站点</a>
        </div>
      </div>
      <div id="cmsw-readonly" class="cmsw-banner cmsw-readonly cmsw-hidden" role="status">当前账号为只读权限，可以浏览页面与内容，但无法保存或修改。</div>
      <div id="cmsw-banner" class="cmsw-banner cmsw-hidden" role="status"></div>
    </div>
    <div id="cmsw-body" class="cmsw-body"></div>
  </div>`;
}

async function openTab(tab) {
  const requested = VIEWS[tab] ? tab : 'pages';
  const next = requested === 'publish' && state.siteData && !releaseApprovalEnabled() ? 'pages' : requested;
  if (next !== state.tab && extraDirty()) {
    if (!window.confirm('当前有未应用的模板设置或高级 JSON 修改，切换标签后会丢失，确定切换吗？')) return;
    if (typeof state.afterReload === 'function') state.afterReload();
    if (state.tab === 'pages') await loadTemplateGroups();
  }
  if (viewCleanup) {
    try { viewCleanup(); } catch (err) { console.error('[sitecreator] 视图卸载失败', err); }
    viewCleanup = null;
  }
  state.tab = next;
  const body = state.ctx && state.ctx.el.querySelector('#cmsw-body');
  if (!body) return;
  body.innerHTML = '';
  const cleanup = VIEWS[next].mount(body);
  viewCleanup = typeof cleanup === 'function' ? cleanup : null;
  renderChrome();
  syncUrl();
}

function handleChromeClick(event) {
  const tab = event.target.closest('[data-cmsw-tab]');
  if (tab && state.ctx.el.contains(tab)) {
    void openTab(tab.dataset.cmswTab || 'pages');
    return;
  }
  const reload = event.target.closest('[data-cmsw-action="reload"]');
  if (reload) { void reloadFromServer(); return; }
  if (event.target.closest('#cmsw-save')) { void saveAll(); return; }
  if (event.target.closest('#cmsw-discard')) { void discardAll(); }
}

function handleChromeChange(event) {
  const target = event.target;
  if (!target || target.id !== 'cmsw-site-select') return;
  const project = target.value;
  if (!project || project === state.project) return;
  if (anyDirty() && !window.confirm('当前有未保存修改，切换站点会放弃修改，确定继续吗？')) {
    renderChrome();
    return;
  }
  state.pageDirty = false;
  state.siteDirty = false;
  state.conflict = '';
  void selectSite(project, {});
}

function onBeforeUnload(event) {
  if (!anyDirty()) return undefined;
  event.preventDefault();
  event.returnValue = '';
  return '';
}

function onKeyDown(event) {
  if (!(event.ctrlKey || event.metaKey) || String(event.key || '').toLowerCase() !== 's') return;
  event.preventDefault();
  if (!state.alive || !isWritable() || state.saving) return;
  if (!anyDirty()) return;
  void saveAll();
}

export function mount(ctx) {
  state.ctx = ctx;
  state.alive = true;
  state.sites = [];
  state.siteData = null;
  state.siteDraft = null;
  state.siteVersion = 0;
  state.siteDirty = false;
  state.pages = [];
  state.page = null;
  state.draft = null;
  state.pageVersion = 0;
  state.pageDirty = false;
  state.saving = false;
  state.conflict = '';
  state.slots = [];
  state.templateGroups = [];
  state.components = [];
  state.sections = [];
  state.componentsLoaded = false;
  state.assets = [];
  state.collections = [];
  state.content = { collection: '', route: '' };
  state.entry = null;
  state.entryDraft = null;
  state.entryVersion = 0;
  state.entryDirty = false;
  state.entryRoute = '';
  state.pendingContent = null;
  state.canvasNonce = 0;
  state.revisions = [];
  state.extraDirtyCheck = null;
  state.beforeSaveCheck = null;
  state.afterReload = null;

  const params = new URLSearchParams(window.location.search);
  state.urlIntent = {
    project: params.get('project') || '',
    route: params.get('route') || '',
    locale: params.get('locale') || '',
  };
  const requestedView = params.get('view');
  state.viewMode = ['visual', 'composition', 'form', 'json'].includes(requestedView) ? requestedView : 'visual';
  const requestedTab = params.get('tab');
  state.tab = VIEWS[requestedTab] ? requestedTab : 'pages';
  const requestedCollection = params.get('collection');
  const requestedEntry = params.get('entry');
  if (requestedCollection || requestedEntry) {
    state.pendingContent = { collection: requestedCollection || '', route: requestedEntry || '' };
  }
  state.switchTabImpl = openTab;

  ctx.setTitle('站点装修');
  ctx.setDescription('单入口完成页面所见即所得装修、品牌图片、素材与站点设置；默认保存即生效于公开站点，发布审批流程可按配置开启');
  ctx.el.innerHTML = chromeHTML();
  ctx.el.addEventListener('click', handleChromeClick);
  ctx.el.addEventListener('change', handleChromeChange);
  window.addEventListener('beforeunload', onBeforeUnload);
  window.addEventListener('keydown', onKeyDown);
  ctx.onCleanup(() => {
    state.alive = false;
    state.switchTabImpl = null;
    state.extraDirtyCheck = null;
    state.beforeSaveCheck = null;
    state.afterReload = null;
    window.removeEventListener('beforeunload', onBeforeUnload);
    window.removeEventListener('keydown', onKeyDown);
    ctx.el.removeEventListener('click', handleChromeClick);
    ctx.el.removeEventListener('change', handleChromeChange);
    if (viewCleanup) {
      try { viewCleanup(); } catch (err) { console.error('[sitecreator] 视图卸载失败', err); }
      viewCleanup = null;
    }
  });
  void openTab(state.tab).then(() => loadSites());
}

export function unmount() {
  state.alive = false;
}

export default { mount, unmount };
