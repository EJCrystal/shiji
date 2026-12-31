'use strict';
const assert = require('node:assert/strict');
require('../ui/scripts/tasks.js');

const {countdown, when, repeat, select} = taskView;
const now = new Date(2026, 11, 31, 23, 0, 1).getTime();
for (const [offset, text] of [
  [1, '00:00:01'], [1001, '00:00:02'], [3600000, '01:00:00'],
  [86400000, '1天 00:00:00'], [183845000, '2天 03:04:05'],
  [0, '已到时'], [-59999, '已到时'], [-60000, '已逾期 1 分钟'],
  [-3600000, '已逾期 1 小时'], [-86400000, '已逾期 1 天']
]) assert.equal(countdown(now + offset, now), text);
assert.equal(when(now, now, true), '今天 23:00:01');
assert.equal(when(now + 3600000, now), '明天 00:00:01');
assert.equal(when(now + 3600000, now, false), '明天 00:00');
assert.equal(when(now + 3 * 86400000 - 1000, now), '2027年1月3日 23:00');
assert.equal(repeat({repeat:'interval', intervalMinutes:25}), '每 25 分钟');
assert.equal(repeat({repeat:'weekly', skipHolidays:true}), '每周（节假日除外）');

const defaults = {notes:'', priority:0, category:'个人', due:null, completed:null};
const rows = [
  {title:'散步', created:1},
  {title:'写周报', created:3, category:'工作', notes:'查看 PR', due:now + 60000},
  {title:'订车票', created:2, priority:2, due:now + 3600000},
  {title:'取件', created:4, completed:now},
  {title:'买菜', created:5, completed:now - 1000}
].map(t => ({...defaults, ...t}));
function titles(view, query = '', sort = 'due', at = now) {
  const {active, done} = select(rows, view, query, sort, at);
  return [...active, ...done].map(t => t.title);
}
assert.deepEqual(titles('all'), ['写周报','订车票','散步','取件','买菜']);
assert.deepEqual(titles('all', '', 'priority'), ['订车票','写周报','散步','取件','买菜']);
assert.deepEqual(titles('all', '', 'created'), ['写周报','订车票','散步','取件','买菜']);
assert.deepEqual(titles('today'), ['写周报']);
assert.deepEqual(titles('today', '', 'due', now + 3600000), ['订车票']);
assert.deepEqual(titles('scheduled'), ['写周报','订车票']);
assert.deepEqual(titles('important'), ['订车票']);
assert.deepEqual(titles('completed'), ['取件','买菜']);
assert.deepEqual(titles('cat:工作', ' pr '), ['写周报']);
assert.deepEqual(titles('cat:个人', '周报'), []);
assert.deepEqual(titles('all', '工作'), ['写周报']);
assert.deepEqual(titles('all', '票'), ['订车票']);
console.log('tasks.js OK');
