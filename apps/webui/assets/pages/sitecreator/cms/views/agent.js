/**
 * 智能助手域：自然语言驱动本机 Codex 修改站点模板、静态资源与 CMS 内容。
 * 左侧会话列表；右侧状态条、消息流（含运行事件时间线与变更摘要/回滚）、输入区与快捷指令。
 * 所有网络访问经 state.ctx.api（EasyAdmin 会话 Cookie + 同源标记）。
 */
import { state, esc, errorText, formatTime, isWritable } from '../core.js';

const view = {
  host: null,
  alive: false,
  status: null,
  sessions: [],
  sessionId: '',
  detail: null,
  pollTimer: 0,
  sending: false,
  rollbackPending: '',
  creatingSession: null,
  includeContext: true,
  lastMessagesHTML: '',
  lastComposerKey: '',
};

const QUICK_PROMPTS = [
  '把首页主标题改成：',
  '把全站 Logo 换成更醒目的版本',
  '检查首页模板并修复明显的排版或文案问题',
  '在首页末尾新增一个「联系我们」区块，并给出联系方式占位',
  '把一个页面文案批量替换（写出原文 → 新文案）',
];

function notifySuccess(text) {
  if (state.ctx && state.ctx.notify && typeof state.ctx.notify.success === 'function') state.ctx.notify.success(text);
}

function notifyError(text) {
  if (state.ctx && state.ctx.notify && typeof state.ctx.notify.error === 'function') state.ctx.notify.error(text);
}

function shellHTML() {
  return `<div class="cmsa">
    <aside class="cmsa-side">
      <div class="cmsa-side-head">
        <strong>智能助手</strong>
        <button type="button" class="btn btn-primary btn-sm" id="cmsa-new">新建对话</button>
      </div>
      <div class="cmsa-side-hint">用自然语言修改模板、CSS/JS、图片与 CMS 内容；每次改动可查看并回滚。</div>
      <div id="cmsa-sessions" class="cmsa-sessions"></div>
    </aside>
    <section class="cmsa-main">
      <div id="cmsa-status" class="cmsa-status" role="status"></div>
      <div id="cmsa-messages" class="cmsa-messages"></div>
      <div class="cmsa-composer">
        <div class="cmsa-composer-top">
          <label class="cmsa-ctx-toggle"><input type="checkbox" id="cmsa-ctx" checked> 附带当前页面上下文</label>
          <span id="cmsa-ctx-text" class="cmsa-ctx-text"></span>
        </div>
        <div class="cmsa-quick" id="cmsa-quick"></div>
        <textarea id="cmsa-input" class="cmsa-input" rows="3" placeholder="例如：把首页主标题改成「新品上市」，并同步中文翻译"></textarea>
        <div class="cmsa-actions">
          <span class="cmsa-hint">Enter 发送 · Shift+Enter 换行</span>
          <button type="button" class="btn btn-primary btn-sm" id="cmsa-send">发送</button>
        </div>
      </div>
    </section>
  </div>`;
}

function statusHTML() {
  const status = view.status;
  if (!status) {
    return '<span class="cmsa-dot cmsa-dot-wait"></span><span>正在检测本机 Codex…</span>';
  }
  if (!status.available) {
    return `<span class="cmsa-dot cmsa-dot-off"></span><span>未检测到 Codex：${esc(status.reason || '请确认已安装 Codex CLI 并加入 PATH')}</span>
      <span class="cmsa-status-meta">安装后在终端运行 codex --version 确认可用，再重启服务</span>`;
  }
  const busy = status.busy ? ' · <strong>运行中</strong>' : '';
  return `<span class="cmsa-dot cmsa-dot-on"></span><span>已连接 ${esc(status.version || 'Codex')}${busy}</span>
    <span class="cmsa-status-meta">站点 ${esc(status.project || state.project || '—')} · 工作目录 ${esc(status.data_dir || '')}</span>`;
}

