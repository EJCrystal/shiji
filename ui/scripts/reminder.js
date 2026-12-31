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
