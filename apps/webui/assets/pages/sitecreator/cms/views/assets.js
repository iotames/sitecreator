/**
 * 素材库域：上传（PNG/JPEG/WebP/GIF，≤ 8 MB，内容寻址去重）、预览、引用情况与删除防护。
 */
import { state, esc, formatTime, isWritable, onUiRefresh, uploadAsset, deleteAsset, emitUiRefresh } from '../core.js';

const view = { host: null };

function previewURL(asset) {
  return String(asset.url || '').replace('/static/', '/api/sitecreator/cms/preview/static/');
}

function shellHTML() {
  const disabled = isWritable() ? '' : ' disabled';
  return `<div class="cmsw-assets">
    <div class="cmsw-section-head">
      <div><strong>素材库</strong><span class="muted"> 上传的图片保存在站点 static/uploads；在“品牌与全局”或页面装修的图片面板中把槽位替换为这里的素材。</span></div>
      <label class="btn btn-primary btn-sm cmsw-upload-btn${disabled ? ' btn-disabled' : ''}">上传图片
        <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-asset-upload${disabled}>
      </label>
    </div>
    <div class="cms-inline-hint">支持 PNG / JPEG / WebP / GIF，单张不超过 8 MB；相同内容自动去重；被槽位引用的素材不可删除（先恢复原图或替换槽位）。</div>
    <div id="cmsw-asset-grid" class="cmsw-asset-grid"></div>
  </div>`;
}

function assetCardHTML(asset, disabled) {
  const used = Number(asset.slot_count || 0);
  const slots = Array.isArray(asset.slots) ? asset.slots : [];
  const slotHint = used ? `被 ${used} 个槽位引用：${slots.join('、')}` : '未被任何槽位引用';
  return `<div class="card cmsw-asset-card" data-asset-card="${esc(asset.id)}">
    <div class="cmsw-asset-preview"><img src="${esc(previewURL(asset))}" alt="${esc(asset.filename)}" loading="lazy"></div>
    <div class="cmsw-asset-meta">
      <strong title="${esc(asset.filename)}">${esc(asset.filename)}</strong>
      <span class="muted">${esc(asset.width)}×${esc(asset.height)} · ${Math.max(1, Math.round(asset.size / 1024))} KB · ${esc(asset.mime)}</span>
      <span class="muted">上传于 ${esc(formatTime(asset.created_at))}${asset.created_by ? ' · ' + esc(asset.created_by) : ''}</span>
      <span class="cmsv-inline-hint">${esc(slotHint)}</span>
    </div>
    <div class="cmsw-asset-actions">
      <button type="button" class="btn btn-sm" data-action="asset-delete" data-asset-id="${esc(asset.id)}" title="${esc(slotHint)}"${disabled || used ? ' disabled' : ''}>删除</button>
    </div>
  </div>`;
}

function render() {
  const host = view.host;
  if (!host) return;
  const grid = host.querySelector('#cmsw-asset-grid');
  if (!grid) return;
  if (!state.assets.length) {
    grid.innerHTML = '<div class="cmsv-empty">素材库还是空的：点击右上角“上传图片”添加第一张素材。</div>';
    return;
  }
  const disabled = isWritable() ? '' : ' disabled';
  grid.innerHTML = state.assets.map((asset) => assetCardHTML(asset, disabled)).join('');
}

function handleClick(event) {
  const button = event.target.closest('[data-action="asset-delete"]');
  if (!button || button.disabled || !view.host.contains(button)) return;
  const id = Number(button.dataset.assetId);
  if (!id) return;
  if (!window.confirm('确认删除该素材文件？删除后不可恢复。')) return;
  void deleteAsset(id).then(() => emitUiRefresh());
}

function handleChange(event) {
  const target = event.target;
  if (target.matches && target.matches('input[type="file"][data-asset-upload]')) {
    const file = target.files && target.files[0];
    target.value = '';
    if (file) void uploadAsset(file);
  }
}

export function mount(host) {
  view.host = host;
  host.innerHTML = shellHTML();
  host.addEventListener('click', handleClick);
  host.addEventListener('change', handleChange);
  const off = onUiRefresh(() => render());
  render();
  return () => {
    off();
    host.removeEventListener('click', handleClick);
    host.removeEventListener('change', handleChange);
    view.host = null;
  };
}