function sessionsHTML() {
  if (!view.sessions.length) return '<div class="cmsa-empty-side">还没有对话，点击“新建对话”开始</div>';
  return view.sessions.map((item) => {
    const active = item.id === view.sessionId ? ' active' : '';
    const meta = `${esc(formatTime(item.updated_at))}${item.message_count ? ` · ${esc(item.message_count)} 条` : ''}`;
    return `<button type="button" class="cmsa-session${active}" data-cmsa-session="${esc(item.id)}">
      <span class="cmsa-session-title">${esc(item.title || '新的对话')}</span>
      <span class="cmsa-session-meta">${meta}</span>
    </button>`;
  }).join('');
}

function actionLabel(action) {
  if (action === 'add') return '新增';
  if (action === 'modify') return '修改';
  if (action === 'delete') return '删除';
  return action || '';
}

function eventHTML(ev) {
  if (!ev) return '';
  switch (ev.kind) {
    case 'command': {
      const exit = ev.exit_code == null ? '' : ` <span class="cmsa-exit">exit ${esc(ev.exit_code)}</span>`;
      const out = ev.output ? `<pre class="cmsa-cmd-out">${esc(ev.output)}</pre>` : '';
      const suffix = ev.status === 'running' ? '（运行中）' : '';
      return `<li class="cmsa-ev cmsa-ev-command"><span class="cmsa-ev-label">命令${suffix}${exit}</span><code>${esc(ev.command || '')}</code>${out}</li>`;
    }
    case 'error':
      return `<li class="cmsa-ev cmsa-ev-error"><span class="cmsa-ev-label">错误</span>${esc(ev.text || '')}</li>`;
    case 'file':
      return `<li class="cmsa-ev"><span class="cmsa-ev-label">文件</span>${esc(ev.text || '')}</li>`;
    case 'reasoning':
      return `<li class="cmsa-ev"><span class="cmsa-ev-label">思考</span>${esc(ev.text || '')}</li>`;
    case 'turn':
      return `<li class="cmsa-ev"><span class="cmsa-ev-label">回合</span>${esc(ev.text || '')}</li>`;
    default:
      return ev.text ? `<li class="cmsa-ev">${esc(ev.text)}</li>` : '';
  }
}

function runHTML(run, rolledBack) {
  const changes = Array.isArray(run.changes) ? run.changes : [];
  const events = (Array.isArray(run.events) ? run.events : []).filter((ev) => ev && ev.kind !== 'message');
  const running = run.status === 'running';
  const statusLabel = { running: '运行中', succeeded: '已完成', failed: '失败', cancelled: '已取消' }[run.status] || run.status || '';
  const statusClass = running ? 'running' : (run.status === 'succeeded' ? 'ok' : 'bad');

  const changeList = changes.length
    ? `<div class="cmsa-changes"><div class="cmsa-changes-head">改动 ${changes.length} 个文件</div><ul>${changes.map((item) =>
      `<li><span class="cmsa-change-tag cmsa-change-${esc(item.action)}">${esc(actionLabel(item.action))}</span><code>${esc(item.path)}</code></li>`).join('')}</ul></div>`
    : (!run.cms_rollback_ready ? '' : '<div class="cmsa-changes"><div class="cmsa-changes-head">CMS 内容已修改（可回滚）</div></div>');

  const eventsHTML = events.length
    ? `<details class="cmsa-events"><summary>执行过程（${events.length} 步）</summary><ul>${events.map(eventHTML).join('')}</ul></details>`
    : '';

  const reason = !running && !run.rollback_ready && run.rollback_reason
    ? `<div class="cmsa-warn">${esc(run.rollback_reason)}</div>` : '';
  const pending = view.rollbackPending === run.id;
  const hasRollback = run.rollback_ready && (changes.length > 0 || run.cms_rollback_ready);
  const rollback = (!running && hasRollback && !rolledBack)
    ? `<button type="button" class="btn btn-sm" data-cmsa-rollback="${esc(run.id)}"${pending ? ' disabled' : ''}>${pending ? '正在回滚…' : '回滚本次修改'}</button>` : '';
  const cancel = running
    ? `<button type="button" class="btn btn-sm" data-cmsa-cancel="${esc(run.id)}">取消运行</button>` : '';
  const errorLine = run.error && run.status !== 'cancelled'
    ? `<div class="cmsa-error">${esc(run.error)}</div>` : '';
  const rolledLine = rolledBack
    ? '<div class="cmsa-rolled">本次运行已回滚，文件与 CMS 内容已恢复到运行前状态。</div>' : '';

  return `<div class="cmsa-run" data-run="${esc(run.id)}">
    <div class="cmsa-run-head">
      <span class="cmsa-run-status cmsa-run-${statusClass}">${esc(statusLabel)}</span>
      <span class="cmsa-run-id">运行 ${esc(String(run.id || '').slice(0, 12))}</span>
      <span class="cmsa-run-actions">${cancel}${rollback}</span>
    </div>
    ${errorLine}${rolledLine}${changeList}${eventsHTML}${reason}
  </div>`;
}

