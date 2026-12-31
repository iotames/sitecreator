/**
 * 品牌与全局域：品牌套装（Logo / Favicon）+ 全部图片槽位 + 全站通用文案（页头/页脚）。
 * 槽位替换立即写入站点版本并同步预览；全局文案走顶部保存按钮。
 */
import {
  state, esc, isWritable, defaultLocale, localeOptions, localeLabel, siteBlocks, translationOf,
  markSiteDirty, updateDirtyUI, onUiRefresh, emitUiRefresh, applySlotBinding, uploadAsset,
  openAssetPicker, syncUrl, hasMultipleLocales, saveButtonLabel,
} from '../core.js';

const view = { host: null, slotSearch: '', blockSearch: '' };

const KIND_LABELS = { logo: '品牌 Logo', favicon: '浏览器图标', background: '背景图', image: '页面图片' };

function slotPreviewURL(slot) {
  let raw = '';
  if (slot.current_url) raw = String(slot.current_url);
  else if (String(slot.key || '').startsWith('brand:')) {
    const member = state.slots.find((item) => !String(item.key || '').startsWith('brand:') && item.kind === slot.kind);
    raw = member ? String(member.current_url || member.key || '') : '';
  } else raw = String(slot.key || '');
  return raw.startsWith('/static/') ? '/api/sitecreator/cms/preview/static/' + raw.slice('/static/'.length) : raw;
}

function brandSlotCardHTML(slot, disabled) {
  const asset = slot.asset;
  const preview = slotPreviewURL(slot);
  return `<div class="card cmsw-brand-card" data-brand-slot="${esc(slot.key)}">
    <div class="cmsw-brand-card-head">
      <div><strong>${esc(slot.label)}</strong><div class="muted">被 ${esc(slot.page_count)} 页使用 · ${esc(slot.uses)} 处</div></div>
      <span class="badge">${esc(KIND_LABELS[slot.kind] || '图片')}</span>
    </div>
    <div class="cmsw-brand-preview">${preview ? `<img src="${esc(preview)}" alt="${esc(slot.label)} 当前图片">` : '<span class="muted">当前使用模板原始图标，上传后即可看到预览</span>'}</div>
    <div class="cmsv-inline-hint">${asset ? `当前素材：${esc(asset.filename)}（${esc(asset.width)}×${esc(asset.height)}）` : '当前使用模板原始资源。'}</div>
    <div class="cmsw-brand-actions">
      <label class="btn btn-sm cmsw-upload-btn${disabled ? ' btn-disabled' : ''}">上传并替换
        <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-slot-upload="${esc(slot.key)}"${disabled}>
      </label>
      <button type="button" class="btn btn-sm" data-action="slot-pick" data-slot="${esc(slot.key)}"${disabled}>从素材库选择</button>
      ${slot.current_url ? `<button type="button" class="btn btn-sm" data-action="slot-reset" data-slot="${esc(slot.key)}"${disabled}>恢复原图</button>` : ''}
    </div>
  </div>`;
}

function slotRowHTML(slot, disabled) {
  return `<div class="cmsw-slot-row" data-slot-row="${esc(slot.key)}">
    <span class="cmsw-slot-thumb"><img src="${esc(slotPreviewURL(slot))}" alt=""></span>
    <span class="cmsw-slot-meta">
      <strong>${esc(slot.label || slot.key)}</strong>
      <code>${esc(slot.key)}</code>
      <span class="muted">被 ${esc(slot.page_count)} 页使用 · ${esc(slot.uses)} 处${slot.current_url ? ' · 已替换' : ''}</span>
    </span>
    <span class="cmsw-slot-row-actions">
      <label class="btn btn-sm cmsw-upload-btn${disabled ? ' btn-disabled' : ''}">替换
        <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-slot-upload="${esc(slot.key)}"${disabled}>
      </label>
      <button type="button" class="btn btn-sm" data-action="slot-pick" data-slot="${esc(slot.key)}"${disabled}>素材库</button>
      ${slot.current_url ? `<button type="button" class="btn btn-sm" data-action="slot-reset" data-slot="${esc(slot.key)}"${disabled}>恢复</button>` : ''}
    </span>
  </div>`;
}

