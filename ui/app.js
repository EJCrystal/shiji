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
const dateText = () => new Date().toLocaleDateString('zh-CN', {month:'long', day:'numeric', weekday:'long'});
const orders = {due:'按提醒时间', priority:'按优先级', created:'按创建时间'};
const palette = ['#5078e9', '#13ae99', '#e8a23b', '#9b77db', '#e77984', '#65aacb'];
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

function mainShell() {
  root.innerHTML = `
    <aside>
      <div class="brand" data-drag><span class="logo"></span>时记</div>
      <nav aria-label="视图"></nav>
      <div class="lists-head">我的清单${button('new-list','plus','新建清单',17)}</div>
      <div id="lists"></div>
      <div id="progress"></div>
      <div class="utilities">
        <button data-act="settings">${icon('settings',17)}设置</button>
        ${button('quit','power','退出时记',17)}
      </div>
    </aside>
    <main>
      <header class="landscape" data-drag>
        <div class="chrome">
          <div class="search" hidden>${icon('search',16)}<input id="query" aria-label="搜索当前清单" placeholder="搜索当前清单" autocomplete="off">${button('clear-query','close','结束搜索',15)}</div>
          ${button('search','search','搜索当前清单 (Ctrl+F)')}
          <button data-act="widget">${icon('widget',17)}悬浮窗</button>
          <span class="divider"></span>
          ${button('min','minimize','最小化',17)}
          ${button('max','maximize','最大化或还原',16)}
          ${button('close','close','关闭窗口，继续后台提醒',17)}
        </div>
        <h1></h1><div id="date"></div>
      </header>
      <div class="composer">
        <form id="quick" autocomplete="off">
          ${button('add','plus','新建待办 (Ctrl+N)',23)}
          <input id="entry" aria-label="快速添加待办" placeholder="添加待办，试试「30分钟后喝水」">
          <button type="button" data-act="timer" title="倒计时与定时提醒" aria-label="倒计时与定时提醒">${icon('timer',20)}<span></span></button>
          ${button('details','sliders','详细设置')}
          <button type="submit" class="primary">添加${icon('enter',15)}</button>
        </form>
        <div id="preview" role="status" hidden></div>
      </div>
      <div id="results"></div>
    </main>
    ${['nw','n','ne','w','e','sw','s','se'].map((edge, i) =>
      `<div class="edge ${edge}" data-edge="${i}"></div>`).join('')}`;
  $('#entry').oninput = preview;
  $('#query').oninput = () => renderList(true);
  $('#quick').onsubmit = e => {
    e.preventDefault();
    const t = draft();
    if (!t.title) {
      $('#entry').focus();
      toast('请输入待办内容');
      return;
    }
    save(t, true);
  };
}

function draft() {
  const raw = $('#entry').value.trim();
  const t = delay ? {title: raw, due: Date.now() + delay * 60000, repeat: 'none'} : parseQuick(raw);
  t.category = view.startsWith('cat:') ? view.slice(4) : '个人';
  t.priority = view === 'important' ? 2 : 0;
  return t;
}

function preview() {
  const t = draft();
  const label = $('#preview');
  label.hidden = t.due == null;
  const text = label.hidden ? '' : '提醒时间　' + when(t.due, Date.now(), true) + (repeat(t) ? '　' + repeat(t) : '');
  if (label.textContent !== text) label.textContent = text;
  $('#quick [data-act="timer"] span').textContent = delay ? delay + ' 分' : '';
  $('#quick [data-act="timer"]').classList.toggle('selected', t.due != null);
}

