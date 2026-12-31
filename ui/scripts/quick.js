// Parse a leading schedule or a trailing expiry reminder. Keep unmatched text intact.
(() => {
  'use strict';

  const maxDue = 253402127999999;
  const digit = '[0-9零〇一二两三四五六七八九十]';
  const number = digit + '+';
  function integer(s) {
    if (!s) return 0;
    if (/^\d+$/.test(s)) return Number(s);
    const digits = s.replace(/[零〇一二两三四五六七八九]/g, c => '零一二三四五六七八九'.indexOf(
      c === '两' ? '二' : c === '〇' ? '零' : c));
    if (/^0?\d$/.test(digits)) return Number(digits);
    const tens = /^([1-9]?)十([1-9]?)$/.exec(digits);
    return tens ? Number(tens[1] || 1) * 10 + Number(tens[2]) : NaN;
  }

  const timeSpan =
    '(?:(?:(' + number + '|半)\\s*(?:个\\s*)?)?(半?)(小时|钟头|h(?![a-z]))\\s*)?' +
    '(?:(' + number + ')\\s*(?:分钟?|m(?:in)?(?![a-z]))\\s*)?' +
    '(?:(' + number + ')\\s*(?:秒钟?|s(?![a-z]))\\s*)?';
  const duration = new RegExp(
    '^(每(?:隔|个(?=小时))?\\s*)?' + timeSpan + '((?:以|之)?后)?', 'i'
  );

  function durationSeconds(hr, half, unit, min, sec, every = false) {
    if (unit && ((!hr && !half && !every) || (hr === '半' && half))) return NaN;
    let hours = hr === '半' ? 0.5 : integer(hr);
    if (half) hours += 0.5;
    if (unit && !hr && !half) hours = 1;
    return hours * 3600 + integer(min) * 60 + integer(sec);
  }

  function relative(s, now) {
    const [prefix, every, hr, half, unit, min, sec, after] = duration.exec(s);
    if (!every && !after) return null;
    const seconds = durationSeconds(hr, half, unit, min, sec, every);
    const due = now + seconds * 1000;
    if (!(seconds > 0 && due <= maxDue)) return null;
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

  const holidaySuffix = /[\s，,、（(]*(?:(?:跳过|避开|排除)(?:法定)?节假日|(?:法定)?节假日除外)[）)]?[。.!！]?$/;

  function skipDate(date, repeat) {
    const pad = n => String(n).padStart(2, '0');
    const key = [date.getFullYear(), pad(date.getMonth() + 1), pad(date.getDate())].join('-');
    if (repeat === 'weekdays' && [0, 6].includes(date.getDay())) return !workCalendar.workdays.includes(key);
    return workCalendar.holidays.includes(key);
  }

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
    const skipHolidays = (repeat === 'daily' || repeat === 'weekly') && holidaySuffix.test(s);
    if (repeat === 'weekdays' || skipHolidays) {
      while (skipDate(due, repeat)) due = at(offset += weekly ? 7 : 1);
    }
    const schedule = {prefix, due: due.getTime(), repeat};
    if (skipHolidays) schedule.skipHolidays = true;
    return schedule;
  }

  const daySpan = '(' + number + ')\\s*[天日d]';
  const expiry = new RegExp(
    '(?:(还有|还?剩[下余]?)\\s*|(?<!' + digit + '|[.+-]))' + daySpan + '(?:\\s*(后))?' +
    '\\s*就?(到期|过期|截止)了?[\\s，,。]*请?提前([^/]+?)(?:/([^/]+?))?提醒我?(?:一下)?[。.!！]?$', 'i'
  );
  const leadTime = new RegExp('^(?:' + daySpan + '\\s*)?' + timeSpan + '$', 'i');

  function parseLead(text) {
    const match = leadTime.exec(text.trim());
    if (!match) return null;
    const [, count, hr, half, unit, min, sec] = match;
    const days = integer(count);
    const seconds = durationSeconds(hr, half, unit, min, sec);
    if (!Number.isFinite(days) || !Number.isFinite(seconds) || (!days && !seconds)) return null;
    return {days, seconds};
  }

  function expiryReminder(original, normalized, now) {
    const match = expiry.exec(normalized);
    if (!match) return null;
    const [, remaining, count, after, event, lead, alias] = match;
    if (!remaining && !after) return null;
    const subject = original.slice(0, match.index).replace(/[\s，,、]+$/, '');
    if (!subject) return null;

    // “还剩 N 天” includes today. “N 天后” counts from tomorrow.
    const expiryDays = integer(count) - (after ? 0 : 1);
    const advance = parseLead(lead);
    if (!advance || advance.days > expiryDays) return null;
    if (alias) {
      const alternative = parseLead(alias);
      if (!alternative || alternative.days !== advance.days || alternative.seconds !== advance.seconds) return null;
    }

    // Days follow the local calendar across DST. Hours and minutes are elapsed time.
    const end = new Date(now);
    if (!(end.setDate(end.getDate() + expiryDays) <= maxDue)) return null;
    const reminder = new Date(now);
    reminder.setDate(reminder.getDate() + expiryDays - advance.days);
    const due = reminder.getTime() - advance.seconds * 1000;
    if (due < now) return null;
    let date = `${end.getFullYear()}年${end.getMonth() + 1}月${end.getDate()}日`;
    if (advance.seconds) date += ' ' + end.toTimeString().slice(0, 5);
    return {title: `${subject} ${date}${event}`, due, repeat: 'none'};
  }

  globalThis.parseQuick = (text, nowMs = Date.now()) => {
    const title = String(text ?? '').trim();
    const original = title.replace(/^(?:请)?提醒我\s*/, '');
    const normalized = original.replace(/[０-９：／ａ-ｚＡ-Ｚ]/g, c => String.fromCharCode(c.charCodeAt(0) - 0xfee0));
    const parsed = relative(normalized, nowMs) || localTime(normalized, nowMs);
    if (!parsed) return expiryReminder(original, normalized, nowMs) || {title, due: null, repeat: 'none'};
    const {prefix, ...schedule} = parsed;
    let rest = original.slice(prefix.length).replace(/^[\s，,、:：]*(?:请?提醒我(?:一下)?[\s，,、:：]*)?/, '');
    if (schedule.repeat === 'weekdays' || schedule.skipHolidays) rest = rest.replace(holidaySuffix, '');
    return {title: rest, ...schedule};
  };
})();
