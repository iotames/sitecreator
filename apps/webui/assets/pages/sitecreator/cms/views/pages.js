/**
 * 页面装修域：页面列表 + 可视化（点选文字/图片）/ 表单 / JSON 三种编辑方式，共用 core 的草稿与保存编排。
  */
  import {
    state, esc, clone, errorText, formatTime, isWritable, defaultLocale, localeOptions, localeLabel,
      pageByRoute, pageBlocks, findBlock, translationOf, resolvedBlockValue,
	        templateGroupForCurrentPage, templateTextForBlock, pageBlockOverridden,
        markPageDirty, markSiteDirty, updateDirtyUI, onUiRefresh, loadPage, loadRevisions, restorePageRevision,
          blockEntries, applySlotBinding, uploadAsset, syncUrl, VIEWPORT_WIDTHS,
          openAssetPicker, openContentEntry, openContentCollection, isDirty, saveAll, updatePageSummary,
          } from '../core.js';

const view = {
  host: null,
    doc: null,
      textNodes: new Map(),
        hoverNode: null,
          selectedNode: null,
            frameSeq: 0,
              canvasKey: '',
                resizeObserver: null,
                  renderedMode: '',
                    blockSearch: '',
                      slotSearch: '',
	                      templateTextSearch: '',
	                      templateSaving: false,
                      };

const PREVIEW_STATIC_PREFIX = '/api/sitecreator/cms/preview/static/';

function normalizeSlotKey(raw) {
  const value = String(raw || '');
    return value.startsWith(PREVIEW_STATIC_PREFIX) ? '/static/' + value.slice(PREVIEW_STATIC_PREFIX.length) : value;
    }

function isMirrorPage() {
  return !!(state.draft && state.draft.mirror);
  }

function shellHTML() {
  return `
      <div class="cmsw-pages">
            <aside class="card cmsv-pages" aria-label="页面列表">
                    <div class="cmsv-side-head"><strong>页面</strong><span class="muted" id="cmsw-page-count">0</span></div>
                            <input id="cmsw-page-search" class="input" type="search" placeholder="搜索页面标题或路由" autocomplete="off">
                                    <div id="cmsw-page-list" class="cmsv-page-list"></div>
                                          </aside>
                                                <section class="cmsv-stage" aria-label="页面编辑">
                                                        <div class="card cmsv-bar" id="cmsw-pages-bar"></div>
                                                                <div id="cmsw-pages-stage" class="cmsw-stage"></div>
                                                                      </section>
                                                                          </div>`;
                                                                          }

function renderPageList() {
  const host = view.host;
    if (!host) return;
      const list = host.querySelector('#cmsw-page-list');
        const counter = host.querySelector('#cmsw-page-count');
          if (!list) return;
            if (counter) counter.textContent = String(state.pages.length);
              const keyword = state.pageSearch.trim().toLowerCase();
                const items = state.pages.filter((page) => !keyword ||
                    String(page.title || '').toLowerCase().includes(keyword) || String(page.route || '').toLowerCase().includes(keyword));
                      if (!items.length) {
                          list.innerHTML = '<div class="cmsv-empty">没有匹配的页面</div>';
                              return;
                                }
                                  list.innerHTML = items.map((page) => {
                                      const active = state.page && state.page.route === page.route;
                                          return `<button type="button" class="cmsv-page-item${active ? ' active' : ''}" data-action="pick-page" data-route="${esc(page.route)}">
                                                <span class="cmsv-page-title">${esc(page.title || '未命名页面')}</span>
                                                      <span class="cmsv-page-route">${esc(page.route)}  v${esc(page.version)}</span>
                                                          </button>`;
                                                            }).join('');
                                                            }

