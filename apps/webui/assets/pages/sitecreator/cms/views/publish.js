/**
 * 发布域：把当前工作区固化为不可变 Release 快照，经人工批准后发布上线或回滚。
 * 保存仅写工作区草稿；存在已发布版本时，公开站点始终渲染最近发布的不可变快照。
 */
import { state, esc, errorText, formatTime, isWritable, onUiRefresh, releaseApprovalEnabled } from '../core.js';

const STATUS_LABELS = {
  pending: '待审批',
  approved: '已批准',
  rejected: '已拒绝',
  published: '已发布',
  archived: '已归档',
};

const view = { host: null, project: '', items: [], activeId: 0, loading: false, busy: false };

function canPublish() {
  return !!(state.ctx && state.ctx.perm && state.ctx.perm.can('sitecreator.cms.publish'));
}

function shellHTML() {
  const disabled = isWritable() ? '' : ' disabled';
  return `<div class="cmsw-publish">
    <div class="cmsw-section-head">
      <div><strong>发布与审批</strong><span class="muted"> 将工作区草稿固化为不可变版本，经人工审批后发布上线或回滚。</span></div>
      <button type="button" class="btn btn-primary btn-sm" id="cmsw-release-create"${disabled}>提交发布候选</button>
    </div>
    <div id="cmsw-publish-active" class="cms-inline-hint" role="status"></div>
    <div class="cms-inline-hint">保存只写入工作区草稿。提交后会生成带内容、模板与静态资源校验和的不可变快照；批准并发布后公开站点才切换到该快照。</div>
    <div id="cmsw-release-list" class="cmsw-release-list"></div>
  </div>`;
}

function actionButtons(item, writable, publishable) {
  const id = esc(item.id);
  const disabled = view.busy ? ' disabled' : '';
  if (item.status === 'pending' && publishable) {
    return `<button type="button" class="btn btn-primary btn-sm" data-release-action="approve" data-release-id="${id}"${disabled}>批准</button>
      <button type="button" class="btn btn-sm" data-release-action="reject" data-release-id="${id}"${disabled}>拒绝</button>`;
  }
  if (item.status === 'approved' && publishable) {
    return `<button type="button" class="btn btn-primary btn-sm" data-release-action="publish" data-release-id="${id}"${disabled}>发布上线</button>`;
  }
  if (item.status === 'archived' && publishable && item.published_at) {
    return `<button type="button" class="btn btn-sm" data-release-action="rollback" data-release-id="${id}"${disabled}>回滚到此版本</button>`;
  }
  return '';
}

function releaseCardHTML(item, writable, publishable) {
  const status = STATUS_LABELS[item.status] || item.status;
  const active = item.active ? ' <span class="badge">当前线上版本</span>' : '';
  const decision = item.decided_by ? ` · ${esc(item.decided_by)} 于 ${esc(formatTime(item.decided_at))} 审批` : '';
  const note = item.decision_note ? `<div class="cms-inline-hint">审批备注：${esc(item.decision_note)}</div>` : '';
  const published = item.published_at ? ` · 最近生效 ${esc(formatTime(item.published_at))}` : '';
  return `<div class="card cmsw-release-card" data-release-id="${esc(item.id)}">
    <div class="cmsw-release-main">
      <div><strong>#${esc(item.id)} ${esc(status)}</strong>${active}</div>
      <div class="muted">摘要 <code>${esc(item.short_digest || item.digest)}</code> · 站点 v${esc(item.site_version)} · ${esc(item.page_count)} 页</div>
      <div class="muted">提交 ${esc(item.created_by || '—')} · ${esc(formatTime(item.created_at))}${decision}${published}</div>
      ${note}
    </div>
    <div class="cmsw-release-actions">${actionButtons(item, writable, publishable)}</div>
  </div>`;
}

