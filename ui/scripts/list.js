const palette = ['#5078e9', '#13ae99', '#e8a23b', '#9b77db', '#e77984', '#65aacb'];

function dot(name) {
  return `<i class="dot" style="background:${palette[categories.indexOf(name) % palette.length]}"></i>`;
}

function timer(t) {
  if (t.due == null || t.completed != null) return '';
  return `<time data-due="${t.due}" title="${t.dismissed ? '本次提醒已忽略' : '提醒时间'}　${when(t.due,Date.now())}"></time>`;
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
