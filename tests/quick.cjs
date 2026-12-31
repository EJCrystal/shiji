'use strict';
const assert = require('node:assert/strict');
require('../ui/scripts/quick.js');

const at = (day, hour, minute = 0, second = 0) => new Date(2026, 11, day, hour, minute, second).getTime();
const now = at(30, 13, 2, 9) + 625; // Wednesday, local time
let checked = 0;
function check(text, title, due, repeat = 'none', intervalMinutes, from = now) {
  const expected = {title, due, repeat};
  if (intervalMinutes) expected.intervalMinutes = intervalMinutes;
  assert.deepEqual(parseQuick(text, from), expected, text);
  checked++;
}

check('30分钟后提醒我喝水', '喝水', now + 1800000);
check('下午3点开会', '开会', at(30, 15));
check('明天上午10点提交周报', '提交周报', at(31, 10));
check('明天八点十五出发', '出发', at(31, 8, 15));
check('每天九点三十吃饭', '吃饭', at(31, 9, 30), 'daily');
check('下午三点零五提醒我取件', '取件', at(30, 15, 5));
check('明天八点五分出发', '出发', at(31, 8, 5));
check('明天八点五十九出发', '出发', at(31, 8, 59));
check('下午三点一起开会', '一起开会', at(30, 15));
check('每隔1小时提醒我起来活动', '起来活动', now + 3600000, 'hourly');
check('每个小时活动', '活动', now + 3600000, 'hourly');
check('每隔半小时喝水', '喝水', now + 1800000, 'interval', 30);
check('每 45 分钟 休息', '休息', now + 2700000, 'interval', 45);
check('1个半小时后开窗', '开窗', now + 5400000);
check('一小时二十分三十秒后关火', '关火', now + 4830000);
check('5秒后，提醒我喝水', '喝水', now + 5000);
check('提醒我 10 分钟后 取快递', '取快递', now + 600000);
check('30分钟后提醒我', '', now + 1800000);
check('  每天早上八点半  早餐  ', '早餐', at(31, 8, 30), 'daily');
check('周五 8:00 报到', '报到', at(32, 8));
check('下周五 8:00 报到', '报到', at(39, 8));
check('每周五下午四点一刻整理工位', '整理工位', at(32, 16, 15), 'weekly');
check('每周三12:00开会', '开会', at(37, 12), 'weekly');
check('每周10点分享近况', '分享近况', at(37, 10), 'weekly');
check('工作日09:00早会', '早会', at(31, 9), 'weekdays');
check('每个工作日9点钟开会', '开会', at(35, 9), 'weekdays', undefined, at(32, 11));
check('明早７：３０ 取快递６０号', '取快递６０号', at(31, 7, 30));
check('每天 13:02:10 提醒我出发', '出发', at(30, 13, 2, 10), 'daily');
check('今晚12点跨年', '跨年', at(31, 0));
check('今天12:00吃饭', '吃饭', at(30, 12));
check('12:00吃饭', '吃饭', at(31, 12));

for (const s of [
  '', '提醒我喝水', '检查 10:30 的车票', '阅读30分钟', '明天提交周报', '下午3',
  '24:00开会', '下午13点开会', '12:77开会', '9:0开会', '10:00:63会议', '9点75分出门',
  '9点30分20秒开会', '12:345开会', '每隔15秒喝水', '每隔0分钟喝水', '每隔999999分钟休息',
  '八点七十五出发', '九点六十分开会', '八点三十分二十秒出门',
  '0秒后洗衣', '99999999999999999小时后吃饭'
]) check(s, s, null);

console.log('quick.js OK (' + checked + ' cases)');
