/**
 * 站点设置域：站点名称、默认/启用语言、导航项与完整站点文档 JSON。修改后由顶部“保存草稿”统一提交。
 */
import { state, esc, clone, errorText, isWritable, defaultLocale, localeOptions, localeLabel, markSiteDirty, onUiRefresh, updateDirtyUI, emitUiRefresh, syncUrl } from '../core.js';

const view = { host: null };

const TOKEN_GROUPS = [
  { key: 'colors', label: '颜色', hint: '主色、辅助色与状态色' },
  { key: 'font_families', label: '字体', hint: '字体族或已加载字体名称' },
  { key: 'css_variables', label: 'CSS 变量', hint: '模板与结构化组件可引用的变量' },
  { key: 'breakpoints', label: '断点', hint: '响应式断点说明或媒体查询值' },
];

function tokenGroupHTML(draft, group, disabled) {
  const tokens = draft.design_tokens && typeof draft.design_tokens === 'object' ? draft.design_tokens : {};
  const rows = Array.isArray(tokens[group.key]) ? tokens[group.key] : [];
  const body = rows.map((item, index) => `<div class="cmsw-token-row" data-token-index="${index}" data-token-count="${esc(item.count || 1)}">
      <input class="input" data-token-field="name" value="${esc(item.name || '')}" placeholder="${esc(group.label)}名称" aria-label="${esc(group.label)}名称"${disabled}>
      <input class="input" data-token-field="value" value="${esc(item.value || '')}" placeholder="${esc(group.label)}值" aria-label="${esc(group.label)}值"${disabled}>
      <button class="btn btn-sm" type="button" data-action="remove-token" data-group="${esc(group.key)}" data-index="${index}"${disabled}>移除</button>
    </div>`).join('') || '<div class="cms-inline-hint">暂无令牌</div>';
  return `<div class="cmsw-token-group" data-token-group="${esc(group.key)}">
    <div class="cms-panel-head"><div><strong>${esc(group.label)}</strong><span class="muted"> ${esc(group.hint)}</span></div>
    <button class="btn btn-sm" type="button" data-action="add-token" data-group="${esc(group.key)}"${disabled}>新增</button></div>
    <div class="cmsw-token-rows">${body}</div>
  </div>`;
}

function localeTarget(draft) {
  if (!draft) return null;
  if (state.locale === defaultLocale()) return draft;
  if (!draft.translations || typeof draft.translations !== 'object') draft.translations = {};
  if (!draft.translations[state.locale]) draft.translations[state.locale] = {};
  const target = draft.translations[state.locale];
  if (!Array.isArray(target.navigation)) target.navigation = clone(Array.isArray(draft.navigation) ? draft.navigation : []);
  return target;
}

function shellHTML() {
  return '<div class="cmsw-settings"><div id="cmsw-settings-card"></div></div>';
}

