// Parse only a leading schedule. Keep the original text intact on a failed match.
(() => {
  'use strict';

  const number = '[0-9零〇一二两三四五六七八九十]+';
  function integer(s) {
    if (!s) return 0;
    if (/^\d+$/.test(s)) return Number(s);
    const digits = s.replace(/[零〇一二两三四五六七八九]/g, c => '零一二三四五六七八九'.indexOf(
      c === '两' ? '二' : c === '〇' ? '零' : c));
    if (/^0?\d$/.test(digits)) return Number(digits);
    const tens = /^([1-9]?)十([1-9]?)$/.exec(digits);
    return tens ? Number(tens[1] || 1) * 10 + Number(tens[2]) : NaN;
  }

  const duration = new RegExp(
    '^(每(?:隔|个(?=小时))?\\s*)?' +
    '(?:(?:(' + number + '|半)\\s*(?:个\\s*)?)?(半?)(小时|钟头)\\s*)?' +
    '(?:(' + number + ')\\s*分钟?\\s*)?' +
    '(?:(' + number + ')\\s*秒钟?\\s*)?' +
    '((?:以|之)?后)?'
  );

  function relative(s, now) {
    const [prefix, every, hr, half, unit, min, sec, after] = duration.exec(s);
    if ((!every && !after) || (!unit && !min && !sec)) return null;
    if (unit && ((!hr && !half && !every) || (hr === '半' && half))) return null;
    let hours = hr === '半' ? 0.5 : integer(hr);
    if (half) hours += 0.5;
    if (unit && !hr && !half) hours = 1;
    const seconds = hours * 3600 + integer(min) * 60 + integer(sec);
    const due = now + seconds * 1000;
    if (!(seconds > 0 && due <= 253402127999999)) return null;
    if (!every) return {prefix, due, repeat: 'none'};
    if (seconds % 60 || seconds > 525600 * 60) return null;
    return seconds === 3600 ? {prefix, due, repeat: 'hourly'}
      : {prefix, due, repeat: 'interval', intervalMinutes: seconds / 60};
  }

  // Without 分, only consume unambiguous Chinese minutes. In 三点一起开会
  // the 一 belongs to the title, while 三点十五 and 三点零五 are times.
  const minutes = number + '分|\\d{1,2}|[一二两三四五六七八九]?十[一二三四五六七八九]?|[零〇][零〇一二三四五六七八九]';
  const clock = new RegExp(
    '^(今天|明天|后天|每天|每日|(?:每个?)?工作日|(?:每|下)?(?:周|星期)[一二三四五六日天]?|[今明每](?=[早晚]))?\\s*' +
    '(凌晨|早上?|上午|中午|下午|傍晚|晚上?)?\\s*(' + number + ')\\s*' +
    '(?::(\\d{2})(?::(\\d{2}))?|[点时]钟?(半|一刻|三刻|' + minutes + ')?)'
  );

  function localTime(s, now) {
    const match = clock.exec(s);
    if (!match) return null;
    const [prefix, day = '', period, hour, minute, second, part] = match;
    // Prevent partial matches like 12:345, 9点75分, or 3点30分20秒.
    if (/^(?:\d|秒|[.:]\d|[零〇一二两三四五六七八九十]+秒)/.test(s.slice(prefix.length))) return null;
    let h = integer(hour);
    const m = ({半: 30, 一刻: 15, 三刻: 45})[part] ?? integer(part?.replace(/分$/, '') || minute);
    const sec = integer(second);
    if (!(h < 24 && m < 60 && sec < 60)) return null;
    if (period) {
      if (h > 12 || (!h && period !== '凌晨')) return null;
      if (/^(下午|傍晚|晚)/.test(period) && h < 12) h += 12;
      if (period === '中午' && h < 11) h += 12;
      if (period === '凌晨' && h === 12) h = 0;
      if (period.startsWith('晚') && h === 12) h = 24;
    }

    const today = new Date(now);
    const weekly = /周|星期/.test(day);
    const repeat = day.endsWith('工作日') ? 'weekdays'
      : day.startsWith('每') ? (weekly ? 'weekly' : 'daily') : 'none';
    let offset = day.startsWith('明') ? 1 : day === '后天' ? 2 : 0;
    if (weekly) {
      const target = '一二三四五六日'.indexOf(day.slice(-1).replace('天', '日'));
      if (target < 0 && repeat !== 'weekly') return null;
      if (target >= 0) {
        const diff = target - (today.getDay() + 6) % 7;
        offset = day.startsWith('下') ? diff + 7 : (diff + 7) % 7;
      }
    }
    // Rebuild each local date, keeping wall-clock reminders stable across DST.
    const at = days => new Date(today.getFullYear(), today.getMonth(), today.getDate() + days, h, m, sec);
    let due = at(offset);
    if (due <= now && !day.startsWith('今')) due = at(offset += weekly ? 7 : 1);
    if (repeat === 'weekdays') {
      while ([0, 6].includes(due.getDay())) due = at(++offset);
    }
    return {prefix, due: due.getTime(), repeat};
  }

  globalThis.parseQuick = (text, nowMs = Date.now()) => {
    const title = String(text ?? '').trim();
    const original = title.replace(/^(?:请)?提醒我\s*/, '');
    const normalized = original.replace(/[０-９：]/g, c => String.fromCharCode(c.charCodeAt(0) - 0xfee0));
    const parsed = relative(normalized, nowMs) || localTime(normalized, nowMs);
    if (!parsed) return {title, due: null, repeat: 'none'};
    const {prefix, ...schedule} = parsed;
    const rest = original.slice(prefix.length).replace(/^[\s，,、:：]*(?:请?提醒我(?:一下)?[\s，,、:：]*)?/, '');
    return {title: rest, ...schedule};
  };
})();
