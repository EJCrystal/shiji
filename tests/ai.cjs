'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
globalThis.workCalendar = require('../internal/workcalendar/calendar.json');
require('../ui/scripts/quick.js');

const sent = [], saved = [];
const entry = {value:'30分钟后整理合同'};
let now = new Date(2026, 11, 31, 15).getTime();
const ui = vm.createContext({
  Date: class extends Date { static now() { return now; } },
  parseQuick: text => parseQuick(text, now),
  post(action, data) { sent.push({action, ...data}); },
  save(task) { saved.push(task); },
  $: () => entry,
  delay:0, saving:null, view:'all'
});
for (const script of ['ai', 'main']) {
  const file = require.resolve('../ui/scripts/' + script + '.js');
  vm.runInContext(fs.readFileSync(file, 'utf8'), ui, {filename:file});
}
ui.preview = () => ui.draft();

// Previews, including clock ticks, never schedule work or contact the provider.
assert.equal(ui.draft().task.due, now + 1800000);
vm.runInContext('aiConfig.enabled = true', ui);
for (const text of ['', '30分钟', entry.value, '只有标题', '工作日9点开会', '每天9点开会，跳过法定节假日']) {
  assert.deepEqual(ui.previewDraft(text).task, parseQuick(text, now));
}
now += 3000;
assert.equal(ui.draft().task.due, now + 1800000);
assert.equal(sent.length, 0);

// Submit waits for AI even when the local preview matches. Repeated clicks share one request.
ui.submitQuick();
ui.submitQuick();
assert.equal(ui.draft().task, null);
assert.equal(saved.length, 0);
assert.equal(sent.length, 1);
assert.equal(sent[0].action, 'parseAI');
assert.equal(sent[0].text, entry.value);
now += 9000;
const reply = {id:sent[0].id, result:{title:'合同', due:null, seconds:3600, repeat:'none'}};
ui.receiveAI(reply);
ui.receiveAI(reply);
assert.equal(saved.length, 1);
assert.equal(saved[0].title, '合同');
assert.equal(saved[0].due, now + 3600000);

// Cancelling a submission ignores its late result and keeps the replacement local.
ui.submitQuick();
const old = sent.at(-1);
ui.cancelSubmission();
assert.equal(sent.at(-1).action, 'cancelAI');
entry.value = '代理还剩14天到期，提前5h提醒我';
ui.receiveAI({id:old.id});
assert.equal(saved.length, 1);
assert.deepEqual(ui.draft().task, parseQuick(entry.value, now));
assert.equal(sent.length, 3);

// A failed request falls back once. Manual timers and disabled AI bypass the provider.
ui.submitQuick();
ui.receiveAI({id:sent.at(-1).id, error:'AI 解析超时'});
assert.equal(saved[1].due, parseQuick(entry.value, now).due);
ui.delay = 5;
ui.submitQuick();
assert.equal(saved[2].due, now + 300000);
ui.delay = 0;
vm.runInContext('aiConfig.enabled = false', ui);
ui.submitQuick();
assert.equal(saved[3].due, saved[1].due);
assert.equal(sent.length, 4);
console.log('ai.js OK');
