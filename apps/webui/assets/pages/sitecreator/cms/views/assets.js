/**
 * 素材库域：上传（PNG/JPEG/WebP/GIF，≤ 8 MB，内容寻址去重）、服务端搜索/筛选/分页、预览、引用情况与删除防护。
 */
import { state, esc, formatTime, isWritable, onUiRefresh, uploadAsset, deleteAsset, errorText } from '../core.js';

const view = {
  host: null,
  project: '',
  items: [],
  total: 0,
  page: 0,
  loading: false,
  q: '',
  usage: '',
  sort: 'recent',
  debounce: null,
  requestId: 0,
};

const PAGE_SIZE = 24;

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
    <div class="cmsw-asset-toolbar">
      <input id="cmsw-asset-search" class="input" type="search" placeholder="搜索文件名或素材编号…" autocomplete="off" aria-label="搜索素材">
      <select id="cmsw-asset-usage" class="select" aria-label="按使用情况筛选">
        <option value="">全部素材</option>
        <option value="used">已被页面使用</option>
        <option value="unused">未被使用</option>
      </select>
      <select id="cmsw-asset-sort" class="select" aria-label="排序方式">
        <option value="recent">最近上传</option>
        <option value="name">按文件名</option>
        <option value="size">按文件大小</option>
      </select>
      <span id="cmsw-asset-count" class="muted"></span>
    </div>
    <div id="cmsw-asset-grid" class="cmsw-asset-grid"></div>
    <div class="cmsw-asset-foot">
      <span id="cmsw-asset-status" class="muted" role="status"></span>
      <button type="button" class="btn btn-sm cmsw-hidden" id="cmsw-asset-more">加载更多</button>
    </div>
  </div>`;
}

function assetCardHTML(asset, disabled) {
  const used = Number(asset.slot_count || 0);
  const slots = Array.isArray(asset.slots) ? asset.slots : [];
  const slotHint = used ? `被 ${used} 个槽位引用：${slots.join('、')}` : '未被任何槽位引用';
  return `<div class="card cmsw-asset-card" data-asset-card="${esc(asset.id)}">
    <button type="button" class="cmsw-asset-preview" title="点击查看大图" aria-label="查看 ${esc(asset.filename)} 大图"><img src="${esc(previewURL(asset))}" alt="${esc(asset.filename)}" loading="lazy"></button>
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

function openAssetPreview(asset) {
  if (!asset) return;
  const used = Number(asset.slot_count || 0);
  const slots = Array.isArray(asset.slots) ? asset.slots : [];
  const slotHint = used ? `被 ${used} 个槽位引用：${slots.join('、')}` : '未被任何槽位引用';
  const modal = document.createElement('div');
  modal.className = 'cmsw-modal-mask';
  modal.setAttribute('role', 'dialog');
  modal.setAttribute('aria-modal', 'true');
  modal.setAttribute('aria-label', '查看素材大图');
  modal.innerHTML = `<div class="card cmsw-modal cmsw-asset-lightbox">
    <div class="cms-panel-head">
      <strong title="${esc(asset.filename)}">${esc(asset.filename)}</strong>
      <button type="button" class="btn btn-sm" data-asset-preview-close aria-label="关闭预览">关闭</button>
    </div>
    <div class="cmsw-asset-lightbox-img"><img src="${esc(previewURL(asset))}" alt="${esc(asset.filename)}"></div>
    <div class="muted cmsw-asset-lightbox-meta">${esc(asset.width)}×${esc(asset.height)} · ${Math.max(1, Math.round(asset.size / 1024))} KB · ${esc(asset.mime)}<br>${esc(slotHint)}</div>
  </div>`;
  const close = () => {
    modal.remove();
    document.removeEventListener('keydown', onKey);
  };
  const onKey = (event) => { if (event.key === 'Escape') close(); };
  modal.addEventListener('click', (event) => {
    if (event.target === modal || event.target.closest('[data-asset-preview-close]')) close();
  });
  document.addEventListener('keydown', onKey);
  document.body.appendChild(modal);
  const closeBtn = modal.querySelector('[data-asset-preview-close]');
  if (closeBtn) closeBtn.focus();
}