function dot(name) {
  return `<i class="dot" style="background:${palette[categories.indexOf(name) % palette.length]}"></i>`;
}
function navigation(now) {
  const active = tasks.filter(t => t.completed == null);
  function item(key, glyph, label, total) {
    return `<button data-act="view" data-view="${esc(key)}" aria-current="${view === key}">
      ${glyph}<span class="truncate">${esc(label)}</span><small>${total || ''}</small></button>`;
  }
  $('nav').innerHTML = Object.entries(views).map(([key, [label, glyph]]) =>
    item(key, icon(glyph,19), label, key === 'completed' ? tasks.length - active.length :
      active.filter(t => matches(t, key, now)).length)).join('');
  $('#lists').innerHTML = categories.map(name => {
    const key = 'cat:' + name;
    const removable = !['工作','个人','学习'].includes(name) && !tasks.some(t => t.category === name);
    return `<div class="category">${item(key, dot(name), name, active.filter(t => t.category === name).length)}
      ${removable ? button('remove-list','close','移除空清单',14,`data-name="${esc(name)}"`) : ''}</div>`;
  }).join('');
  const completed = tasks.filter(t => t.completed != null && day(t.completed) === today).length;
  const total = completed + active.filter(t => t.due == null ? day(t.created) === today : day(t.due) <= today).length;
  $('#progress').innerHTML = `<span class="ring" style="--pct:${total ? 100*completed/total : 0}%">${icon('check',17)}</span>
    <div>今日进度<small>${completed} / ${total} 已完成</small></div>`;
  const title = view.startsWith('cat:') ? view.slice(4) : views[view][0];
  $('h1').textContent = title;
  $('h1').title = title;
  $('#date').textContent = dateText();
  const widget = $('.chrome [data-act="widget"]');
  widget.setAttribute('aria-pressed', String(!!settings.widget));
  widget.title = settings.widget ? '隐藏悬浮窗' : '显示悬浮窗';
}

function timer(t) {
  if (t.due == null || t.completed != null) return '';
  return `<time data-due="${t.due}" title="${t.dismissed ? '本次提醒已忽略' : '提醒时间'}　${when(t.due,Date.now())}"></time>`;
}
function tick() {
  const now = Date.now();
  if (today !== day(now)) {
    today = day(now);
    render();
  }
  if (kind === 0 && !document.hidden) {
    if (!$('#preview').hidden) preview();
    refreshEditor?.();
  }
  for (const node of document.querySelectorAll('time[data-due]')) {
    const due = Number(node.dataset.due);
    const text = countdown(due, now);
    if (node.textContent !== text) node.textContent = text;
    node.className = due <= now ? 'late' : due - now <= 600000 ? 'soon' : '';
  }
}
function row(t, now, mini = false) {
  const done = t.completed != null;
  const hint = mini ? '' : done ? '完成于 ' + when(t.completed, now, false) :
    t.due != null ? when(t.due, now) + (t.dismissed ? ' · 已忽略' : '') : '';
  const flag = ['普通','中','高'][t.priority];
  return `<article class="row${done ? ' done' : ''}" ${taskID(t)}>
    <button class="check" data-act="toggle" aria-label="${done ? '恢复' : '完成'} ${esc(t.title)}">${icon('check',14)}</button>
    <button class="body" data-act="edit" aria-label="编辑 ${esc(t.title)}" title="${esc(t.title + (t.notes ? '\n' + t.notes : ''))}">
      <span class="name truncate">${esc(t.title)}</span>
      <span class="meta">
        ${dot(t.category)}<span class="truncate">${esc(t.category)}</span>
        ${hint ? `${icon('clock',13)}<span>${hint}</span>` : ''}
        ${!done && repeat(t) ? `${icon('repeat',13)}<span>${repeat(t)}</span>` : ''}
        ${t.notes ? icon('list',13) : ''}
      </span>
    </button>
    ${timer(t)}
    ${mini ? '' : button('priority','flag',`优先级${flag}，点击切换重要标记`,17,`data-priority="${t.priority}"`)}
    ${button('more','more','更多操作',18)}
  </article>`;
}