function renderInlineMarkdown(text) {
  return esc(text)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
}

/** 保守渲染助手回复中的标题、列表、粗体、行内代码与围栏代码块；所有文本先转义。 */
function renderMarkdown(text) {
  const lines = String(text || '').replace(/\r\n/g, '\n').split('\n');
  const out = [];
  let listItems = [];
  let inCode = false;
  let codeLines = [];
  const flushList = () => {
    if (!listItems.length) return;
    out.push('<ul class="cmsa-md-list">' + listItems.map((item) => '<li>' + item + '</li>').join('') + '</ul>');
    listItems = [];
  };
  const flushCode = () => {
    if (!inCode && !codeLines.length) return;
    out.push('<pre class="cmsa-md-code"><code>' + esc(codeLines.join('\n')) + '</code></pre>');
    codeLines = [];
    inCode = false;
  };
  lines.forEach((line) => {
    if (/^```/.test(line.trim())) {
      if (inCode) flushCode();
      else { flushList(); inCode = true; codeLines = []; }
      return;
    }
    if (inCode) { codeLines.push(line); return; }
    const trimmed = line.trim();
    if (!trimmed) { flushList(); return; }
    const heading = /^(#{1,3})\s+(.+)$/.exec(trimmed);
    if (heading) {
      flushList();
      const level = heading[1].length + 2;
      out.push('<h' + level + ' class="cmsa-md-h">' + renderInlineMarkdown(heading[2]) + '</h' + level + '>');
      return;
    }
    const bullet = /^[-*]\s+(.+)$/.exec(trimmed);
    if (bullet) { listItems.push(renderInlineMarkdown(bullet[1])); return; }
    const ordered = /^\d+[.)]\s+(.+)$/.exec(trimmed);
    if (ordered) { listItems.push(renderInlineMarkdown(ordered[1])); return; }
    flushList();
    out.push('<p class="cmsa-md-p">' + renderInlineMarkdown(trimmed) + '</p>');
  });
  flushList();
  flushCode();
  return out.join('');
}

function messagesHTML() {
  const detail = view.detail;
  if (!view.sessionId || !detail) {
    return `<div class="cmsa-welcome">
      <h3>用一句话修改站点</h3>
      <p>智能助手会调用本机已安装的 Codex CLI，在你描述后直接修改站点模板、CSS/JS 与图片，或通过平台命令修改 CMS 内容（页面文案、站点设置、内容条目、集合区块）。</p>
      <ul>
        <li>可以直接说：“把首页主标题改成……”“把博客列表每页显示 8 条”“把某个页面里所有「旧词」换成「新词」”。</li>
        <li>每次运行会先做快照：完成后可以查看改动文件清单，并一键回滚本次修改。</li>
        <li>CMS 数据通过 <code>sitecreator export / import</code> 统一入口修改，仍然会经过版本与预览同步。</li>
      </ul>
      <p class="cmsa-welcome-tip">在下方输入需求即可开始；首次使用可先点击一个快捷指令。</p>
    </div>`;
  }
  const messages = Array.isArray(detail.messages) ? detail.messages : [];
  const runs = Array.isArray(detail.runs) ? detail.runs : [];
  const runsById = {};
  runs.forEach((run) => { runsById[run.id] = run; });
  const rolledBackRuns = new Set();
  messages.forEach((message) => {
    if (message.run_id && String(message.content || '').startsWith('已回滚运行 ')) rolledBackRuns.add(message.run_id);
  });
  const renderedRuns = new Set();
  const runningRuns = runs.filter((run) => run.status === 'running');

  if (!messages.length && !runningRuns.length) {
    return `<div class="cmsa-welcome"><h3>开始这段对话</h3><p>在下方描述你想修改的页面、样式、图片或内容。每次运行都会记录改动并支持回滚。</p></div>`;
  }

  const parts = [];
  messages.forEach((message) => {
    const mine = message.role === 'user';
    const run = message.run_id ? runsById[message.run_id] : null;
    let runBlock = '';
    if (run && !renderedRuns.has(run.id)) {
      renderedRuns.add(run.id);
      runBlock = runHTML(run, rolledBackRuns.has(run.id));
    }
    const bubble = mine
      ? esc(message.content || '').replace(/\n/g, '<br>')
      : renderMarkdown(message.content || '');
    parts.push(`<div class="cmsa-msg ${mine ? 'cmsa-msg-user' : 'cmsa-msg-assistant'}">
      <div class="cmsa-bubble">${bubble}</div>
      <div class="cmsa-time">${mine ? '你' : '助手'} · ${esc(formatTime(message.created_at))}</div>
      ${runBlock}
    </div>`);
  });
  runningRuns.forEach((run) => {
    if (renderedRuns.has(run.id)) return;
    parts.push(`<div class="cmsa-msg cmsa-msg-assistant cmsa-msg-running">
      <div class="cmsa-bubble cmsa-bubble-running">正在执行：${esc(run.prompt || '')}</div>
      ${runHTML(run, rolledBackRuns.has(run.id))}
    </div>`);
  });
  return parts.join('');
}

function composerKey() {
  return [isWritable(), view.sending, view.status && view.status.available, view.sessionId].join('|');
}

function renderStatus() {
  const host = view.host;
  if (!host) return;
  const status = host.querySelector('#cmsa-status');
  if (status) status.innerHTML = statusHTML();
}

function renderSessions() {
  const host = view.host;
  if (!host) return;
  const list = host.querySelector('#cmsa-sessions');
  if (list) list.innerHTML = sessionsHTML();
}

function renderMessages(force) {
  const host = view.host;
  if (!host) return;
  const box = host.querySelector('#cmsa-messages');
  if (!box) return;
  const html = messagesHTML();
  if (!force && html === view.lastMessagesHTML) return;
  const nearBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 120;
  view.lastMessagesHTML = html;
  box.innerHTML = html;
  if (nearBottom || force) box.scrollTop = box.scrollHeight;
}

function renderComposer(force) {
  const host = view.host;
  if (!host) return;
  const key = composerKey();
  if (!force && key === view.lastComposerKey) return;
  view.lastComposerKey = key;
  const input = host.querySelector('#cmsa-input');
  const send = host.querySelector('#cmsa-send');
  const quick = host.querySelector('#cmsa-quick');
  const ctxText = host.querySelector('#cmsa-ctx-text');
  const writable = isWritable();
  const available = !view.status || view.status.available !== false;
  if (input) {
    input.disabled = !writable || view.sending;
    input.placeholder = !writable ? '当前账号没有站点编辑权限'
      : (!available ? '未检测到 Codex，暂时无法执行' : '例如：把首页主标题改成「新品上市」，并同步中文翻译');
  }
  if (send) {
    send.disabled = !writable || view.sending || !available;
    send.textContent = view.sending ? '发送中…' : '发送';
  }
  if (quick) {
    quick.innerHTML = QUICK_PROMPTS.map((prompt) =>
      `<button type="button" class="cmsa-chip" data-cmsa-quick="${esc(prompt)}">${esc(prompt)}</button>`).join('');
  }
  if (ctxText) {
    const parts = [`站点 ${state.project || '—'}`];
    if (state.page && state.page.route) parts.push(`页面 ${state.page.route}`);
    if (state.locale) parts.push(`语言 ${state.locale}`);
    ctxText.textContent = parts.join(' · ');
  }
}

function renderAll(force) {
  renderStatus();
  renderSessions();
  renderMessages(force);
  renderComposer(force);
}

function hasRunning() {
  const runs = view.detail && Array.isArray(view.detail.runs) ? view.detail.runs : [];
  return runs.some((run) => run.status === 'running');
}

function schedulePoll(delay) {
  clearTimeout(view.pollTimer);
  if (!view.alive) return;
  view.pollTimer = setTimeout(tick, delay == null ? 1500 : delay);
}

async function tick() {
  if (!view.alive) return;
  try {
    const status = await state.ctx.api.get('/api/sitecreator/agent-chat/status', { silent: true });
    if (view.alive) view.status = status;
  } catch (_) { /* 状态检测失败不打断对话 */ }
  if (view.sessionId) {
    try { await loadDetail(true); } catch (_) { /* 轮询失败下一次重试 */ }
  }
  renderStatus();
  renderComposer();
  schedulePoll(hasRunning() ? 1200 : 4000);
}

async function loadStatus() {
  try {
    view.status = await state.ctx.api.get('/api/sitecreator/agent-chat/status', { silent: true });
  } catch (err) {
    view.status = { available: false, reason: errorText(err) };
  }
  if (view.alive) { renderStatus(); renderComposer(); }
}

async function loadSessions() {
  try {
    const data = await state.ctx.api.get('/api/sitecreator/agent-chat/sessions', {
      query: { project: state.project || '' }, silent: true,
    });
    if (!view.alive) return;
    view.sessions = Array.isArray(data.items) ? data.items : [];
    renderSessions();
  } catch (err) {
    if (view.alive) notifyError('读取对话列表失败：' + errorText(err));
  }
}

async function loadDetail(force) {
  if (!view.sessionId) return;
  const data = await state.ctx.api.get('/api/sitecreator/agent-chat/session', {
    query: { id: view.sessionId }, silent: true,
  });
  if (!view.alive) return;
  view.detail = data;
  renderMessages(force);
  renderComposer();
}

async function selectSession(id) {
  if (!id) return;
  view.sessionId = id;
  view.detail = null;
  view.lastMessagesHTML = '';
  renderSessions();
  renderMessages(true);
  try {
    await loadDetail(true);
  } catch (err) {
    notifyError('读取会话失败：' + errorText(err));
  }
  schedulePoll(1500);
}

function createSessionRequest() {
  if (view.creatingSession) return view.creatingSession;
  view.creatingSession = state.ctx.api.post('/api/sitecreator/agent-chat/session', {
    project_key: state.project || '', title: '',
  }).then((data) => {
    view.sessionId = data.item.id;
    view.detail = { session: data.item, messages: [], runs: [] };
    view.lastMessagesHTML = '';
    return data.item;
  }).finally(() => {
    view.creatingSession = null;
  });
  return view.creatingSession;
}

async function createSession() {
  if (!isWritable()) { notifyError('当前账号没有站点编辑权限'); return; }
  try {
    const item = await createSessionRequest();
    await loadSessions();
    if (view.sessionId !== item.id) return;
    renderAll(true);
    schedulePoll(1500);
    const input = view.host && view.host.querySelector('#cmsa-input');
    if (input) input.focus();
  } catch (err) {
    notifyError('创建对话失败：' + errorText(err));
  }
}

async function ensureSession() {
  if (view.sessionId) return view.sessionId;
  const item = await createSessionRequest();
  await loadSessions();
  return item.id;
}

async function send() {
  if (!isWritable() || view.sending || !view.alive) return;
  if (view.status && view.status.available === false) { notifyError('未检测到 Codex，暂时无法执行'); return; }
  const input = view.host && view.host.querySelector('#cmsa-input');
  if (!input) return;
  const text = String(input.value || '').trim();
  if (!text) { notifyError('请输入要修改的内容'); input.focus(); return; }
  view.sending = true;
  renderComposer(true);
  try {
    const sessionId = await ensureSession();
    const context = {};
    if (view.includeContext) {
      if (state.page && state.page.route) context.route = state.page.route;
      if (state.locale) context.locale = state.locale;
      if (state.page && state.page.title) context.page_title = state.page.title;
      if (state.selectedKey) context.selected = state.selectedKey;
    }
    await state.ctx.api.post('/api/sitecreator/agent-chat/message', { session_id: sessionId, text, context });
    input.value = '';
    await loadSessions();
    await loadDetail(true);
    schedulePoll(400);
  } catch (err) {
    notifyError('发送失败：' + errorText(err));
  } finally {
    view.sending = false;
    if (view.alive) renderComposer(true);
  }
}

async function cancelRun(runId) {
  if (!runId) return;
  try {
    await state.ctx.api.post('/api/sitecreator/agent-chat/cancel', { run_id: runId });
    notifySuccess('已请求取消运行');
    await loadDetail(true);
    schedulePoll(400);
  } catch (err) {
    notifyError('取消失败：' + errorText(err));
  }
}

async function rollbackRun(runId) {
  if (!runId) return;
  if (!window.confirm('将把本次运行改动过的文件与 CMS 内容恢复到运行前状态，确定回滚吗？')) return;
  if (view.rollbackPending) return;
  view.rollbackPending = runId;
  renderMessages(true);
  try {
    const result = await state.ctx.api.post(
      '/api/sitecreator/agent-chat/rollback',
      { run_id: runId },
      { timeout: 180000, loadingText: '正在回滚站点改动…' },
    );
    notifySuccess(result.message || '已回滚本次修改');
    await loadDetail(true);
    await loadSessions();
    if (Array.isArray(result.warnings) && result.warnings.length) {
      result.warnings.forEach((item) => notifyError('回滚提示：' + item));
    }
  } catch (err) {
    notifyError('回滚失败：' + errorText(err));
  } finally {
    view.rollbackPending = '';
    if (view.alive) renderMessages(true);
  }
}

function onClick(event) {
  const target = event.target;
  if (!target) return;
  const session = target.closest('[data-cmsa-session]');
  if (session) { void selectSession(session.dataset.cmsaSession || ''); return; }
  if (target.closest('#cmsa-new')) { void createSession(); return; }
  if (target.closest('#cmsa-send')) { void send(); return; }
  const quick = target.closest('[data-cmsa-quick]');
  if (quick) {
    const input = view.host && view.host.querySelector('#cmsa-input');
    if (input) { input.value = quick.dataset.cmsaQuick || ''; input.focus(); }
    return;
  }
  const cancel = target.closest('[data-cmsa-cancel]');
  if (cancel) { void cancelRun(cancel.dataset.cmsaCancel || ''); return; }
  const rollback = target.closest('[data-cmsa-rollback]');
  if (rollback) { void rollbackRun(rollback.dataset.cmsaRollback || ''); }
}

function onKeydown(event) {
  if (event.key !== 'Enter' || event.shiftKey) return;
  if (!event.target || event.target.id !== 'cmsa-input') return;
  event.preventDefault();
  void send();
}

function onChange(event) {
  if (event.target && event.target.id === 'cmsa-ctx') {
    view.includeContext = !!event.target.checked;
  }
}

export function mount(host) {
  view.host = host;
  view.alive = true;
  view.status = null;
  view.sessions = [];
  view.sessionId = '';
  view.detail = null;
  view.sending = false;
  view.rollbackPending = '';
  view.creatingSession = null;
  view.lastMessagesHTML = '';
  view.lastComposerKey = '';
  view.includeContext = true;

  host.innerHTML = shellHTML();
  host.addEventListener('click', onClick);
  host.addEventListener('keydown', onKeydown);
  host.addEventListener('change', onChange);
  renderAll(true);

  void loadStatus();
  void loadSessions().then(() => {
    if (!view.alive || view.sessionId) return;
    if (view.sessions.length) void selectSession(view.sessions[0].id);
  });
  schedulePoll(4000);

  return function cleanup() {
    view.alive = false;
    clearTimeout(view.pollTimer);
    host.removeEventListener('click', onClick);
    host.removeEventListener('keydown', onKeydown);
    host.removeEventListener('change', onChange);
  };
}

export default { mount };