function render() {
  const host = view.host;
  if (!host) return;
  const grid = host.querySelector('#cmsw-asset-grid');
  if (!grid) return;
  const disabled = isWritable() ? '' : ' disabled';
  const count = host.querySelector('#cmsw-asset-count');
  if (count) count.textContent = view.loading && !view.items.length ? '加载中…' : (view.total ? `共 ${view.total} 个素材` : '');
  const more = host.querySelector('#cmsw-asset-more');
  if (more) more.classList.toggle('cmsw-hidden', view.loading || view.items.length >= view.total);
  const status = host.querySelector('#cmsw-asset-status');
  if (status) status.textContent = view.loading ? '加载中…' : (view.items.length ? `已显示 ${view.items.length} / ${view.total}` : '');
  if (!view.items.length) {
    grid.innerHTML = `<div class="cmsv-empty">${view.loading ? '正在加载素材…' : (view.q || view.usage ? '没有匹配的素材，试试其他关键词或筛选条件。' : '素材库还是空的：点击右上角“上传图片”添加第一张素材。')}</div>`;
    return;
  }
  grid.innerHTML = view.items.map((asset) => assetCardHTML(asset, disabled)).join('');
}

async function fetchAssets(reset) {
  if (view.loading && !reset) return;
  const requestId = ++view.requestId;
  view.loading = true;
  if (reset) { view.page = 0; view.items = []; }
  render();
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/assets', {
      query: { project: state.project, q: view.q, usage: view.usage, sort: view.sort, page: view.page + 1, page_size: PAGE_SIZE },
      silent: true,
    });
    if (!state.alive || requestId !== view.requestId) return;
    view.page += 1;
    view.total = Number(data.total || 0);
    view.items = view.items.concat(Array.isArray(data.items) ? data.items : []);
  } catch (err) {
    if (state.alive && requestId === view.requestId) state.ctx.notify.error('读取素材库失败：' + errorText(err));
  } finally {
    if (requestId === view.requestId) {
      view.loading = false;
      if (state.alive) render();
    }
  }
}

function handleClick(event) {
  if (!view.host || !view.host.contains(event.target)) return;
  if (event.target.closest('#cmsw-asset-more')) { void fetchAssets(false); return; }
  const preview = event.target.closest('.cmsw-asset-preview');
  if (preview) {
    const card = preview.closest('[data-asset-card]');
    const asset = card ? view.items.find((item) => String(item.id) === String(card.dataset.assetCard)) : null;
    openAssetPreview(asset);
    return;
  }
  const button = event.target.closest('[data-action="asset-delete"]');
  if (!button || button.disabled) return;
  const id = Number(button.dataset.assetId);
  if (!id) return;
  if (!window.confirm('确认删除该素材文件？删除后不可恢复。')) return;
  void deleteAsset(id).then((ok) => { if (ok) void fetchAssets(true); });
}

function handleChange(event) {
  const target = event.target;
  if (!target) return;
  if (target.id === 'cmsw-asset-usage') { view.usage = target.value; void fetchAssets(true); return; }
  if (target.id === 'cmsw-asset-sort') { view.sort = target.value; void fetchAssets(true); return; }
  if (target.matches && target.matches('input[type="file"][data-asset-upload]')) {
    const file = target.files && target.files[0];
    target.value = '';
    if (file) void uploadAsset(file).then((asset) => { if (asset) void fetchAssets(true); });
  }
}

function handleInput(event) {
  const target = event.target;
  if (!target || target.id !== 'cmsw-asset-search') return;
  if (view.debounce) clearTimeout(view.debounce);
  view.debounce = setTimeout(() => { view.q = target.value.trim(); void fetchAssets(true); }, 220);
}

export function mount(host) {
  view.host = host;
  view.project = state.project;
  view.items = [];
  view.total = 0;
  view.page = 0;
  view.loading = false;
  view.q = '';
  view.usage = '';
  view.sort = 'recent';
  host.innerHTML = shellHTML();
  host.addEventListener('click', handleClick);
  host.addEventListener('change', handleChange);
  host.addEventListener('input', handleInput);
  const off = onUiRefresh(() => { if (view.host && view.host.isConnected) render(); });
  render();
  if (state.project) void fetchAssets(true);
  return () => {
    off();
    if (view.debounce) clearTimeout(view.debounce);
    host.removeEventListener('click', handleClick);
    host.removeEventListener('change', handleChange);
    host.removeEventListener('input', handleInput);
    view.host = null;
  };
}