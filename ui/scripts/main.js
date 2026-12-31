const dateText = () => new Date().toLocaleDateString('zh-CN', {month:'long', day:'numeric', weekday:'long'});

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
  $('#entry').oninput = event => {
    cancelSubmission();
    if (event.isComposing) $('#preview').hidden = true;
    else preview();
  };
  $('#entry').oncompositionend = preview;
  $('#query').oninput = () => renderList(true);
  $('#quick').onsubmit = e => {
    e.preventDefault();
    submitQuick();
  };
}

function draftDefaults() {
  return {category:view.startsWith('cat:') ? view.slice(4) : '个人', priority:view === 'important' ? 2 : 0};
}

function draft() {
  const title = $('#entry').value.trim();
  if (!delay) return previewDraft(title);
  return {task:{title, due:Date.now() + delay * 60000, repeat:'none'}};
}

function submitQuick(reply) {
  if (saving) return;
  const title = $('#entry').value.trim();
  if (!delay && !reply && requestAI(title, submitQuick)) return preview();
  const task = delay ? draft().task : submittedTask(title, reply);
  if (!task.title) {
    preview();
    $('#entry').focus();
    return toast('请输入待办内容');
  }
  save({...draftDefaults(), ...task}, true, undefined, reply?.error);
}

function preview() {
  const {task, status} = draft();
  const label = $('#preview');
  const reminder = task?.due == null ? '' : '提醒时间　' + when(task.due, Date.now(), true);
  const text = [status, reminder, task && repeat(task)].filter(Boolean).join('　');
  label.hidden = !text;
  if (label.textContent !== text) label.textContent = text;
  $('#quick [data-act="timer"] span').textContent = delay ? delay + ' 分' : '';
  $('#quick [data-act="timer"]').classList.toggle('selected', task?.due != null);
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
       <div class="examples">${['10分钟后喝水','明天9点开会','每小时休息','会员还剩14天到期，提前1天提醒我'].map(s =>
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

function openRequest(request) {
  if (dialog === 'edit') {
    toast('请先保存或取消当前编辑');
    return;
  }
  if (request === 'settings') settingsDialog();
  if (request === 'add') edit(draftDefaults());
  if (request.startsWith('edit:')) {
    const t = tasks.find(item => item.id === request.slice(5));
    if (t) edit(t);
  }
}
function saved(t) {
  const {clearInput, isNew, input, aiError} = saving;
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
    const confirmation = t.due == null ? '已添加待办' : '已设置提醒　' + when(t.due, Date.now());
    toast(aiError ? aiError + '，已使用本地规则。' + confirmation : confirmation);
  } else toast('已保存');
}

function handleMainClick(b, id, t) {
  switch (b.dataset.act) {
    case 'view':
      cancelSubmission();
      view = b.dataset.view;
      showDone = false;
      search(false);
      navigation(Date.now());
      preview();
      break;
    case 'example':
      cancelSubmission();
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
      // Keep the original phrase so relative reminders start on submission.
      edit({...draftDefaults(), title:$('#entry').value}, delay ? delay*60 : undefined, true);
      break;
    case 'timer':
      menu(b, `<button data-act="delay" data-minutes="0">不设倒计时</button>` +
        [5,15,30,60].map(n => `<button data-act="delay" data-minutes="${n}">${n} 分钟后</button>`).join('') +
        `<button data-act="custom">${icon('timer',16)}自定义倒计时</button>
         <button data-act="clock">${icon('calendar',16)}指定时间</button>`);
      break;
    case 'delay':
      cancelSubmission();
      delay = Number(b.dataset.minutes);
      preview();
      $('#entry').focus();
      break;
    case 'custom': case 'clock': {
      cancelSubmission();
      const task = {...draftDefaults(), ...draft().task};
      if (b.dataset.act === 'custom') return edit(task, (delay || 15)*60, true);
      task.due ??= (Math.ceil(Date.now()/60000) + 30)*60000;
      edit(task, undefined, true);
      break;
    }
    case 'edit': edit(t); break;
    case 'priority': save({...t, priority:t.priority === 2 ? 0 : 2}, false, t); break;

    case 'delete':
      confirmAction('删除待办',`确定删除「${t.title}」吗？删除后无法恢复。`,'删除', () => post('delete',{id}));
      break;

    case 'new-list': newList(); break;
    case 'remove-list':
      prefs({lists:settings.lists.filter(name => name !== b.dataset.name)});
      break;

    case 'settings': settingsDialog(); break;
    case 'pref': prefs({[b.dataset.key]: b.getAttribute('aria-checked') !== 'true'}); break;
    case 'cancel': closeDialog(); break;
    case 'quit':
      confirmAction('退出时记','退出后将停止提醒。只想隐藏主窗口时，请点击右上角的关闭按钮。','退出',() => post('quit'));
      break;
  }
}