function render() {
  const host = view.host;
  if (!host) return;
  const card = host.querySelector('#cmsw-settings-card');
  if (!card) return;
  if (!state.siteDraft) {
    card.innerHTML = '<div class="card"><div class="empty">尚未加载站点设置</div></div>';
    return;
  }
  const draft = state.siteDraft;
  const disabled = isWritable() ? '' : ' disabled';
  const fallbackLocale = defaultLocale();
  const target = localeTarget(draft);
  const localeSelect = localeOptions().map((item) =>
    `<option value="${esc(item.code)}"${state.locale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('');
  const localeChecks = ['en-US', 'zh-CN'].map((code) => {
    const found = (Array.isArray(draft.locales) ? draft.locales : []).find((item) => item.code === code);
    const enabled = code === fallbackLocale ? true : (found ? found.enabled !== false : code === 'en-US');
    const label = code === 'zh-CN' ? '简体中文（zh-CN）' : 'English（en-US）';
    return `<label class="cms-check"><input type="checkbox" data-locale-enabled="${code}"${enabled ? ' checked' : ''}${code === fallbackLocale || disabled ? ' disabled' : ''}> ${esc(label)}</label>`;
  }).join('');
  const navItems = Array.isArray(target.navigation) ? target.navigation : [];
  const navRows = navItems.map((item, index) => `
    <div class="cms-row cms-row-nav cms-nav-row" data-original-index="${index}">
      <label class="form-field"><span>文字</span><input class="input" data-nav-field="text" value="${esc(item.text || '')}"${disabled}></label>
      <label class="form-field"><span>链接</span><input class="input" data-nav-field="url" value="${esc(item.url || '')}"${disabled}></label>
      <label class="form-field"><span>位置</span>
        <select class="select" data-nav-field="region"${disabled}>
          <option value="header"${item.region === 'header' ? ' selected' : ''}>页头</option>
          <option value="footer"${item.region === 'footer' ? ' selected' : ''}>页脚</option>
        </select>
      </label>
      <button class="btn btn-sm" type="button" data-action="remove-nav" data-index="${index}"${disabled}>移除</button>
    </div>`).join('') || '<div class="cms-inline-hint">当前语言暂无导航项</div>';
  card.innerHTML = `<div class="card cmsw-form-card">
    <div class="cms-editor-head">
      <div><strong>站点设置</strong> <span class="badge">v${esc(state.siteVersion)}</span></div>
      <div class="cms-editor-meta"><label class="cmsv-tool"><span>编辑语言</span><select id="cmsw-set-locale" class="select cmsv-select">${localeSelect}</select></label></div>
    </div>
    <div class="form-grid" style="margin-top:12px">
      <label class="form-field"><span>默认语言</span>
        <select class="select" id="cmsw-set-default-locale"${disabled}>
          <option value="en-US"${fallbackLocale === 'en-US' ? ' selected' : ''}>English（en-US）</option>
          <option value="zh-CN"${fallbackLocale === 'zh-CN' ? ' selected' : ''}>简体中文（zh-CN）</option>
        </select>
      </label>
      <label class="form-field"><span>启用语言（仅支持中英双语）</span><div class="cms-check-row">${localeChecks}</div></label>
    </div>
    <div class="form-grid" style="margin-top:12px">
      <label class="form-field"><span>${state.locale && state.locale !== fallbackLocale ? '该语言站点名称' : '基础站点名称'}</span>
        <input class="input" id="cmsw-set-name" value="${esc(target.name || '')}" placeholder="${state.locale && state.locale !== fallbackLocale ? '留空则回退基础名称' : ''}"${disabled}>
      </label>
      <div class="cms-inline-hint">站点名称显示在浏览器标题与页脚等位置；翻译留空时回退到基础名称。</div>
    </div>
    <div class="cms-subgrid">
      <div class="cms-panel-head"><strong>${state.locale && state.locale !== fallbackLocale ? esc(localeLabel(state.locale)) + ' 导航项' : '基础导航项'}</strong>
        <button class="btn btn-sm" type="button" data-action="add-nav"${disabled}>新增导航</button></div>
      <div id="cmsw-set-nav">${navRows}</div>
    </div>
    <div class="cms-subgrid">
      <div class="cms-panel-head"><strong>主题令牌</strong><span class="muted">颜色与字体用于结构化页面 CSS 变量，也可供模板引用</span></div>
      <div class="cmsw-token-groups">${TOKEN_GROUPS.map((group) => tokenGroupHTML(draft, group, disabled)).join('')}</div>
    </div>
    <details class="cms-advanced">
      <summary>高级 JSON（默认语言、语言配置、页脚、设计令牌与完整站点结构）</summary>
      <div class="cms-inline-hint">可精确编辑 footer、translations、locales、design_tokens 等完整字段；应用后仍需点击“保存草稿”。</div>
      <textarea id="cmsw-site-json" rows="14"${disabled}>${esc(JSON.stringify(state.siteDraft, null, 2))}</textarea>
      <button class="btn btn-sm" type="button" data-action="apply-site-json"${disabled}>应用 JSON 到站点设置</button>
    </details>
  </div>`;
  updateDirtyUI();
}

function syncDraft() {
  const host = view.host;
  if (!host || !state.siteDraft) return;
  const draft = state.siteDraft;
  const defaultSelect = host.querySelector('#cmsw-set-default-locale');
  if (defaultSelect && ['en-US', 'zh-CN'].includes(defaultSelect.value)) {
    draft.default_locale = defaultSelect.value;
    draft.language = defaultSelect.value;
  }
  const fallbackLocale = draft.default_locale || draft.language || 'en-US';
  const existing = new Map((Array.isArray(draft.locales) ? draft.locales : []).map((item) => [item.code, item]));
  draft.locales = ['en-US', 'zh-CN'].map((code) => {
    const input = host.querySelector(`[data-locale-enabled="${code}"]`);
    const base = existing.get(code) || {};
    return Object.assign({}, base, {
      code,
      label: base.label || (code === 'zh-CN' ? '简体中文' : 'English'),
      short_label: base.short_label || (code === 'zh-CN' ? '中文' : 'EN'),
      enabled: code === fallbackLocale ? true : !!(input && input.checked),
    });
  });
  const target = localeTarget(draft);
  const name = host.querySelector('#cmsw-set-name');
  if (name) target.name = name.value;
  const oldItems = Array.isArray(target.navigation) ? target.navigation : [];
  target.navigation = Array.from(host.querySelectorAll('.cms-nav-row')).map((row) => {
    const source = oldItems[Number(row.dataset.originalIndex)] || {};
    return Object.assign({}, source, {
      text: (row.querySelector('[data-nav-field="text"]') || {}).value || '',
      url: (row.querySelector('[data-nav-field="url"]') || {}).value || '',
      region: (row.querySelector('[data-nav-field="region"]') || {}).value || 'header',
    });
  });
  if (!draft.design_tokens || typeof draft.design_tokens !== 'object') draft.design_tokens = {};
  host.querySelectorAll('.cmsw-token-group').forEach((groupElement) => {
    const key = groupElement.dataset.tokenGroup;
    if (!key) return;
    draft.design_tokens[key] = Array.from(groupElement.querySelectorAll('.cmsw-token-row')).map((row) => ({
      name: ((row.querySelector('[data-token-field="name"]') || {}).value || '').trim(),
      value: ((row.querySelector('[data-token-field="value"]') || {}).value || '').trim(),
      count: Math.max(1, Number(row.dataset.tokenCount || 1)),
    }));
  });
}

function handleClick(event) {
  const button = event.target.closest('[data-action]');
  if (!button || !view.host.contains(button) || button.disabled) return;
  const action = button.dataset.action;
  if (action === 'add-nav') {
    syncDraft();
    const target = localeTarget(state.siteDraft);
    if (!Array.isArray(target.navigation)) target.navigation = [];
    target.navigation.push({ text: '', url: '/', region: 'header', internal: true });
    markSiteDirty();
    render();
    return;
  }
  if (action === 'remove-nav') {
    syncDraft();
    const target = localeTarget(state.siteDraft);
    if (Array.isArray(target.navigation)) target.navigation.splice(Number(button.dataset.index), 1);
    markSiteDirty();
    render();
    return;
  }
  if (action === 'add-token' || action === 'remove-token') {
    syncDraft();
    const key = button.dataset.group || '';
    if (!state.siteDraft.design_tokens || typeof state.siteDraft.design_tokens !== 'object') state.siteDraft.design_tokens = {};
    if (!Array.isArray(state.siteDraft.design_tokens[key])) state.siteDraft.design_tokens[key] = [];
    if (action === 'add-token') state.siteDraft.design_tokens[key].push({ name: '', value: '', count: 1 });
    else state.siteDraft.design_tokens[key].splice(Number(button.dataset.index), 1);
    markSiteDirty();
    render();
    return;
  }
  if (action === 'apply-site-json') {
    const textarea = view.host.querySelector('#cmsw-site-json');
    if (!textarea || !state.siteDraft) return;
    try {
      const parsed = JSON.parse(textarea.value);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('站点 JSON 必须是对象');
      if (!Array.isArray(parsed.navigation)) throw new Error('站点 JSON 必须包含 navigation 数组');
      if (parsed.default_locale && !['en-US', 'zh-CN'].includes(parsed.default_locale)) throw new Error('默认语言仅支持 en-US 或 zh-CN');
      state.siteDraft = parsed;
      markSiteDirty();
      render();
      state.ctx.notify.success('已应用到站点设置，请点击顶部“保存草稿”提交');
    } catch (err) {
      state.ctx.notify.error('站点 JSON 无效：' + errorText(err));
    }
  }
}

function handleInput(event) {
  const target = event.target;
  if (!target || !view.host.contains(target)) return;
  if (target.id === 'cmsw-site-json') return;
  if (target.closest('#cmsw-settings-card')) {
    syncDraft();
    markSiteDirty();
  }
}

function handleChange(event) {
  const target = event.target;
  if (!target || !view.host.contains(target)) return;
  if (target.id === 'cmsw-set-locale') {
    syncDraft();
    state.locale = target.value;
    syncUrl();
    emitUiRefresh();
    return;
  }
  if (target.id === 'cmsw-set-default-locale') {
    syncDraft();
    render();
    markSiteDirty();
    return;
  }
  if (target.matches && target.matches('[data-locale-enabled]')) {
    syncDraft();
    markSiteDirty();
    render();
    return;
  }
  if (target.closest('#cmsw-settings-card')) {
    syncDraft();
    markSiteDirty();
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
    host.removeEventListener('click', handleClick);
    host.removeEventListener('input', handleInput);
    host.removeEventListener('change', handleChange);
    view.host = null;
  };
}