function empty(searching) {
  const first = !tasks.length && view === 'all' && !searching;
  const title = searching ? '没有匹配的待办' : view === 'completed' ? '还没有已完成的待办' :
    first ? '记下第一件待办' : '这份清单已清空';
  return `<div class="empty"><div class="illustration">
    <svg width="160" height="112" viewBox="0 0 160 112" aria-hidden="true">
      <ellipse cx="79" cy="98" rx="61" ry="6" fill="#e8effd"/>
      <path fill="#f0f5ff" d="M25 88C-8 50 56 7 101 18c45 10 53 61 23 74Z"/>
      <g transform="rotate(-9 74 55)">
        <rect x="42" y="13" width="64" height="82" rx="8" fill="#95aff8"/>
        <rect x="46" y="16" width="56" height="74" rx="6" fill="white"/>
        <rect x="60" y="8" width="28" height="14" rx="4" fill="#5880e8"/>
        <path d="M55 37l3 3 6-7m-9 20 3 3 6-7m-9 20 3 3 6-7" fill="none" stroke="#5d8cfc" stroke-width="2.6" stroke-linecap="round"/>
        <path d="M70 37h22M70 53h19M70 69h13" stroke="#cedefc" stroke-width="4" stroke-linecap="round"/>
      </g>
      <circle cx="110" cy="74" r="24" fill="#fff" stroke="#567be6" stroke-width="5"/>
      <path d="M110 59v16l10 5" stroke="#405997" fill="none" stroke-width="3.5" stroke-linecap="round"/>
      <path d="M28 25v12m-6-6h12m95-5v8m-4-4h8" stroke="#f4ba5c" stroke-width="3" stroke-linecap="round"/>
    </svg></div>
    <strong>${title}</strong>
    ${searching ? '<button data-act="clear-query">清除搜索</button>' :
      view === 'completed' ? '<p>勾选待办后，可以在这里查看和恢复。</p>' :
      `<p>输入内容后按回车添加，也可以试试这些提醒</p>
       <div class="examples">${['10分钟后喝水','明天9点开会','每小时休息'].map(s =>
         `<button data-act="example">${s}</button>`).join('')}</div>`}
    </div>`;
}

