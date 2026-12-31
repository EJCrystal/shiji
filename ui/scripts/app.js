'use strict';
const $ = selector => document.querySelector(selector);
const {day, when, countdown, repeat, views, matches, select} = taskView;
const root = $('#root'), popup = $('#popup'), layer = $('#layer');
const esc = value => String(value ?? '').replace(/[&<>"']/g, c =>
  ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'})[c]);
const post = (action, data = {}) =>
  window.webkit.messageHandlers.app.postMessage(JSON.stringify({action, ...data}));
const button = (action, glyph, text, size = 18, data = '') =>
  `<button type="button" class="icon-btn" data-act="${action}" title="${esc(text)}" aria-label="${esc(text)}" ${data}>${icon(glyph, size)}</button>`;
const taskID = t => `data-id="${esc(t.id)}"`;

const orders = {due:'按提醒时间', priority:'按优先级', created:'按创建时间'};

let tasks = [], settings = {}, categories = [], view = 'all', sort = 'due';
let today = day(Date.now()), showDone = false, delay = 0, dialog = '', focusBack;
let saving = null, toastTimeout, refreshEditor;

function toast(message) {
  const node = $('#toast');
  clearTimeout(toastTimeout);
  node.textContent = message;
  node.classList.add('show');
  toastTimeout = setTimeout(() => node.classList.remove('show'), 2600);
}
window.addEventListener('error', e => post('log', {text: `${e.message} at ${e.lineno}:${e.colno}`}));

function tick() {
  const now = Date.now();
  if (today !== day(now)) {
    today = day(now);
    render();
  }
  if (kind === 0 && !document.hidden) {
    if (!dialog && !$('#preview').hidden) preview();
    refreshEditor?.();
  }
  for (const node of document.querySelectorAll('time[data-due]')) {
    const due = Number(node.dataset.due);
    const text = countdown(due, now);
    if (node.textContent !== text) node.textContent = text;
    node.className = due <= now ? 'late' : due - now <= 600000 ? 'soon' : '';
  }
}

function render() {
  if (kind === 2) return renderReminder();
  const custom = Array.isArray(settings.lists) ? settings.lists.filter(v => typeof v === 'string') : [];
  categories = [...new Set(['工作','个人','学习', ...custom, ...tasks.map(t => t.category)])];
  if (kind === 1) return renderWidget();
  if (view.startsWith('cat:') && !categories.includes(view.slice(4))) view = 'all';
  navigation(Date.now());
  renderList();
  if (dialog === 'settings') updateSettings();
}

function closePopup() { popup.replaceChildren(); }

function prefs(patch) { post('prefs',{patch}); }

function handleClick(e) {
  const b = e.target.closest('[data-act]');
  const id = b?.closest('[data-id]')?.dataset.id;
  const t = id && tasks.find(item => item.id === id);
  if (popup.children.length) closePopup();
  if (!b || (id && !t) || (kind === 2 && e.detail > 1)) return;
  const action = b.dataset.act;
  switch (action) {
    case 'more': more(b,t); break;
    case 'toggle': case 'dismiss':
      if (e.detail <= 1) post(action,{id});
      break;
    case 'snooze': post('snooze',{id, value:Number(b.dataset.minutes)}); break;
    case 'pin': prefs({pinned:settings.pinned === false}); break;
    case 'collapse': prefs({collapsed:!settings.collapsed}); break;
    case 'min': case 'max': case 'close': case 'show': case 'install': case 'widget':
      post(action);
      break;
    default:
      if (kind === 0) handleMainClick(b, id, t);
      else if (kind === 1 && action === 'add') post('add');
      else if (kind === 1 && action === 'edit') post('edit', {id});
  }
}
function keyboard(e) {
  if (e.isComposing || e.defaultPrevented) return;
  if (e.repeat && kind === 2) {
    e.preventDefault();
    return;
  }
  if (e.key === 'Escape') {
    if (popup.children.length) closePopup();
    else if (dialog) closeDialog();
    else if (kind === 0 && pendingAI) {
      cancelSubmission();
      preview();
    } else if (kind === 0 && !$('.search').hidden) search(false);
    else if (kind === 2 && tasks[0]) post('dismiss',{id:tasks[0].id});
    return;
  }
  if (dialog) {
    if (e.key === 'Tab') {
      const nodes = [...layer.querySelectorAll('input, textarea, select, button')].filter(n => !n.disabled && n.getClientRects().length);
      const edge = e.shiftKey ? nodes[0] : nodes.at(-1);
      if (document.activeElement === edge) {
        e.preventDefault();
        (e.shiftKey ? nodes.at(-1) : nodes[0]).focus();
      }
    }
    return;
  }
  if (!e.ctrlKey || kind === 2) return;
  const key = e.key.toLowerCase();
  if (key === 'n') kind === 0 ? edit(draftDefaults()) : post('add');
  else if (key === 'f' && kind === 0) search(true);
  else if (key === 'w') post('close');
  else return;
  e.preventDefault();
}

window.receive = message => {
  if (message.version) appVersion = message.version;
  if (message.update) {
    updateInfo = message.update;
    if (dialog === 'settings') updateSettings();
  }
  if (message.aiConfig) {
    cancelSubmission();
    aiConfig = message.aiConfig;
    aiSettingsResult();
    if (dialog === 'settings') updateSettings();
    preview();
  }
  if (message.aiConfigError) aiSettingsResult(message.aiConfigError);
  if (message.aiReply) receiveAI(message.aiReply);
  if (message.error) {
    saving = null;
    if (dialog === 'settings') updateSettings();
    toast(message.error);
  }
  if (message.notice) toast(message.notice);
  if (message.tasks) {
    tasks = message.tasks;
    settings = message.settings || {};
    if (Object.hasOwn(orders, settings.sort)) sort = settings.sort;
    render();
  }
  if (message.open && kind === 0) openRequest(message.open);
  if (message.ok === 'save' && saving) saved(message.result);
  if (message.ok === 'delete') toast('已删除待办');
  if (message.ok === 'snooze' && kind !== 2) toast('已延后提醒');
};
if (kind === 0) mainShell();
document.addEventListener('click',handleClick);
document.addEventListener('keydown',keyboard);
document.addEventListener('mousedown', e => {
  if (e.button !== 0 || e.target.closest('button, input, textarea, select')) return;
  if (e.target.classList.contains('overlay')) closeDialog();
  if (e.target.dataset.edge != null) post('size', {value:Number(e.target.dataset.edge)});
  else if (e.target.closest('[data-drag]')) {
    if (e.detail === 2 && kind === 0) post('max');
    else post('drag');
  }
});
document.addEventListener('scroll',e => {
  if (!popup.contains(e.target)) closePopup();
},true);
window.addEventListener('blur', closePopup);
window.addEventListener('resize',closePopup);
document.addEventListener('visibilitychange', () => { if (!document.hidden) tick(); });
setInterval(tick,1000);
post('ready');
