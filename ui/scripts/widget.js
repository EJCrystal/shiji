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