function renderList(reset = false) {
  const now = Date.now();
  const query = $('#query').value;
  const {active, done} = select(tasks, view, query, sort, now);
  const onlyDone = view === 'completed';
  const expanded = onlyDone || showDone || !!query;
  const top = reset ? 0 : $('.scroll')?.scrollTop || 0;
  $('#results').innerHTML = `
    <div class="list-head"><strong>${onlyDone ? '已完成' : '待处理'}</strong><span>${onlyDone ? done.length : active.length}</span>
    ${onlyDone ? '' : `<button data-act="sort">${icon('sort',16)}${orders[sort]}${icon('chevron',13)}</button>`}</div>
    <div class="scroll">
      ${active.map(t => row(t,now)).join('')}
      ${done.length && !onlyDone ? `<button class="fold" data-act="fold" aria-expanded="${expanded}">${icon('chevron',15)}已完成 ${done.length}</button>` : ''}
      ${expanded ? done.map(t => row(t,now)).join('') : ''}
      ${!active.length && !done.length ? empty(!!query) : ''}
    </div>`;
  $('.scroll').scrollTop = top;
  tick();
}
function renderWidget() {
  const now = Date.now();
  const {active} = select(tasks,'all','','due',now);
  const top = $('.widget-list')?.scrollTop || 0;
  const folded = !!settings.collapsed;
  const next = active.find(t => t.due != null && !t.dismissed) || active[0];
  root.innerHTML = `<div class="widget${folded ? ' folded' : ''}">
    <header class="landscape" data-drag>
      <button data-act="show" title="打开时记"><span class="logo"></span>${folded ? '' : '时记'}</button>
      ${folded ? `<div class="peek truncate">${esc(next?.title || '没有待处理的事项')}</div>${next ? timer(next) : ''}` :
        `<small>${active.length} 项待办</small><span class="spacer"></span>`}
      ${folded ? '' : button('pin','pin',settings.pinned === false ? '置顶' : '取消置顶',16,`aria-pressed="${settings.pinned !== false}"`)}
      ${button('add','plus','新建待办',18)}
      ${button('collapse',folded ? 'expand' : 'minimize',folded ? '展开清单' : '折叠清单',16)}
      ${button('close','close','隐藏悬浮窗',16)}
    </header>
    ${folded ? '' : `<div class="widget-list">${active.map(t => row(t,now,true)).join('') ||
      `<div class="empty">${icon('circleCheck',36)}<strong>没有待处理的事项</strong><button data-act="add">添加待办</button></div>`}</div>
      <button class="open-main" data-act="show">${icon('expand',15)}打开主窗口</button>`}
    </div>`;
  if (!folded) $('.widget-list').scrollTop = top;
  tick();
}
function renderReminder() {
  const t = tasks[0];
  if (!t) { root.replaceChildren(); return; }
  root.innerHTML = `<section class="alarm" ${taskID(t)}>
    <header data-drag>${icon('bell',20)}到时提醒
      <small>${tasks.length > 1 ? '还有 ' + (tasks.length - 1) + ' 项' : '时记'}</small>
      ${button('dismiss','close','忽略本次提醒',17)}
    </header>
    <div class="detail">
      <h2>${esc(t.title)}</h2>
      <div class="meta"><span class="truncate">${esc(t.category)}</span>${icon('clock',14)}${when(t.due,Date.now())}</div>
      ${t.notes ? `<p>${esc(t.notes)}</p>` : ''}
    </div>
    <div class="snoozes">稍后提醒${[5,10,30].map(n =>
      `<button data-act="snooze" data-minutes="${n}">${n} 分钟</button>`).join('')}</div>
    <footer><button class="secondary" data-act="dismiss">忽略本次</button>
      <button class="primary" data-act="toggle">${icon('check')}标记完成</button></footer>
  </section>`;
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
function menu(anchor, content) {
  const bounds = anchor.getBoundingClientRect();
  popup.innerHTML = `<div class="menu">${content}</div>`;
  const node = popup.firstElementChild;
  const x = Math.max(6, Math.min(bounds.right - node.offsetWidth, innerWidth - node.offsetWidth - 6));
  const y = bounds.bottom + node.offsetHeight + 8 > innerHeight ?
    bounds.top - node.offsetHeight - 5 : bounds.bottom + 5;
  node.style.left = x + 'px';
  node.style.top = Math.max(6, y) + 'px';
  node.querySelector('button')?.focus({preventScroll:true});
}

function more(anchor, task) {
  const snoozes = task.completed == null && task.due != null && task.due <= Date.now() ?
    [5,10,30].map(n => `<button data-act="snooze" data-minutes="${n}">${icon('timer',16)}${n} 分钟后提醒</button>`).join('') : '';
  menu(anchor, `<div ${taskID(task)}>
    <button data-act="edit">${icon('edit',16)}编辑待办</button>${snoozes}
    ${kind === 0 ? `<button data-act="delete" class="danger">${icon('trash',16)}删除待办</button>` : ''}
    </div>`);
}
function startDialog(type) {
  closePopup();
  if (!dialog) focusBack = document.activeElement;
  dialog = type;
  root.inert = true;
}
function closeDialog() {
  if (saving) return;
  refreshEditor = undefined;
  layer.replaceChildren();
  root.inert = false;
  dialog = '';
  if (focusBack?.isConnected) focusBack.focus({preventScroll:true});
}
function modal(type, title, body, actions = '') {
  startDialog(type);
  layer.innerHTML = `<div class="overlay">
    <form class="modal basic" role="dialog" aria-modal="true" aria-labelledby="modal-title">
      <header><h2 id="modal-title">${title}</h2>${button('cancel','close','关闭')}</header>
      ${body}${actions ? `<footer><button type="button" data-act="cancel" class="secondary">取消</button>${actions}</footer>` : ''}
    </form></div>`;
  const form = $('.basic');
  form.onsubmit = e => e.preventDefault();
  (form.querySelector('input[type="text"]') || form.querySelector('button')).focus();
  return form;
}
function confirmAction(title, body, action, onConfirm) {
  const form = modal('confirm',title,`<p>${esc(body)}</p>`,`<button type="submit" class="primary red">${action}</button>`);
  form.onsubmit = e => {
    e.preventDefault();
    closeDialog();
    onConfirm();
  };
}
function save(task, clearInput, original) {
  if (saving) return;
  saving = {clearInput, isNew:!task.id, input: $('#entry').value};
  post('save', {task, original});
}
function edit(task, seconds, fromEntry = false) {
  if (kind === 1) return post('edit', {id:task.id});
  startDialog('edit');
  refreshEditor = openEditor({task, categories, countdownSeconds:seconds, onCancel:closeDialog,
    onSave: result => save(result, fromEntry, task.id ? task : undefined)});
}
function settingsDialog() {
  const toggles = [
    ['notify','系统通知','到时弹窗始终开启'],
    ['sound','提示音','提醒到期时播放系统提示音'],
    ['autostart','登录时启动','登录桌面后在后台运行'],
    ['widget','显示悬浮窗','关闭主窗口后仍可查看清单'],
    ['pinned','悬浮窗置顶','在其他窗口上方显示']
  ];
  modal('settings','设置',
    toggles.map(([key,title,desc]) => `<div class="pref">
      <div>${title}<small>${desc}</small></div>
      <button type="button" class="switch" role="switch" aria-label="${title}" data-act="pref" data-key="${key}"></button></div>`).join('') +
    `<label class="pref">悬浮窗不透明度<input type="range" min="40" max="100" step="5" id="opacity"><output></output></label>
     <div class="pref"><div>应用菜单<small>在系统应用列表中搜索「时记」</small></div>
     <button type="button" class="secondary" data-act="install">添加快捷方式</button></div>`);
  updateSettings();
  $('#opacity').oninput = e => $('.pref output').value = e.target.value + '%';
  $('#opacity').onchange = e => prefs({opacity:Number(e.target.value)});
}
function updateSettings() {
  const flags = {notify:true, sound:true, pinned:true, ...settings};
  for (const b of layer.querySelectorAll('[data-key]')) {
    b.setAttribute('aria-checked', String(!!flags[b.dataset.key]));
  }
  $('#opacity').value = settings.opacity ?? 100;
  $('.pref output').value = $('#opacity').value + '%';
}

function prefs(patch) { post('prefs',{patch}); }
function newList() {
  const form = modal('list', '新建清单',
    '<input type="text" placeholder="清单名称" aria-label="清单名称" name="category" maxlength="64" required>',
    '<button type="submit" class="primary">创建</button>');
  form.onsubmit = e => {
    e.preventDefault();
    const name = form.elements.category.value.trim();
    if (!name || categories.includes(name)) return toast(name ? '清单已存在' : '请输入清单名称');
    prefs({lists:[...(settings.lists || []), name]});
    closeDialog();
    view = 'cat:' + name;
    search(false);
    $('#entry').focus();
  };
}

function search(open) {
  $('.search').hidden = !open;
  $('[data-act="search"]').hidden = open;
  if (open) {
    $('#query').focus();
    $('#query').select();
  } else {
    $('#query').value = '';
    renderList(true);
  }
}
function handleClick(e) {
  const b = e.target.closest('[data-act]');
  const id = b?.closest('[data-id]')?.dataset.id;
  const t = id && tasks.find(item => item.id === id);
  if (popup.children.length) closePopup();
  if (!b || (id && !t) || (kind === 2 && e.detail > 1)) return;
  const action = b.dataset.act;
  switch (action) {
    case 'view':
      view = b.dataset.view;
      showDone = false;
      search(false);
      navigation(Date.now());
      preview();
      break;
    case 'example':
      $('#entry').value = b.textContent;
      delay = 0;
      preview();
      $('#entry').focus();
      break;
    case 'search': search(true); break;
    case 'clear-query': search(false); break;
    case 'fold': showDone = !showDone; renderList(); break;
    case 'sort':
      menu(b, Object.entries(orders).map(([value,label]) =>
        `<button data-act="order" data-value="${value}">${label}${sort === value ? icon('check',15) : ''}</button>`).join(''));
      break;
    case 'order':
      sort = b.dataset.value;
      renderList(true);
      prefs({sort});
      break;
    case 'add': case 'details':
      if (kind === 1) post('add');
      // Keep the original phrase so relative reminders start on submission.
      else edit({...draft(), title:$('#entry').value, due:null, repeat:'none'}, delay ? delay*60 : undefined, true);
      break;
    case 'timer':
      menu(b, `<button data-act="delay" data-minutes="0">不设倒计时</button>` +
        [5,15,30,60].map(n => `<button data-act="delay" data-minutes="${n}">${n} 分钟后</button>`).join('') +
        `<button data-act="custom">${icon('timer',16)}自定义倒计时</button>
         <button data-act="clock">${icon('calendar',16)}指定时间</button>`);
      break;
    case 'delay':
      delay = Number(b.dataset.minutes);
      preview();
      $('#entry').focus();
      break;
    case 'custom': edit(draft(), (delay || 15)*60, true); break;
    case 'clock': {
      const task = draft();
      task.due ??= (Math.ceil(Date.now()/60000) + 30)*60000;
      edit(task, undefined, true);
      break;
    }
    case 'edit': edit(t); break;
    case 'priority': save({...t, priority:t.priority === 2 ? 0 : 2}, false, t); break;
    case 'more': more(b,t); break;
    case 'delete':
      confirmAction('删除待办',`确定删除「${t.title}」吗？删除后无法恢复。`,'删除', () => post('delete',{id}));
      break;
    case 'toggle': case 'dismiss':
      if (e.detail <= 1) post(action,{id});
      break;
    case 'snooze': post('snooze',{id, value:Number(b.dataset.minutes)}); break;
    case 'new-list': newList(); break;
    case 'remove-list':
      prefs({lists:settings.lists.filter(name => name !== b.dataset.name)});
      break;
    case 'pin': prefs({pinned:settings.pinned === false}); break;
    case 'collapse': prefs({collapsed:!settings.collapsed}); break;
    case 'settings': settingsDialog(); break;
    case 'pref': prefs({[b.dataset.key]: b.getAttribute('aria-checked') !== 'true'}); break;
    case 'cancel': closeDialog(); break;
    case 'quit':
      confirmAction('退出时记','退出后将停止提醒。只想隐藏主窗口时，请点击右上角的关闭按钮。','退出',() => post('quit'));
      break;
    case 'min': case 'max': case 'close': case 'show': case 'install': case 'widget':
      post(action);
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
    else if (kind === 0 && !$('.search').hidden) search(false);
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
  if (key === 'n') kind === 0 ? edit({category:draft().category, priority:draft().priority}) : post('add');
  else if (key === 'f' && kind === 0) search(true);
  else if (key === 'w') post('close');
  else return;
  e.preventDefault();
}
function openRequest(request) {
  if (dialog === 'edit') {
    toast('请先保存或取消当前编辑');
    return;
  }
  if (request === 'settings') settingsDialog();
  if (request === 'add') edit({category:draft().category, priority:draft().priority});
  if (request.startsWith('edit:')) {
    const t = tasks.find(item => item.id === request.slice(5));
    if (t) edit(t);
  }
}
function saved(t) {
  const {clearInput, isNew, input} = saving;
  saving = null;
  if (dialog === 'edit') closeDialog();
  if (clearInput && $('#entry').value === input) {
    $('#entry').value = '';
    delay = 0;
    preview();
    $('#entry').focus();
  }
  if (isNew) {
    if (view === 'completed' || !matches(t,view,Date.now())) view = 'all';
    search(false);
    navigation(Date.now());
    toast(t.due == null ? '已添加待办' : '已设置提醒　' + when(t.due, Date.now()));
  } else toast('已保存');
}

window.receive = message => {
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