function renderBar() {
  const bar = view.host && view.host.querySelector('#cmsw-pages-bar');
    if (!bar) return;
      if (!state.page || !state.draft) {
          bar.innerHTML = '<div class="cmsv-bar-main"><strong>页面装修</strong><span class="muted">请选择左侧页面开始编辑</span></div>';
              return;
                }
                  const modes = [['visual', '可视化'], ['form', '表单'], ['json', 'JSON']];
                    const modeButtons = modes.map(([value, label]) =>
                        `<button type="button" class="btn btn-sm" data-action="view-mode" data-mode="${value}" aria-pressed="${state.viewMode === value}">${label}</button>`).join('');
                          const localeSelect = localeOptions().map((item) =>
                              `<option value="${esc(item.code)}"${state.locale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('');
                                const viewportButtons = ['desktop', 'tablet', 'mobile'].map((value) =>
                                    `<button type="button" class="btn btn-sm" data-action="viewport" data-viewport="${value}" aria-pressed="${state.viewport === value}">${{ desktop: '桌面', tablet: '平板', mobile: '手机' }[value]}</button>`).join('');
                                      const dirty = state.pageDirty ? '<span class="cmsv-dirty">有未保存修改</span>' : '';
                                        const pageSummary = pageByRoute(state.page.route);
                                        const contentLink = pageSummary && pageSummary.collection
                                            ? `<button type="button" class="btn btn-sm" data-action="open-content" data-route="${esc(state.page.route)}">结构化内容：${esc(pageSummary.collection_label || pageSummary.collection)} →</button>`
                                            : '';
                                        bar.innerHTML = `
                                            <div class="cmsv-bar-main">
                                                  <div class="cmsv-page-meta"><strong>${esc(state.page.title || '未命名页面')}</strong><code>${esc(state.page.route)}  v${esc(state.page.version)}</code></div>
                                                        ${contentLink}
                                                        ${dirty}
                                                            </div>
                                                                <div class="cmsv-bar-tools">
                                                                      <div class="cmsv-devices" role="group" aria-label="编辑方式">${modeButtons}</div>
                                                                            <label class="cmsv-tool"><span>语言</span><select id="cmsw-locale" class="select cmsv-select" aria-label="编辑语言">${localeSelect}</select></label>
                                                                                  ${state.viewMode === 'visual' ? `<div class="cmsv-devices" role="group" aria-label="预览宽度">${viewportButtons}</div>` : ''}
                                                                                      </div>`;
                                                                                      }
                                                                                      function visualStageHTML() {
  return `
    <div class="cmsw-visual-grid">
      <div class="cmsv-preview" id="cmsv-preview">
        <div class="cmsv-device-stage" id="cmsv-device-stage">
          <div class="cmsv-device" id="cmsv-device" data-viewport="${esc(state.viewport)}">
            <iframe id="cmsv-frame" title="页面实时预览" sandbox="allow-same-origin"></iframe>
          </div>
          <div class="cmsv-hit-layer" id="cmsv-hit-layer" tabindex="0" aria-label="预览交互层"></div>
          <div class="cmsv-overlay cmsv-overlay-hover" id="cmsv-hover-box" aria-hidden="true"></div>
          <div class="cmsv-overlay cmsv-overlay-selected" id="cmsv-selected-box" aria-hidden="true"></div>
        </div>
        <div id="cmsv-preview-note" class="cmsv-preview-note cmsw-hidden"></div>
        <div class="cmsv-tip">点击预览中的文字或图片即可编辑</div>
      </div>
      <aside class="card cmsv-panel" aria-label="内容属性"><div id="cmsv-panel-body"></div></aside>
    </div>`;
}

function slotByKey(key) {
  return state.slots.find((slot) => slot.key === key) || null;
}

function slotPreviewURL(slot) {
  if (!slot) return '';
  let raw = '';
  if (slot.current_url) raw = slot.current_url;
  else if (String(slot.key || '').startsWith('brand:')) {
    const member = state.slots.find((item) => !String(item.key || '').startsWith('brand:') && item.kind === slot.kind);
    raw = member ? (member.current_url || member.key || '') : '';
  } else raw = slot.key || '';
  return String(raw).startsWith('/static/') ? '/api/sitecreator/cms/preview/static/' + String(raw).slice('/static/'.length) : raw;
}

function slotCardHTML(slot, disabled) {
  if (!slot) return '<div class="cmsv-empty">未找到图片槽位信息，请刷新后重试。</div>';
  const previewURL = slotPreviewURL(slot);
  const asset = slot.asset;
  const pages = Array.isArray(slot.pages) ? slot.pages : [];
  const sample = pages.slice(0, 6).map((route) => `<code>${esc(route)}</code>`).join(' ');
  const kindLabel = { logo: '品牌 Logo', favicon: '浏览器图标', background: '背景图', image: '页面图片' }[slot.kind] || '图片';
  const isBrand = slot.key.startsWith('brand:');
  return `<div class="cmsv-selected-card" data-cmsw-slot="${esc(slot.key)}">
    <div class="cmsv-selected-top">
      <span class="badge">${esc(kindLabel)}</span>
      <span class="muted">被 ${esc(slot.page_count)} 页使用 · ${esc(slot.uses)} 处</span>
    </div>
    <div class="cmsw-slot-preview">${previewURL ? `<img src="${esc(previewURL)}" alt="当前图片预览">` : '<span class="muted">暂无原始图片预览</span>'}</div>
    <div class="cmsv-selected-name">${esc(slot.label || slot.key)}</div>
    <code class="cmsv-key">${esc(slot.key)}</code>
    ${asset ? `<div class="cmsv-inline-hint">当前素材：${esc(asset.filename)}（${esc(asset.width)}×${esc(asset.height)}）</div>` : '<div class="cmsv-inline-hint">当前使用模板原始图片。</div>'}
    <div class="cmsv-inline-hint">影响页面：${sample}${pages.length > 6 ? ` 等 ${pages.length} 页` : ''}</div>
    ${slot.kind === 'logo' && !isBrand ? '<div class="cmsv-inline-hint">这是品牌 Logo 的单个来源；在“品牌与全局”中更换可一次替换桌面与移动全部 Logo。</div>' : ''}
    <div class="cmsw-slot-actions">
      <label class="btn btn-sm cmsw-upload-btn${disabled ? ' btn-disabled' : ''}">上传并替换
        <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-action="slot-upload" data-slot="${esc(slot.key)}"${disabled}>
      </label>
      <button type="button" class="btn btn-sm" data-action="slot-pick" data-slot="${esc(slot.key)}"${disabled}>从素材库选择</button>
      ${slot.current_url ? `<button type="button" class="btn btn-sm" data-action="slot-reset" data-slot="${esc(slot.key)}"${disabled}>恢复原图</button>` : ''}
    </div>
  </div>`;
}

function selectedCardHTML(selected, disabled) {
  if (!selected) {
    return '<div class="cmsv-empty">在预览中点击任意文字或图片，或在下方列表中选择一个文本块开始编辑。</div>';
  }
  const block = selected.block;
  const isDefault = state.locale === defaultLocale();
  const isSite = selected.scope === 'site';
  const shared = templateTextForBlock(block);
  const overridden = pageBlockOverridden(block);
  const sharedValue = shared ? (
    state.locale !== defaultLocale()
      ? ((shared.translations && shared.translations[state.locale]) || shared.value || '')
      : (shared.value || '')
  ) : '';
  const fallback = shared ? sharedValue : (block.value || block.original || '');
  const currentValue = isDefault
    ? (overridden || !shared ? (block.value || '') : (shared.value || ''))
    : translationOf(block, state.locale);
  const placeholder = fallback || block.original || '';
  const fieldLabel = isDefault ? '基础文案（默认语言）' : `翻译文案（${localeLabel(state.locale)}）`;
  const fieldHint = shared && !overridden
    ? '当前跟随模板共享值；修改后仅覆盖当前页面，恢复原文后重新跟随模板。'
    : (isDefault ? '当前编辑的是默认语言的基础文案。' : '留空时会回退到基础文案。');
  const scopeBadge = isSite
    ? '全站通用（页头/页脚）'
    : (shared ? (overridden ? '本页已覆盖模板' : '模板共享文案') : '当前页面');
  return `<div class="cmsv-selected-card" data-cmsv-block="${esc(block.key)}">
    <div class="cmsv-selected-top">
      <span class="badge">${scopeBadge}</span>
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

function blockCurrentValue(block) {
  return resolvedBlockValue(block);
}

function renderBlockList() {
  const host = view.host && view.host.querySelector('#cmsv-block-list');
  if (!host) return;
  const entries = blockEntries();
  const keyword = view.blockSearch.trim().toLowerCase();
  const filtered = entries.filter(({ block }) => {
    if (!keyword) return true;
    const current = blockCurrentValue(block);
    const translations = Object.values(block.translations || {}).join(' ');
    return [block.label, block.original, block.value, block.key, current, translations]
      .filter(Boolean).join(' ').toLowerCase().includes(keyword);
  });
  host.innerHTML = filtered.map(({ block, scope }) => {
    const active = block.key === state.selectedKey;
    const shared = scope === 'page' ? templateTextForBlock(block) : null;
    const scopeLabel = scope === 'site' ? '全站' : (shared ? (pageBlockOverridden(block) ? '本页覆盖' : '模板') : '页面');
    return `<button type="button" class="cmsv-block-item${active ? ' active' : ''}" data-action="select-block" data-key="${esc(block.key)}" title="${esc(block.key)}">
      <span class="cmsv-block-label"><span class="cmsv-scope">${scopeLabel}</span>${esc(block.label || block.original || block.key)}</span>
      <span class="cmsv-block-current">${esc(blockCurrentValue(block))}</span>
    </button>`;
  }).join('') || '<div class="cmsv-empty">没有匹配的文案</div>';
  const count = view.host.querySelector('#cmsv-block-count');
  if (count) count.textContent = keyword ? `匹配 ${filtered.length} / ${entries.length}` : `共 ${entries.length} 条`;
}
function renderVisualPanel() {
  const host = view.host && view.host.querySelector('#cmsv-panel-body');
  if (!host) return;
  if (!state.page || !state.draft) {
    host.innerHTML = '<div class="cmsv-empty">请选择左侧页面开始装修</div>';
    return;
  }
  const disabled = isWritable() ? '' : ' disabled';
  const selectedSlot = state.selectedSlotKey ? slotByKey(state.selectedSlotKey) : null;
  const selected = state.selectedKey ? findBlock(state.selectedKey) : null;
  const imageSlots = state.slots.filter((slot) => slot.kind !== 'favicon' && !String(slot.key || '').startsWith('brand:'));
  host.innerHTML = `
    ${templatePanelHTML()}
    <div class="cmsv-panel-head"><strong>内容属性</strong><span class="muted">点击预览文字/图片即可编辑</span></div>
    ${isMirrorPage() ? '' : '<div class="cmsv-notice">当前页面不是镜像模板页面，无法在预览中直接点选文案；请切换到“表单”使用结构化编辑。</div>'}
    <label class="form-field"><span>页面标题（SEO）</span><input class="input" id="cmsv-meta-title" value="${esc(state.draft.title || '')}"${disabled}></label>
    <label class="form-field"><span>页面摘要（SEO）</span><textarea class="input" id="cmsv-meta-desc" rows="2"${disabled}>${esc(state.draft.description || '')}</textarea></label>
    <div class="cmsv-divider"></div>
    ${state.selectedSlotKey ? slotCardHTML(selectedSlot, disabled) : selectedCardHTML(selected, disabled)}
    <div class="cmsv-divider"></div>
    <div class="cmsv-block-head"><strong>全部文案</strong><span class="muted" id="cmsv-block-count"></span></div>
    <input class="input" id="cmsv-block-search" type="search" placeholder="搜索原文、当前文案或 key" value="${esc(view.blockSearch)}" autocomplete="off">
    <div id="cmsv-block-list" class="cmsv-block-list"></div>
    <div class="cmsv-divider"></div>
    <div class="cmsv-block-head"><strong>页面图片</strong><span class="muted">${imageSlots.length} 个槽位</span></div>
    <input class="input" id="cmsv-slot-search" type="search" placeholder="搜索图片槽位（按影响页面数排序）" value="${esc(view.slotSearch)}" autocomplete="off">
    <div id="cmsv-slot-list" class="cmsv-slot-list"></div>`;
  renderBlockList();
  renderSlotList();
  syncEditableFields();
}

function templateTextDisplay(text) {
  if (state.locale !== defaultLocale()) {
    const translated = text.translations && text.translations[state.locale];
    return typeof translated === 'string' ? translated : '';
  }
  return text.value || text.original || '';
}

function templatePanelHTML() {
  const group = templateGroupForCurrentPage();
  if (!group || Number(group.member_count || 0) < 2) return '';
  const locked = !isWritable() || state.saving || view.templateSaving;
  const disabled = locked ? ' disabled' : '';
  const keyword = view.templateTextSearch.trim().toLowerCase();
  const texts = (group.text_blocks || []).filter((text) => !keyword ||
    `${text.label} ${text.original} ${text.value}`.toLowerCase().includes(keyword));
  const dataHref = '/sitecreator/data?project=' + encodeURIComponent(state.project || '') + '&collection=' + encodeURIComponent(group.collection || '');
  const blocks = (group.blocks || []).map((block) => {
    const depth = Math.min(Math.max(Number(block.depth || 0), 0), 4);
    return `<div class="cmsv-template-block${block.disabled ? ' is-off' : ''}" style="--depth:${depth}">
      <span class="cmsv-template-block-main"><strong>${esc(block.label || block.key)}</strong>
        <span class="cmsv-scope">${esc(block.page_count || group.member_count)} / ${esc(group.member_count)} 页</span>
        ${block.disabled ? '<em class="cmsw-tag-off">已停用</em>' : ''}</span>
      <button type="button" class="btn btn-sm" data-action="template-toggle-block" data-key="${esc(block.key)}"${disabled}>${block.disabled ? '恢复显示' : '停用区块'}</button>
    </div>`;
  }).join('') || '<div class="cmsv-empty">该模板没有可停用的共享区块</div>';
  const textRows = texts.map((text) => `<div class="cmsv-template-text">
      <div class="cmsv-template-text-head"><strong>${esc(text.label || text.original)}</strong>
        <span class="cmsv-scope">${esc(text.page_count)} 页共用${Number(text.override_count || 0) > 0 ? ' · ' + esc(text.override_count) + ' 页独立覆盖' : ''}</span></div>
      <textarea class="input" rows="2" data-template-text="${esc(text.key)}" placeholder="${esc(text.original || '')}"${disabled}>${esc(templateTextDisplay(text))}</textarea>
      <div class="cmsv-template-text-foot"><span class="cmsv-original">原文：${esc(text.original || '')}</span>
        <button type="button" class="btn btn-sm" data-action="template-text-reset" data-key="${esc(text.key)}"${disabled}>恢复跟随原文</button></div>
    </div>`).join('') || '<div class="cmsv-empty">没有匹配的模板共享文案</div>';
  return `<details class="cmsv-template-panel" open>
    <summary><strong>${esc(group.name || '集合模板')}</strong><span class="badge">${esc(group.member_count)} 页共用</span></summary>
    <div class="cmsv-inline-hint">所有${esc(group.collection_label || group.collection)}页面套用同一模板；停用区块或修改模板文案后，全部成员页同步生效。单个条目的产品名称、规格等数据请到数据管理维护。</div>
    <div class="cmsv-template-actions">
      <a class="btn btn-sm" href="${esc(dataHref)}">管理 ${esc(group.member_count)} 个${esc(group.collection_label || group.collection)}条目 →</a>
    </div>
    <div class="cmsv-divider"></div>
    <div class="cmsv-block-head"><strong>模板区块</strong><span class="muted">${(group.blocks || []).length} 个</span></div>
    <div class="cmsv-template-blocks">${blocks}</div>
    <div class="cmsv-divider"></div>
    <div class="cmsv-block-head"><strong>模板共享文案</strong><span class="muted">共 ${(group.text_blocks || []).length} 条</span></div>
    <input class="input" id="cmsv-template-text-search" type="search" placeholder="搜索模板文案" value="${esc(view.templateTextSearch)}" autocomplete="off"${disabled}>
    <div class="cmsv-template-texts">${textRows}</div>
    <div class="cmsv-template-save">
      <span class="cmsv-inline-hint">${state.locale === defaultLocale() ? '正在编辑默认语言共享文案' : '正在编辑 ' + esc(localeLabel(state.locale)) + ' 共享翻译'}</span>
      <button type="button" class="btn btn-primary btn-sm" data-action="template-save"${disabled}>保存模板设置</button>
    </div>
  </details>`;
}

function syncTemplatePanelValues() {
  const group = templateGroupForCurrentPage();
  if (!group) return;
  const host = view.host && view.host.querySelector('.cmsv-template-panel');
  if (!host) return;
  host.querySelectorAll('[data-template-text]').forEach((field) => {
    const text = (group.text_blocks || []).find((item) => item.key === field.dataset.templateText);
    if (text) field.value = templateTextDisplay(text);
  });
}

function onTemplateTextInput(key, value) {
  const group = templateGroupForCurrentPage();
  if (!group) return;
  const text = (group.text_blocks || []).find((item) => item.key === key);
  if (!text) return;
  if (state.locale === defaultLocale()) {
    text.value = value;
  } else {
    if (!text.translations || typeof text.translations !== 'object') text.translations = {};
    text.translations[state.locale] = value;
  }
  view.templateDirty = true;
}

function resetTemplateText(key) {
  const group = templateGroupForCurrentPage();
  if (!group) return;
  const text = (group.text_blocks || []).find((item) => item.key === key);
  if (!text) return;
  if (state.locale === defaultLocale()) text.value = text.original || '';
  else if (text.translations) delete text.translations[state.locale];
  view.templateDirty = true;
  renderVisualPanel();
}

function templateTextPayload(group) {
  return (group.text_blocks || []).filter((text) => {
    if ((text.value || '') !== (text.original || '')) return true;
    return Object.values(text.translations || {}).some((value) => String(value || '').trim() !== '' && String(value) !== String(text.original || ''));
  }).map((text) => ({
    key: text.key, label: text.label, original: text.original, value: text.value || text.original || '', translations: text.translations || {},
  }));
}

async function saveTemplateGroup() {
  const group = templateGroupForCurrentPage();
  if (!group || !isWritable() || view.templateSaving) return false;
  if (state.siteDirty) {
    state.ctx.notify.error('请先保存或放弃“品牌与全局”的未保存修改，再保存模板设置');
    return false;
  }
  view.templateSaving = true;
  renderVisualPanel();
  try {
    const data = await state.ctx.api.put('/api/sitecreator/cms/template-group', {
      base_version: state.siteVersion,
      collection: group.collection,
      disabled_blocks: (group.blocks || []).filter((block) => block.disabled).map((block) => block.key),
      text_blocks: templateTextPayload(group),
    }, { query: { project: state.project }, loadingText: '保存模板设置…' });
    if (!state.alive) return false;
    state.siteData = data.item;
    state.siteVersion = data.item.version;
    state.siteDraft = clone(data.item.document);
    state.templateGroups = Array.isArray(data.groups) ? data.groups : state.templateGroups;
    view.templateDirty = false;
    state.ctx.notify.success(`${group.name || '集合模板'}已保存，${group.member_count} 个页面同步生效`);
    state.canvasNonce += 1;
    renderVisualPanel();
    if (state.viewMode === 'visual') loadFrame(true);
    return true;
  } catch (err) {
    if (state.alive) state.ctx.notify.error('保存模板设置失败：' + errorText(err));
    return false;
  } finally {
    view.templateSaving = false;
    if (state.alive) renderVisualPanel();
  }
}

async function toggleTemplateBlock(key) {
  const group = templateGroupForCurrentPage();
  if (!group || !isWritable()) return;
  const block = (group.blocks || []).find((item) => item.key === key);
  if (!block) return;
  if (!block.disabled && !window.confirm(`停用区块“${block.label || key}”？\n\n将对该模板全部 ${group.member_count} 个页面生效，其他集合页不受影响；之后可随时恢复。`)) return;
  block.disabled = !block.disabled;
  const saved = await saveTemplateGroup();
  if (!saved) {
    block.disabled = !block.disabled;
    renderVisualPanel();
  }
}

function renderSlotList() {
  const host = view.host && view.host.querySelector('#cmsv-slot-list');
  if (!host) return;
  const keyword = view.slotSearch.trim().toLowerCase();
  const items = state.slots.filter((slot) => slot.kind !== 'favicon' && !String(slot.key || '').startsWith('brand:')).filter((slot) =>
    !keyword || `${slot.label} ${slot.key}`.toLowerCase().includes(keyword)).slice(0, 40);
  host.innerHTML = items.map((slot) => {
    const active = state.selectedSlotKey === slot.key;
    const previewURL = slotPreviewURL(slot);
    return `<button type="button" class="cmsv-block-item${active ? ' active' : ''}" data-action="select-slot" data-slot="${esc(slot.key)}" title="${esc(slot.key)}">
      <span class="cmsw-slot-thumb">${previewURL ? `<img src="${esc(previewURL)}" alt="">` : ''}</span>
      <span class="cmsv-block-label">${esc(slot.label || slot.key)}<span class="cmsv-scope">${esc(slot.page_count)} 页</span></span>
    </button>`;
  }).join('') || '<div class="cmsv-empty">没有匹配的图片槽位</div>';
}

function syncEditableFields() {
  if (!view.host) return;
  const locked = !isWritable() || state.saving;
  view.host.querySelectorAll('#cmsv-meta-title, #cmsv-meta-desc, #cmsv-block-value').forEach((field) => {
    field.disabled = locked;
  });
  view.host.querySelectorAll('.cmsv-selected-actions .btn').forEach((button) => {
    button.disabled = locked;
  });
}

function previewURL() {
  const params = new URLSearchParams({ project: state.project, route: state.page.route, locale: state.locale });
  return '/api/sitecreator/cms/preview?' + params.toString();
}

function fitViewport() {
  const device = view.host && view.host.querySelector('#cmsv-device');
  const stage = view.host && view.host.querySelector('#cmsv-device-stage');
  const preview = view.host && view.host.querySelector('#cmsv-preview');
  if (!device || !stage || !preview) return;
  const width = VIEWPORT_WIDTHS[state.viewport] || 1440;
  const availableWidth = Math.max(240, preview.clientWidth - 20);
  const availableHeight = Math.max(300, preview.clientHeight - 20);
  const scale = Math.min(1, availableWidth / width);
  const height = Math.round(availableHeight / scale);
  device.dataset.viewport = state.viewport;
  device.style.width = width + 'px';
  device.style.height = height + 'px';
  device.style.transform = 'scale(' + scale + ')';
  stage.style.width = Math.round(width * scale) + 'px';
  stage.style.height = Math.round(height * scale) + 'px';
}

function loadFrame(force) {
  const frame = view.host && view.host.querySelector('#cmsv-frame');
  if (!frame || !state.page) return;
  const key = [state.project, state.page.route, state.locale, state.canvasNonce].join('|');
  if (!force && view.canvasKey === key) return;
  view.canvasKey = key;
  view.doc = null;
  view.textNodes = new Map();
  view.hoverNode = null;
  view.selectedNode = null;
  hideOverlays();
  hidePreviewNote();
  fitViewport();
  const seq = ++view.frameSeq;
  frame.onload = () => {
    if (!state.alive || seq !== view.frameSeq) return;
    onFrameLoad();
  };
  frame.src = previewURL();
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
  view.textNodes = map;
}

function applyDraftToFrame() {
  view.textNodes.forEach((nodes, key) => {
    const found = findBlock(key);
    if (!found) return;
    const value = resolvedBlockValue(found.block);
    nodes.forEach((node) => { if (node.nodeValue !== value) node.nodeValue = value; });
  });
}

function applyBlockToFrame(key) {
  const found = findBlock(key);
  const nodes = view.textNodes.get(key);
  if (!found || !nodes) return;
  const value = resolvedBlockValue(found.block);
  nodes.forEach((node) => { if (node.nodeValue !== value) node.nodeValue = value; });
  if (key === state.selectedKey) drawSelectedOverlay();
}
function textHitAtPoint(x, y) {
  const doc = view.doc;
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

function imageHitAtPoint(x, y) {
  const doc = view.doc;
  if (!doc || typeof doc.elementFromPoint !== 'function') return null;
  const el = doc.elementFromPoint(x, y);
  const img = el && el.closest ? el.closest('img[data-cms-slot]') : null;
  if (!img) return null;
  return { element: img, key: normalizeSlotKey(img.getAttribute('data-cms-slot')) };
}

function rectOfNode(node) {
  const doc = view.doc;
  if (!doc || !node) return null;
  if (node.nodeType === 1 && typeof node.getBoundingClientRect === 'function') {
    const rect = node.getBoundingClientRect();
    return rect && (rect.width > 0 || rect.height > 0) ? rect : null;
  }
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
  if (!box || !node || !view.host) return false;
  const stage = view.host.querySelector('#cmsv-device-stage');
  const frame = view.host.querySelector('#cmsv-frame');
  if (!stage || !frame) return false;
  const rect = rectOfNode(node);
  if (!rect || rect.width <= 0 || rect.height <= 0) {
    box.style.display = 'none';
    return false;
  }
  const stageRect = stage.getBoundingClientRect();
  const frameRect = frame.getBoundingClientRect();
  const scale = frame.clientWidth ? frameRect.width / frame.clientWidth : 1;
  box.style.display = 'block';
  box.style.left = (frameRect.left - stageRect.left + rect.left * scale - 2) + 'px';
  box.style.top = (frameRect.top - stageRect.top + rect.top * scale - 2) + 'px';
  box.style.width = (rect.width * scale + 4) + 'px';
  box.style.height = (rect.height * scale + 4) + 'px';
  return true;
}

function hideOverlays() {
  ['#cmsv-hover-box', '#cmsv-selected-box'].forEach((selector) => {
    const box = view.host && view.host.querySelector(selector);
    if (box) box.style.display = 'none';
  });
}

function imageElementForSlot(slotKey) {
  if (!view.doc) return null;
  const images = view.doc.querySelectorAll('img[data-cms-slot]');
  for (const img of images) {
    if (normalizeSlotKey(img.getAttribute('data-cms-slot')) === slotKey) return img;
  }
  return null;
}

function drawSelectedOverlay() {
  const box = view.host && view.host.querySelector('#cmsv-selected-box');
  if (!box) return;
  if (state.selectedSlotKey) {
    const img = imageElementForSlot(state.selectedSlotKey);
    if (img) { placeBox(box, img); return; }
    box.style.display = 'none';
    return;
  }
  if (state.selectedKey) {
    const nodes = view.textNodes.get(state.selectedKey) || [];
    const node = view.selectedNode && view.selectedNode.isConnected ? view.selectedNode : nodes[0];
    if (node) { placeBox(box, node); return; }
  }
  box.style.display = 'none';
}

function hideHoverOverlay() {
  const box = view.host && view.host.querySelector('#cmsv-hover-box');
  if (box) box.style.display = 'none';
}

function updateHoverAt(x, y) {
  const box = view.host && view.host.querySelector('#cmsv-hover-box');
  if (!box) return;
  const hit = keyHitAtPoint(x, y);
  if (hit && hit.key) { view.hoverNode = hit.node; placeBox(box, hit.node); return; }
  const image = imageHitAtPoint(x, y);
  if (image) { view.hoverNode = image.element; placeBox(box, image.element); return; }
  hideHoverOverlay();
  view.hoverNode = null;
}

function previewPoint(event) {
  const frame = view.host && view.host.querySelector('#cmsv-frame');
  if (!frame) return null;
  const rect = frame.getBoundingClientRect();
  const scale = rect.width ? frame.clientWidth / rect.width : 1;
  return { x: (event.clientX - rect.left) * scale, y: (event.clientY - rect.top) * scale };
}

function onLayerMove(event) {
  if (!view.doc) return;
  const point = previewPoint(event);
  if (point) updateHoverAt(point.x, point.y);
}

function onLayerLeave() {
  hideHoverOverlay();
  view.hoverNode = null;
}

function onLayerWheel(event) {
  const frame = view.host && view.host.querySelector('#cmsv-frame');
  if (!frame || !frame.contentWindow) return;
  frame.contentWindow.scrollBy(0, event.deltaY);
  event.preventDefault();
}

function scrollFrameBy(delta) {
  const frame = view.host && view.host.querySelector('#cmsv-frame');
  if (frame && frame.contentWindow) frame.contentWindow.scrollBy(0, delta);
}

function onLayerKeydown(event) {
  const step = 240;
  if (['PageDown', 'PageUp', 'ArrowDown', 'ArrowUp', ' ', 'Home', 'End'].includes(event.key)) {
    const frame = view.host && view.host.querySelector('#cmsv-frame');
    if (!frame || !frame.contentWindow) return;
    if (event.key === 'Home') { frame.contentWindow.scrollTo(0, 0); event.preventDefault(); return; }
    if (event.key === 'End') { frame.contentWindow.scrollTo(0, frame.contentDocument.body.scrollHeight); event.preventDefault(); return; }
    scrollFrameBy(event.key === 'PageUp' || event.key === 'ArrowUp' ? -step : step);
    event.preventDefault();
    return;
  }
  if (event.key === 'Escape') {
    state.selectedKey = '';
    state.selectedSlotKey = '';
    renderVisualPanel();
    drawSelectedOverlay();
  }
}

function routeFromHref(pathname) {
  if (!pathname || !pathname.startsWith('/')) return '';
  let route = pathname;
  const prefixes = localeOptions().map((item) => '/' + String(item.code).split('-')[0].toLowerCase());
  for (const prefix of prefixes) {
    if (route === prefix) { route = '/'; break; }
    if (route.startsWith(prefix + '/')) { route = route.slice(prefix.length); break; }
  }
  if (route.length > 1 && route.endsWith('/')) route = route.slice(0, -1);
  return route || '/';
}
function onLayerClick(event) {
  if (!view.doc) return;
  const point = previewPoint(event);
  if (!point) return;
  event.preventDefault();
  const hit = keyHitAtPoint(point.x, point.y);
  if (hit && hit.key) {
    view.selectedNode = hit.node;
    selectBlock(hit.key, { keepNode: true, scrollFrame: false });
    return;
  }
  const image = imageHitAtPoint(point.x, point.y);
  if (image) { selectSlot(image.key); return; }
  const target = view.doc.elementFromPoint(point.x, point.y);
  const anchor = target && target.closest ? target.closest('a[href]') : null;
  if (!anchor) return;
  const rawHref = anchor.getAttribute('href') || '';
  if (!rawHref || rawHref.startsWith('#')) return;
  if (/^(mailto:|tel:)/i.test(rawHref)) { window.location.href = rawHref; return; }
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
  if (pageByRoute(route)) void pickPage(route);
  else state.ctx.notify.info('该链接不在可编辑页面列表中：' + route);
}

function onFrameLoad() {
  const frame = view.host && view.host.querySelector('#cmsv-frame');
  if (!frame) return;
  let doc = null;
  try { doc = frame.contentDocument; } catch (err) { doc = null; }
  if (!doc || !doc.documentElement) { showPreviewNote('无法读取预览页面，请刷新后重试。'); return; }
  view.doc = doc;
  try {
    prepareTextNodes(doc);
    applyDraftToFrame();
    hidePreviewNote();
    fitViewport();
    drawSelectedOverlay();
  } catch (err) {
    console.error('[sitecreator] visual preview init failed', err);
    showPreviewNote('预览初始化失败：' + errorText(err));
  }
}

function showPreviewNote(text) {
  const note = view.host && view.host.querySelector('#cmsv-preview-note');
  if (!note) return;
  note.textContent = text;
  note.classList.remove('cmsw-hidden');
}

function hidePreviewNote() {
  const note = view.host && view.host.querySelector('#cmsv-preview-note');
  if (note) note.classList.add('cmsw-hidden');
}

function selectBlock(key, options) {
  const opts = options || {};
  const found = findBlock(key);
  if (!found) return;
  state.selectedKey = key;
  state.selectedSlotKey = '';
  if (!opts.keepNode) view.selectedNode = null;
  const nodes = view.textNodes.get(key) || [];
  if (opts.scrollFrame && nodes.length) {
    view.selectedNode = nodes[0];
    const parent = nodes[0].parentElement;
    if (parent && typeof parent.scrollIntoView === 'function') parent.scrollIntoView({ block: 'center', behavior: 'smooth' });
    window.setTimeout(drawSelectedOverlay, 350);
  }
  renderVisualPanel();
  drawSelectedOverlay();
}

function selectSlot(key) {
  if (!key) return;
  state.selectedSlotKey = key;
  state.selectedKey = '';
  renderVisualPanel();
  drawSelectedOverlay();
}

function locateSelectedBlock() {
  if (state.selectedSlotKey) {
    const img = imageElementForSlot(state.selectedSlotKey);
    if (img && typeof img.scrollIntoView === 'function') {
      img.scrollIntoView({ block: 'center', behavior: 'smooth' });
      window.setTimeout(drawSelectedOverlay, 350);
    }
    return;
  }
  if (!state.selectedKey) return;
  const nodes = view.textNodes.get(state.selectedKey) || [];
  if (!nodes.length) { state.ctx.notify.info('该文案未出现在当前页面模板中'); return; }
  view.selectedNode = nodes[0];
  const parent = nodes[0].parentElement;
  if (parent && typeof parent.scrollIntoView === 'function') parent.scrollIntoView({ block: 'center', behavior: 'smooth' });
  window.setTimeout(drawSelectedOverlay, 350);
}

function updateBlockListItem(key) {
  const host = view.host && view.host.querySelector('#cmsv-block-list');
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

function markBlockDirty(found) {
  if (found && found.scope === 'site') markSiteDirty();
  else markPageDirty();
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
  markBlockDirty(found);
  applyBlockToFrame(state.selectedKey);
  updateBlockListItem(state.selectedKey);
}

function restoreSelectedBlock() {
  const found = findBlock(state.selectedKey);
  if (!found) return;
  if (state.locale === defaultLocale()) found.block.value = found.block.original || '';
  else if (found.block.translations) delete found.block.translations[state.locale];
  markBlockDirty(found);
  renderVisualPanel();
  applyBlockToFrame(state.selectedKey);
}

async function pickPage(route) {
  if (!route || (state.page && state.page.route === route)) return;
  if (state.pageDirty && !window.confirm('当前页面有未保存修改，确定切换页面吗？未保存的页面修改会被放弃。')) return;
  state.pageDirty = false;
  await loadPage(route);
}

function setViewport(viewport) {
  if (!VIEWPORT_WIDTHS[viewport]) return;
  state.viewport = viewport;
  fitViewport();
  renderBar();
  drawSelectedOverlay();
}

function setLocale(code) {
  if (!code || code === state.locale) return;
  state.locale = code;
  syncUrl();
  view.renderedMode = '';
  render();
}
function localizedDocTarget(draft) {
  if (!draft) return null;
  if (state.locale === defaultLocale()) return draft;
  if (!draft.translations || typeof draft.translations !== 'object') draft.translations = {};
  if (!draft.translations[state.locale]) {
    draft.translations[state.locale] = { title: '', description: '', sections: clone(Array.isArray(draft.sections) ? draft.sections : []) };
  }
  const target = draft.translations[state.locale];
  if (!Array.isArray(target.sections)) target.sections = clone(Array.isArray(draft.sections) ? draft.sections : []);
  return target;
}

function sectionHTML(section, index, total, disabled) {
  const safe = section || {};
  const ctas = Array.isArray(safe.ctas) ? safe.ctas : [];
  const cards = Array.isArray(safe.cards) ? safe.cards : [];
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

function formHTML() {
  if (!state.page || !state.draft) return '<div class="card"><div class="empty">请选择左侧页面开始编辑</div></div>';
  const target = localizedDocTarget(state.draft);
  const disabled = isWritable() ? '' : ' disabled';
  const mirrorBlocks = pageBlocks();
  const blocksHTML = mirrorBlocks.map((block) => {
    const value = state.locale === defaultLocale() ? (block.value || '') : translationOf(block, state.locale);
    const search = [block.label, block.original, block.value, block.key, value].filter(Boolean).join(' ').toLowerCase();
    return `<div class="cms-row cms-mirror-row" data-block-key="${esc(block.key)}" data-search="${esc(search)}">
      <div class="cms-mirror-meta"><strong>${esc(block.label || block.key)}</strong><code>${esc(block.key)}</code></div>
      ${block.original ? `<div class="cmsv-original">原文：${esc(block.original)}</div>` : ''}
      <textarea class="input" rows="2" data-mirror-field="value" placeholder="${esc(state.locale === defaultLocale() ? (block.original || '') : (block.value || block.original || ''))}"${disabled}>${esc(value)}</textarea>
    </div>`;
  }).join('') || '<div class="cms-inline-hint">此页面没有镜像文本块。</div>';
  const sections = Array.isArray(target.sections) ? target.sections : [];
  const sectionsHTML = sections.map((section, index) => sectionHTML(section, index, sections.length, disabled)).join('') ||
    '<div class="cms-inline-hint">此页面没有结构化区块（镜像页面请使用“可视化”或上方文本块编辑）。</div>';
  const revisions = state.revisions.map((item) =>
    `<div class="cms-revision-row"><span>v${esc(item.version)} · ${esc(formatTime(item.created_at))}${item.created_by ? ' · ' + esc(item.created_by) : ''}</span>
      <button type="button" class="btn btn-sm" data-action="restore-revision" data-version="${esc(item.version)}"${disabled || !isWritable() ? ' disabled' : ''}>恢复此版本</button></div>`).join('') ||
    '<div class="cms-inline-hint">暂无历史版本。</div>';
  const localeSelect = localeOptions().map((item) =>
    `<option value="${esc(item.code)}"${state.locale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('');
  return `<div class="card cmsw-form-card">
    <div class="cms-editor-head">
      <div><strong>页面信息</strong> <span class="badge">v${esc(state.page.version)}</span> <span class="muted">${esc(state.page.template)}</span></div>
      <div class="cms-editor-meta"><label class="cmsv-tool"><span>编辑语言</span><select id="cmsw-form-locale" class="select cmsv-select">${localeSelect}</select></label></div>
    </div>
    <div class="form-grid">
      <label class="form-field"><span>页面标题（SEO）</span><input class="input" id="cmsw-form-title" value="${esc(target.title || '')}"${disabled}></label>
      <label class="form-field"><span>页面摘要（SEO）</span><textarea class="input" id="cmsw-form-desc" rows="2"${disabled}>${esc(target.description || '')}</textarea></label>
    </div>
    <div class="cms-subgrid" style="margin-top:14px">
      <div class="cms-panel-head"><strong>页面文案</strong><span class="muted">${state.locale === defaultLocale() ? '基础文案（默认语言）' : '翻译文案（' + esc(localeLabel(state.locale)) + '）'} · 共 ${mirrorBlocks.length} 条</span></div>
      <div class="cms-mirror-tools">
        <input class="input" id="cmsw-form-block-search" type="search" placeholder="搜索原文、当前文案或 key"${disabled}>
        <span class="muted" id="cmsw-form-block-count">${mirrorBlocks.length} 条</span>
      </div>
      <div id="cmsw-form-blocks">${blocksHTML}</div>
    </div>
    <div class="cms-subgrid" style="margin-top:14px">
      <div class="cms-panel-head"><strong>结构化区块</strong><button type="button" class="btn btn-sm" data-action="add-section"${disabled}>新增区块</button></div>
      <div id="cmsw-form-sections">${sectionsHTML}</div>
    </div>
    <div class="cms-subgrid" style="margin-top:14px">
      <div class="cms-panel-head"><strong>集合区块（动态列表）</strong><span class="muted">绑定后新建/删除条目自动更新本页列表</span></div>
      <div id="cmsw-collection-blocks">${collectionBlocksHTML(disabled)}</div>
    </div>
    <details class="cms-advanced">
      <summary>高级 JSON（完整页面文档：sections / mirror / translations）</summary>
      <div class="cms-inline-hint">修改后点击“应用 JSON”，再点击顶部“保存并发布”。</div>
      <textarea id="cmsw-page-json" rows="12"${disabled}>${esc(JSON.stringify(state.draft, null, 2))}</textarea>
      <button class="btn btn-sm" type="button" data-action="apply-json"${disabled}>应用 JSON 到页面</button>
    </details>
    <div class="cms-subgrid" style="margin-top:14px">
      <div class="cms-panel-head"><strong>历史版本</strong><button type="button" class="btn btn-sm" data-action="reload-revisions">刷新</button></div>
      <div>${revisions}</div>
    </div>
  </div>`;
}

function collectionBlockLabel(key) {
  const found = (state.collections || []).find((item) => item.key === key);
  return found ? found.label : key;
}

function collectionBlocksHTML(disabled) {
  const blocks = state.draft && state.draft.mirror && Array.isArray(state.draft.mirror.collection_blocks)
    ? state.draft.mirror.collection_blocks : [];
  const rows = blocks.map((block) => `<div class="cms-row cms-collection-row" data-collection-key="${esc(block.key)}">
      <div class="cms-mirror-meta"><strong>${esc(collectionBlockLabel(block.collection))}动态列表</strong><code>${esc(block.key)}</code></div>
      <label class="form-field"><span>最多显示条数（0 = 不限制）</span><input class="input" type="number" min="0" max="48" data-collection-limit="${esc(block.key)}" value="${esc(block.limit || 0)}"${disabled}></label>
      <div class="cmsv-selected-actions">
        <button type="button" class="btn btn-sm" data-action="collection-open-content" data-collection="${esc(block.collection)}"${disabled}>管理${esc(collectionBlockLabel(block.collection))}条目 →</button>
        <button type="button" class="btn btn-sm" data-action="collection-unbind" data-key="${esc(block.key)}"${disabled}>取消动态收录（恢复静态）</button>
      </div>
    </div>`).join('') || '<div class="cms-inline-hint">本页还没有绑定集合区块。绑定后，列表卡片由内容管理中的条目自动生成；新建或删除条目会同步到本页。</div>';
  const options = (state.collections || []).filter((item) => ['products', 'product-categories', 'articles'].includes(item.key))
    .map((item) => `<option value="${esc(item.key)}">${esc(item.label)}（${esc(item.count)} 条）</option>`).join('');
  return `${rows}
    <div class="cms-mirror-tools">
      <select class="select" id="cmsw-collection-select" aria-label="选择要绑定的集合">${options}</select>
      <button type="button" class="btn btn-sm" data-action="collection-bind"${disabled}>绑定本页列表</button>
    </div>`;
}

async function bindCollectionBlock(collection) {
  if (!state.page || !state.draft || !isWritable() || !collection) return;
  if (state.pageDirty && !(await saveAll())) return;
  try {
    const data = await state.ctx.api.post('/api/sitecreator/cms/content/collection-blocks/bind', {
      collection, limit: 12, base_version: state.pageVersion,
    }, { query: { project: state.project, route: state.page.route }, loadingText: '绑定集合区块中…' });
    if (!state.alive) return;
    state.page = data.item;
    state.pageVersion = data.item.version;
    state.draft = clone(data.item.document);
    state.pageDirty = false;
    updatePageSummary(data.item);
    state.canvasNonce += 1;
    state.ctx.notify.success('已绑定' + collectionBlockLabel(collection) + '动态列表：新建或删除条目会自动更新本页列表');
    renderStage(true);
    if (state.viewMode === 'visual') loadFrame(true);
    updateDirtyUI();
  } catch (err) {
    if (state.alive) state.ctx.notify.error('绑定失败：' + errorText(err));
  }
}

async function unbindCollectionBlock(key) {
  if (!state.page || !isWritable() || !key) return;
  if (!window.confirm('取消后本页恢复为静态卡片，之后新建或删除条目不会再自动更新本页。确定取消“' + key + '”的动态收录吗？')) return;
  if (state.pageDirty && !(await saveAll())) return;
  try {
    const data = await state.ctx.api.del('/api/sitecreator/cms/content/collection-blocks', {
      query: { project: state.project, route: state.page.route, key, base_version: state.pageVersion },
      loadingText: '取消绑定中…',
    });
    if (!state.alive) return;
    state.page = data.item;
    state.pageVersion = data.item.version;
    state.draft = clone(data.item.document);
    state.pageDirty = false;
    updatePageSummary(data.item);
    state.canvasNonce += 1;
    state.ctx.notify.success('已取消动态收录，本页恢复静态卡片');
    renderStage(true);
    if (state.viewMode === 'visual') loadFrame(true);
    updateDirtyUI();
  } catch (err) {
    if (state.alive) state.ctx.notify.error('取消绑定失败：' + errorText(err));
  }
}

function splitLines(value) {
  return String(value || '').split(/\r?\n/).map((item) => item.trim()).filter(Boolean);
}

function syncFormDraft() {
  if (!view.host || !state.draft) return;
  const target = localizedDocTarget(state.draft);
  const title = view.host.querySelector('#cmsw-form-title');
  const description = view.host.querySelector('#cmsw-form-desc');
  if (title) target.title = title.value;
  if (description) target.description = description.value;
  if (Array.isArray(target.sections)) {
    view.host.querySelectorAll('.cms-section').forEach((element) => {
      const section = target.sections[Number(element.dataset.sectionIndex)];
      if (!section) return;
      const heading = element.querySelector('[data-section-field="heading"]');
      const text = element.querySelector('[data-section-field="text"]');
      const subheadings = element.querySelector('[data-section-field="subheadings"]');
      if (heading) section.heading = heading.value;
      if (text) section.text = splitLines(text.value);
      if (subheadings) section.subheadings = splitLines(subheadings.value);
      const oldCTAs = Array.isArray(section.ctas) ? section.ctas : [];
      section.ctas = Array.from(element.querySelectorAll('.cms-cta-row')).map((row) => {
        const source = oldCTAs[Number(row.dataset.originalIndex)] || {};
        return Object.assign({}, source, {
          text: (row.querySelector('[data-cta-field="text"]') || {}).value || '',
          url: (row.querySelector('[data-cta-field="url"]') || {}).value || '',
        });
      });
      const oldCards = Array.isArray(section.cards) ? section.cards : [];
      section.cards = Array.from(element.querySelectorAll('.cms-card-row')).map((row) => {
        const source = oldCards[Number(row.dataset.originalIndex)] || {};
        return Object.assign({}, source, {
          title: (row.querySelector('[data-card-field="title"]') || {}).value || '',
          text: (row.querySelector('[data-card-field="text"]') || {}).value || '',
          link: (row.querySelector('[data-card-field="link"]') || {}).value || '',
        });
      });
    });
  }
  if (pageBlocks().length) {
    view.host.querySelectorAll('.cms-mirror-row[data-block-key]').forEach((row) => {
      const block = pageBlocks().find((item) => item.key === row.dataset.blockKey);
      const textarea = row.querySelector('[data-mirror-field="value"]');
      if (!block || !textarea) return;
      if (state.locale === defaultLocale()) block.value = textarea.value;
      else {
        if (!block.translations || typeof block.translations !== 'object') block.translations = {};
        block.translations[state.locale] = textarea.value;
      }
    });
  }
  const collectionBlocks = state.draft.mirror && Array.isArray(state.draft.mirror.collection_blocks) ? state.draft.mirror.collection_blocks : [];
  view.host.querySelectorAll('[data-collection-limit]').forEach((input) => {
    const block = collectionBlocks.find((item) => item.key === input.dataset.collectionLimit);
    if (!block) return;
    block.limit = Math.max(0, Math.min(48, Number(input.value) || 0));
  });
}
function renderStage(force) {
  const stage = view.host && view.host.querySelector('#cmsw-pages-stage');
  if (!stage) return;
  const route = state.page ? state.page.route : '';
  const modeKey = state.viewMode + '|' + route + '|' + state.locale;
  if (!force && view.renderedMode === modeKey) return;
  view.renderedMode = modeKey;
  view.doc = null;
  view.textNodes = new Map();
  if (!state.page || !state.draft) {
    stage.innerHTML = '<div class="card"><div class="empty">请选择左侧页面开始装修</div></div>';
    return;
  }
  if (state.viewMode === 'visual') {
    stage.innerHTML = visualStageHTML();
    bindVisualStage();
    renderVisualPanel();
    fitViewport();
    loadFrame(true);
    return;
  }
  if (state.viewMode === 'form') {
    stage.innerHTML = formHTML();
    return;
  }
  stage.innerHTML = `<div class="card cmsw-form-card">
    <div class="cms-editor-head"><div><strong>页面 JSON</strong><span class="muted"> 完整页面文档；应用后点击顶部“保存并发布”</span></div></div>
    <textarea id="cmsw-page-json" class="cmsw-json-editor" rows="24" spellcheck="false"${isWritable() ? '' : ' disabled'}>${esc(JSON.stringify(state.draft, null, 2))}</textarea>
    <div class="cmsw-json-actions"><button type="button" class="btn btn-sm" data-action="apply-json"${isWritable() ? '' : ' disabled'}>应用 JSON 到页面</button></div>
  </div>`;
}

function bindVisualStage() {
  const layer = view.host.querySelector('#cmsv-hit-layer');
  if (layer) {
    layer.addEventListener('mousemove', onLayerMove, { passive: true });
    layer.addEventListener('mouseleave', onLayerLeave);
    layer.addEventListener('wheel', onLayerWheel, { passive: false });
    layer.addEventListener('click', onLayerClick);
    layer.addEventListener('keydown', onLayerKeydown);
  }
  if (typeof ResizeObserver === 'function') {
    const preview = view.host.querySelector('#cmsv-preview');
    if (preview) {
      if (view.resizeObserver) view.resizeObserver.disconnect();
      view.resizeObserver = new ResizeObserver(() => fitViewport());
      view.resizeObserver.observe(preview);
    }
  }
}

function render() {
  if (!view.host) return;
  renderPageList();
  renderBar();
  const before = view.renderedMode;
  renderStage(false);
  if (state.viewMode === 'visual' && state.page) {
    loadFrame(false);
    const panel = view.host.querySelector('#cmsv-panel-body');
    const active = document.activeElement;
    const editing = !!(panel && active && panel.contains(active) && active.matches &&
      active.matches('textarea, select, input:not([type="file"]):not([type="button"]):not([type="checkbox"]):not([type="radio"])'));
    if (panel && before === view.renderedMode && !editing) {
      renderVisualPanel();
    }
    drawSelectedOverlay();
  }
  updateDirtyUI();
}

function handleClick(event) {
  const button = event.target.closest('[data-action]');
  if (!button || !view.host.contains(button) || button.disabled) return;
  const action = button.dataset.action;
  if (action === 'pick-page') { void pickPage(button.dataset.route || ''); return; }
  if (action === 'view-mode') {
    const mode = button.dataset.mode || 'visual';
    if (mode === state.viewMode) return;
    if (state.viewMode === 'form') syncFormDraft();
    state.viewMode = mode;
    view.renderedMode = '';
    syncUrl();
    render();
    return;
  }
  if (action === 'viewport') { setViewport(button.dataset.viewport || 'desktop'); return; }
  if (action === 'select-block') { selectBlock(button.dataset.key || '', { scrollFrame: true }); return; }
  if (action === 'select-slot') { selectSlot(button.dataset.slot || ''); return; }
  if (action === 'template-toggle-block') { void toggleTemplateBlock(button.dataset.key || ''); return; }
  if (action === 'template-save') { void saveTemplateGroup(); return; }
  if (action === 'template-text-reset') { resetTemplateText(button.dataset.key || ''); return; }
  if (action === 'locate-block') { locateSelectedBlock(); return; }
  if (action === 'restore-original' || action === 'clear-translation') { restoreSelectedBlock(); return; }
  if (action === 'slot-reset') { void applySlotBinding(button.dataset.slot || '', 0); return; }
  if (action === 'slot-pick') {
    const slotKey = button.dataset.slot || '';
    const current = slotByKey(slotKey);
    void openAssetPicker({ currentAssetId: current && current.asset ? current.asset.id : 0 }).then((assetId) => {
      if (assetId) void applySlotBinding(slotKey, assetId);
    });
    return;
  }
  if (action === 'open-content') {
    if (isDirty()) {
      state.ctx.notify.error('请先保存或放弃当前修改，再前往内容管理');
      return;
    }
    openContentEntry(button.dataset.route || (state.page && state.page.route) || '');
    return;
  }
  if (action === 'collection-bind') {
    const select = view.host.querySelector('#cmsw-collection-select');
    void bindCollectionBlock(select ? select.value : '');
    return;
  }
  if (action === 'collection-unbind') { void unbindCollectionBlock(button.dataset.key || ''); return; }
  if (action === 'collection-open-content') {
    if (isDirty()) {
      state.ctx.notify.error('请先保存或放弃当前修改，再前往内容管理');
      return;
    }
    openContentCollection(button.dataset.collection || '');
    return;
  }
  if (action === 'apply-json') { applyJson(); return; }
  if (action === 'reload-revisions') { void loadRevisions().then(() => renderStage(true)); return; }
  if (action === 'restore-revision') { void restorePageRevision(Number(button.dataset.version)); return; }
  if (action === 'add-section') {
    if (!state.draft) return;
    syncFormDraft();
    const target = localizedDocTarget(state.draft);
    if (!Array.isArray(target.sections)) target.sections = [];
    target.sections.push({ key: 'section-' + Date.now(), kind: 'rich_text', heading: '', text: [] });
    markPageDirty();
    renderStage(true);
    return;
  }
  if (['remove-section', 'move-section-up', 'move-section-down', 'add-cta', 'remove-cta', 'add-card', 'remove-card'].includes(action)) {
    handleSectionAction(action, button);
  }
}

function handleSectionAction(action, button) {
  if (!state.draft) return;
  syncFormDraft();
  const target = localizedDocTarget(state.draft);
  if (!target || !Array.isArray(target.sections)) return;
  const index = Number(button.dataset.index);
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
  markPageDirty();
  renderStage(true);
}

function applyJson() {
  const textarea = view.host.querySelector('#cmsw-page-json');
  if (!textarea) return;
  try {
    const parsed = JSON.parse(textarea.value);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('页面 JSON 必须是对象');
    if (!Array.isArray(parsed.sections)) throw new Error('页面 JSON 必须包含 sections 数组');
    state.draft = parsed;
    markPageDirty();
    view.renderedMode = '';
    render();
    state.ctx.notify.success('已应用到草稿，请点击顶部“保存并发布”提交');
  } catch (err) {
    state.ctx.notify.error('JSON 无效：' + errorText(err));
  }
}

function handleInput(event) {
  const target = event.target;
  if (!target) return;
  if (target.dataset && target.dataset.templateText) {
    onTemplateTextInput(target.dataset.templateText, target.value);
    return;
  }
  if (target.closest && target.closest('#cmsw-form-sections, #cmsw-form-blocks, #cmsw-collection-blocks, .cms-editor-head, #cmsw-form-title, #cmsw-form-desc')) {
    syncFormDraft();
    markPageDirty();
    return;
  }
  if (!target.id) return;
  if (target.id === 'cmsw-page-search') {
    state.pageSearch = target.value || '';
    renderPageList();
    return;
  }
  if (target.id === 'cmsv-block-search') {
    view.blockSearch = target.value || '';
    renderBlockList();
    return;
  }
  if (target.id === 'cmsv-slot-search') {
    view.slotSearch = target.value || '';
    renderSlotList();
    return;
  }
  if (target.id === 'cmsv-template-text-search') {
    view.templateTextSearch = target.value || '';
    renderVisualPanel();
    const search = view.host && view.host.querySelector('#cmsv-template-text-search');
    if (search) { search.focus(); const len = search.value.length; try { search.setSelectionRange(len, len); } catch (err) { /* 忽略 */ } }
    return;
  }
  if (target.id === 'cmsv-block-value') { onBlockValueInput(target.value); return; }
  if (target.id === 'cmsv-meta-title') {
    if (!state.draft) return;
    state.draft.title = target.value;
    markPageDirty();
    const heading = view.host.querySelector('#cmsw-pages-bar .cmsv-page-meta strong');
    if (heading) heading.textContent = target.value || '未命名页面';
    if (view.doc) view.doc.title = target.value;
    return;
  }
  if (target.id === 'cmsv-meta-desc') {
    if (!state.draft) return;
    state.draft.description = target.value;
    markPageDirty();
    if (view.doc) {
      const meta = view.doc.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute('content', target.value);
    }
    return;
  }
  if (target.id === 'cmsw-form-block-search') {
    const listHost = view.host.querySelector('#cmsw-form-blocks');
    const countHost = view.host.querySelector('#cmsw-form-block-count');
    if (!listHost || !countHost) return;
    const rows = Array.from(listHost.querySelectorAll('.cms-mirror-row'));
    const keyword = target.value.trim().toLowerCase();
    let visible = 0;
    rows.forEach((row) => {
      const matched = !keyword || (row.dataset.search || '').includes(keyword);
      row.classList.toggle('cms-hidden', !matched);
      if (matched) visible += 1;
    });
    countHost.textContent = keyword ? '匹配 ' + visible + ' / ' + rows.length : rows.length + ' 条';
    return;
  }
}

function handleChange(event) {
  const target = event.target;
  if (!target) return;
  if (target.id === 'cmsw-locale' || target.id === 'cmsw-form-locale') {
    if (state.viewMode === 'form') syncFormDraft();
    setLocale(target.value);
    return;
  }
  if (target.matches && target.matches('input[type="file"][data-action="slot-upload"]')) {
    const file = target.files && target.files[0];
    const slotKey = target.dataset.slot || '';
    target.value = '';
    if (!file || !slotKey) return;
    void uploadAsset(file).then((asset) => {
      if (asset) void applySlotBinding(slotKey, asset.id);
    });
  }
}

export function mount(host) {
  view.host = host;
  view.doc = null;
  view.textNodes = new Map();
  view.hoverNode = null;
  view.selectedNode = null;
  view.frameSeq = 0;
  view.canvasKey = '';
  view.renderedMode = '';
  view.blockSearch = '';
  view.slotSearch = '';
  view.templateTextSearch = '';
  view.templateSaving = false;
  view.templateDirty = false;

  host.innerHTML = shellHTML();
  host.addEventListener('click', handleClick);
  host.addEventListener('input', handleInput);
  host.addEventListener('change', handleChange);
  const offRefresh = onUiRefresh(() => render());

  render();
  if (state.page) void loadRevisions().then(() => { if (view.host && state.viewMode === 'form') renderStage(true); });

  return () => {
    offRefresh();
    host.removeEventListener('click', handleClick);
    host.removeEventListener('input', handleInput);
    host.removeEventListener('change', handleChange);
    if (view.resizeObserver) { view.resizeObserver.disconnect(); view.resizeObserver = null; }
    view.frameSeq += 1;
    view.host = null;
    view.doc = null;
    view.textNodes = new Map();
  };
}