function render() {
  const host = view.host;
  if (!host) return;
  const activeHost = host.querySelector('#cmsw-publish-active');
  const listHost = host.querySelector('#cmsw-release-list');
  const createButton = host.querySelector('#cmsw-release-create');
  const approvalEnabled = releaseApprovalEnabled();
  if (createButton) createButton.disabled = view.busy || !isWritable() || !approvalEnabled;
  if (!approvalEnabled) {
    if (activeHost) activeHost.textContent = '当前已关闭发布审批流程：保存草稿即即时生效于公开站点。';
    if (listHost) listHost.innerHTML = '<div class="cmsv-empty">如需启用“不可变 Release + 人工审批/发布/回滚”，请将配置 SITECREATOR_RELEASE_APPROVAL 设为 true。</div>';
    return;
  }
  if (activeHost) {
    const active = view.items.find((item) => Number(item.id) === Number(view.activeId));
    activeHost.textContent = active
      ? `当前公开版本：#${active.id} · 摘要 ${active.short_digest || active.digest} · 发布于 ${formatTime(active.published_at)}`
      : '当前尚未发布正式版本：公开站点直接渲染工作区草稿（开发直出模式）。';
  }
  if (!listHost) return;
  if (view.loading && !view.items.length) {
    listHost.innerHTML = '<div class="cmsv-empty">正在读取发布记录…</div>';
    return;
  }
  if (!view.items.length) {
    listHost.innerHTML = '<div class="cmsv-empty">还没有发布记录。点击右上角“提交发布候选”生成第一个不可变版本。</div>';
    return;
  }
  const writable = isWritable();
  const publishable = canPublish();
  listHost.innerHTML = view.items.map((item) => releaseCardHTML(item, writable, publishable)).join('');
}

async function fetchReleases() {
  view.loading = true;
  render();
  try {
    const data = await state.ctx.api.get('/api/sitecreator/cms/releases', {
      query: { project: state.project }, silent: true, timeout: 60000,
    });
    if (!state.alive) return;
    view.items = Array.isArray(data.items) ? data.items : [];
    view.activeId = Number(data.active_release_id || 0);
  } catch (err) {
    if (state.alive) state.ctx.notify.error('读取发布记录失败：' + errorText(err));
  } finally {
    view.loading = false;
    if (state.alive) render();
  }
}

async function runReleaseAction(action, id) {
  if (view.busy) return;
  if (!releaseApprovalEnabled()) {
    state.ctx.notify.error('当前未启用发布审批流程，保存草稿已即时生效');
    return;
  }
  if (action === 'create' && !window.confirm('将当前工作区草稿固化为不可变发布候选并提交审批？')) return;
  if (action === 'publish' && !window.confirm('确认将该版本发布到公开站点？')) return;
  if (action === 'rollback' && !window.confirm('确认回滚到该发布版本？')) return;
  let note = '';
  if (action === 'reject') {
    const input = window.prompt('拒绝原因（可选）', '');
    if (input === null) return;
    note = input;
  }
  view.busy = true;
  render();
  try {
    let data;
    if (action === 'create') {
      data = await state.ctx.api.post('/api/sitecreator/cms/releases', {}, { query: { project: state.project }, timeout: 120000 });
      state.ctx.notify.success('已生成发布候选 #' + (data.item ? data.item.id : '') + '，等待审批');
    } else {
      const payload = action === 'approve' || action === 'reject' ? { note } : {};
      data = await state.ctx.api.post(`/api/sitecreator/cms/releases/${id}/${action}`, payload, {
        query: { project: state.project }, timeout: 120000,
      });
      const labels = { approve: '已批准', reject: '已拒绝', publish: '已发布上线', rollback: '已回滚并生效' };
      state.ctx.notify.success((labels[action] || '操作完成') + '：#' + id);
      void data;
    }
  } catch (err) {
    if (state.alive) state.ctx.notify.error('发布操作失败：' + errorText(err));
  } finally {
    view.busy = false;
    await fetchReleases();
  }
}

function handleClick(event) {
  if (!view.host || !view.host.contains(event.target)) return;
  if (event.target.closest('#cmsw-release-create')) {
    void runReleaseAction('create', 0);
    return;
  }
  const button = event.target.closest('[data-release-action]');
  if (!button || button.disabled) return;
  const action = button.dataset.releaseAction || '';
  const id = Number(button.dataset.releaseId || 0);
  if (!action || !id) return;
  void runReleaseAction(action, id);
}

export function mount(host) {
  view.host = host;
  view.project = state.project;
  view.items = [];
  view.activeId = 0;
  view.loading = false;
  view.busy = false;
  host.innerHTML = shellHTML();
  host.addEventListener('click', handleClick);
  const off = onUiRefresh(() => {
    if (!view.host || !view.host.isConnected) return;
    if (view.project !== state.project) {
      view.project = state.project;
      if (releaseApprovalEnabled()) void fetchReleases();
      return;
    }
    render();
  });
  render();
  if (state.project && releaseApprovalEnabled()) void fetchReleases();
  return () => {
    off();
    host.removeEventListener('click', handleClick);
    view.host = null;
  };
}