function siteBlockRowHTML(block, disabled) {
  const isDefault = state.locale === defaultLocale();
  const value = isDefault ? (block.value || '') : translationOf(block, state.locale);
  const search = [block.label, block.original, block.value, block.key, value].filter(Boolean).join(' ').toLowerCase();
  return `<div class="cms-row cms-mirror-row" data-site-block="${esc(block.key)}" data-search="${esc(search)}">
    <div class="cms-mirror-meta"><strong>${esc(block.label || block.key)}</strong><code>${esc(block.key)}</code></div>
    ${block.original ? `<div class="cmsv-original">原文：${esc(block.original)}</div>` : ''}
    <textarea class="input" rows="2" data-site-block-value placeholder="${esc(isDefault ? (block.original || '') : (block.value || block.original || ''))}"${disabled}>${esc(value)}</textarea>
  </div>`;
}

function shellHTML() {
  const localeSelect = localeOptions().map((item) =>
    `<option value="${esc(item.code)}"${state.locale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('');
  const localeTool = hasMultipleLocales()
    ? `<label class="cmsv-tool"><span>编辑语言</span><select id="cmsw-brand-locale" class="select cmsv-select">${localeSelect}</select></label>`
    : '';
  return `<div class="cmsw-brand">
    <div class="cmsw-section-head">
      <div><strong>品牌与全局</strong><span class="muted"> 一次替换全站生效：Logo、浏览器图标与全站图片槽位；全局文案修改后点击顶部“${esc(saveButtonLabel())}”。</span></div>
      ${localeTool}
    </div>
    <div id="cmsw-brand-slots" class="cmsw-brand-grid"></div>
    <div class="card cmsw-block-card">
      <div class="cms-panel-head"><strong>全站图片槽位</strong><span class="muted" id="cmsw-brand-slot-count"></span></div>
      <input class="input" id="cmsw-brand-slot-search" type="search" placeholder="搜索图片槽位（按影响页面数排序）">
      <div id="cmsw-brand-slot-list" class="cmsw-slot-list"></div>
    </div>
    <div class="card cmsw-block-card">
      <div class="cms-panel-head"><strong>全站通用文案（页头 / 页脚）</strong><span class="muted" id="cmsw-brand-block-count"></span></div>
      <div class="cms-mirror-tools">
        <input class="input" id="cmsw-brand-block-search" type="search" placeholder="搜索原文、当前文案或 key">
      </div>
      <div id="cmsw-brand-blocks"></div>
    </div>
  </div>`;
}

function render() {
  const host = view.host;
  if (!host) return;
  const disabled = isWritable() ? '' : ' disabled';
  const localeSelect = host.querySelector('#cmsw-brand-locale');
  if (localeSelect) {
    localeSelect.innerHTML = localeOptions().map((item) =>
      `<option value="${esc(item.code)}"${state.locale === item.code ? ' selected' : ''}>${esc(item.label || item.code)}（${esc(item.code)}）</option>`).join('');
  }
  const brandSlots = state.slots.filter((slot) => slot.key.startsWith('brand:'));
  const brandHost = host.querySelector('#cmsw-brand-slots');
  if (brandHost) {
    brandHost.innerHTML = brandSlots.length ? brandSlots.map((slot) => brandSlotCardHTML(slot, disabled)).join('')
      : '<div class="cmsv-empty">未识别到品牌 Logo 或浏览器图标槽位（仅镜像模板页面支持图片槽位）。</div>';
  }
  const keyword = view.slotSearch.trim().toLowerCase();
  const otherSlots = state.slots.filter((slot) => !slot.key.startsWith('brand:')).filter((slot) =>
    !keyword || `${slot.label} ${slot.key}`.toLowerCase().includes(keyword));
  const listHost = host.querySelector('#cmsw-brand-slot-list');
  if (listHost) {
    listHost.innerHTML = otherSlots.slice(0, 80).map((slot) => slotRowHTML(slot, disabled)).join('') ||
      '<div class="cmsv-empty">没有匹配的图片槽位</div>';
  }
  const slotCount = host.querySelector('#cmsw-brand-slot-count');
  if (slotCount) {
    const totalOther = state.slots.length - brandSlots.length;
    const shown = Math.min(80, otherSlots.length);
    const truncateHint = otherSlots.length > shown ? ` · 仅显示前 ${shown} 个（筛选结果共 ${otherSlots.length} 个，全部 ${totalOther} 个），请用搜索缩小范围` : '';
    slotCount.textContent = `共 ${totalOther} 个 · 当前显示 ${shown} 个 · 影响页面数从高到低${truncateHint}`;
  }
  const blocks = siteBlocks();
  const blockKeyword = view.blockSearch.trim().toLowerCase();
  const blockHost = host.querySelector('#cmsw-brand-blocks');
  if (blockHost) {
    blockHost.innerHTML = blocks.filter((block) => !blockKeyword ||
      [block.label, block.original, block.value, block.key, translationOf(block, state.locale)].filter(Boolean).join(' ').toLowerCase().includes(blockKeyword))
      .map((block) => siteBlockRowHTML(block, disabled)).join('') || '<div class="cmsv-empty">没有匹配的全局文案</div>';
  }
  const blockCount = host.querySelector('#cmsw-brand-block-count');
  if (blockCount) blockCount.textContent = `共 ${blocks.length} 条 · ${state.locale === defaultLocale() ? '基础文案' : '翻译：' + localeLabel(state.locale)}`;
  updateDirtyUI();
}

function syncSiteBlocks() {
  const host = view.host;
  if (!host) return;
  host.querySelectorAll('[data-site-block]').forEach((row) => {
    const block = siteBlocks().find((item) => item.key === row.dataset.siteBlock);
    const textarea = row.querySelector('[data-site-block-value]');
    if (!block || !textarea) return;
    if (state.locale === defaultLocale()) block.value = textarea.value;
    else {
      if (!block.translations || typeof block.translations !== 'object') block.translations = {};
      block.translations[state.locale] = textarea.value;
    }
  });
}

function handleClick(event) {
  const button = event.target.closest('[data-action]');
  if (!button || !view.host.contains(button) || button.disabled) return;
  const action = button.dataset.action;
  if (action === 'slot-pick') {
    const slotKey = button.dataset.slot || '';
    const slot = state.slots.find((item) => item.key === slotKey);
    void openAssetPicker({ currentAssetId: slot && slot.asset ? slot.asset.id : 0 }).then((assetId) => {
      if (assetId) void applySlotBinding(slotKey, assetId);
    });
    return;
  }
  if (action === 'slot-reset') { void applySlotBinding(button.dataset.slot || '', 0); }
}

function handleInput(event) {
  const target = event.target;
  if (!target) return;
  if (target.matches && target.matches('[data-site-block-value]')) { syncSiteBlocks(); markSiteDirty(); return; }
  if (!target.id) return;
  if (target.id === 'cmsw-brand-slot-search') { view.slotSearch = target.value || ''; render(); return; }
  if (target.id === 'cmsw-brand-block-search') { view.blockSearch = target.value || ''; render(); return; }
}

function handleChange(event) {
  const target = event.target;
  if (!target) return;
  if (target.id === 'cmsw-brand-locale') {
    syncSiteBlocks();
    state.locale = target.value;
    syncUrl();
    emitUiRefresh();
    return;
  }
  if (target.matches && target.matches('input[type="file"][data-slot-upload]')) {
    const file = target.files && target.files[0];
    const slotKey = target.dataset.slotUpload || '';
    target.value = '';
    if (!file || !slotKey) return;
    void uploadAsset(file).then((asset) => { if (asset) void applySlotBinding(slotKey, asset.id); });
  }
}

export function mount(host) {
  view.host = host;
  view.slotSearch = '';
  view.blockSearch = '';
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
