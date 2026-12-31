// All screens compare the actual wall clock with absolute timestamps.
(() => {
  'use strict';
  const pad = n => String(n).padStart(2, '0');
  const day = ms => new Date(ms).setHours(0, 0, 0, 0);
  const time = ms => {
    const d = new Date(ms);
    return pad(d.getHours()) + ':' + pad(d.getMinutes());
  };

  function when(ms, now, seconds) {
    const d = new Date(ms);
    seconds ??= d.getSeconds() !== 0;
    const today = day(now);
    const offset = Math.round((day(ms) - today) / 86400000);
    const year = d.getFullYear() === new Date(now).getFullYear() ? '' : d.getFullYear() + '年';
    const date = ({'-1': '昨天', 0: '今天', 1: '明天', 2: '后天'})[offset]
      || year + (d.getMonth() + 1) + '月' + d.getDate() + '日';
    return date + ' ' + time(ms) + (seconds ? ':' + pad(d.getSeconds()) : '');
  }

  function countdown(due, now) {
    const seconds = Math.ceil((due - now) / 1000);
    if (seconds <= 0) {
      const mins = Math.floor(-seconds / 60);
      if (mins < 1) return '已到时';
      if (mins >= 1440) return '已逾期 ' + Math.floor(mins / 1440) + ' 天';
      if (mins >= 60) return '已逾期 ' + Math.floor(mins / 60) + ' 小时';
      return '已逾期 ' + mins + ' 分钟';
    }
    const days = Math.floor(seconds / 86400);
    const digits = [Math.floor(seconds / 3600) % 24, Math.floor(seconds / 60) % 60, seconds % 60];
    return (days ? days + '天 ' : '') + digits.map(pad).join(':');
  }

  function repeat(t) {
    const label = {
      none: '', hourly: '每小时', daily: '每天', weekly: '每周', weekdays: '工作日',
      interval: '每 ' + t.intervalMinutes + ' 分钟'
    }[t.repeat] || '';
    return t.skipHolidays ? label + '（节假日除外）' : label;
  }

  const views = {
    all:       ['全部待办', 'list', () => true],
    today:     ['今天', 'sun', (t, now) => t.due != null && day(t.due) === day(now)],
    scheduled: ['已计划', 'calendar', t => t.due != null],
    important: ['重要', 'flag', t => t.priority === 2],
    completed: ['已完成', 'circleCheck', t => t.completed != null]
  };
  function matches(t, view, now) {
    return view.startsWith('cat:') ? t.category === view.slice(4) : views[view][2](t, now);
  }
  function select(tasks, view, query, sort, now) {
    const active = [], done = [];
    const term = query.trim().toLowerCase();
    for (const t of tasks) {
      if (!matches(t, view, now)) continue;
      if (term && ![t.title, t.notes, t.category].some(s => s.toLowerCase().includes(term))) continue;
      (t.completed == null ? active : done).push(t);
    }
    const due = t => t.due ?? Infinity;
    active.sort((a, b) =>
      (sort === 'priority' && b.priority - a.priority) ||
      (sort === 'created' && b.created - a.created) ||
      due(a) - due(b) || b.priority - a.priority || b.created - a.created);
    done.sort((a, b) => b.completed - a.completed);
    return {active, done};
  }
  globalThis.taskView = {day, time, when, countdown, repeat, views, matches, select};
})();
