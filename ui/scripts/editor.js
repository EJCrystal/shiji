(() => {
  'use strict';

  const pad = n => String(n).padStart(2, '0');
  const localDate = d => [d.getFullYear(), pad(d.getMonth() + 1), pad(d.getDate())].join('-');
  const localTime = d => [d.getHours(), d.getMinutes(), d.getSeconds()].map(pad).join(':');
  const maxDue = 253402127999999;
  const repeats = {
    none: '不重复', hourly: '每小时', daily: '每天', weekdays: '工作日',
    weekly: '每周', interval: '自定义间隔'
  };

  window.openEditor = ({task = {}, categories = [], countdownSeconds, onSave, onCancel}) => {
    const layer = document.getElementById('layer');
    layer.innerHTML = `
      <div class="overlay">
        <form class="modal editor" role="dialog" aria-modal="true" aria-labelledby="editor-heading" novalidate>
          <header>
            <h2 id="editor-heading">${task.id ? '编辑待办' : '新建待办'}</h2>
            <button type="button" class="icon-btn" name="cancel" aria-label="关闭">${icon('close')}</button>
          </header>
          <input name="title" aria-label="标题" required autocomplete="off" placeholder="要做什么？">
          <textarea name="notes" aria-label="备注" rows="2" placeholder="添加备注（选填）"></textarea>
          <div class="editor-pair">
            <label>清单
              <input name="category" list="editor-lists" autocomplete="off" placeholder="选择或输入清单名称">
              <datalist id="editor-lists"></datalist>
            </label>
            <label>优先级
              <select name="priority">
                <option value="0">普通</option><option value="1">中</option><option value="2">高</option>
              </select>
            </label>
          </div>
          <div class="editor-detected" role="status" hidden>
            ${icon('clock', 17)}<span></span>
            <button type="button" name="manual">手动设置</button>
          </div>
          <small class="completed-note" hidden>这条待办已完成，恢复后可以修改提醒。</small>
          <section aria-label="提醒设置">
            <div class="editor-modes" role="group" aria-label="提醒方式">
              <button type="button" data-mode="none">不提醒</button>
              <button type="button" data-mode="timer">倒计时</button>
              <button type="button" data-mode="clock">指定时间</button>
            </div>
            <div class="editor-duration" hidden>
              <label><input name="hours" aria-label="小时" type="number" min="0">时</label>
              <label><input name="minutes" aria-label="分钟" type="number" min="0" max="59">分</label>
              <label><input name="seconds" aria-label="秒" type="number" min="0" max="59">秒</label>
              <div class="editor-presets">
                ${[5, 15, 30, 60].map(n => `<button type="button" data-minutes="${n}">${n} 分</button>`).join('')}
              </div>
            </div>
            <div class="editor-pair editor-clock" hidden>
              <input name="date" type="date" aria-label="提醒日期" placeholder="年-月-日">
              <input name="time" type="time" step="1" aria-label="提醒时间" placeholder="时:分:秒">
            </div>
            <div class="editor-repeat" hidden>
              <label>重复<select name="repeat"></select></label>
              <label hidden>每 <input type="number" name="interval" min="1" max="525600" aria-label="间隔分钟数"> 分钟</label>
              <label hidden><input type="checkbox" name="skipHolidays">跳过法定节假日</label>
              <small hidden>跳过休息日，调休补班日照常提醒</small>
            </div>
          </section>
          <footer>
            <span role="alert"></span>
            <button type="button" class="secondary" name="cancel">取消</button>
            <button type="submit" class="primary">${task.id ? '保存更改' : '添加待办'}</button>
          </footer>
        </form>
      </div>`;

    const form = layer.querySelector('form');
    const field = form.elements;
    const error = form.querySelector('[role="alert"]');
    const detected = form.querySelector('.editor-detected');
    const schedule = form.querySelector('section');
    const completed = task.completed != null;
    form.querySelector('.completed-note').hidden = !completed;
    const category = task.category || '个人';
    const original = new Date(task.due ?? Math.ceil(Date.now() / 60000) * 60000 + 30 * 60000);
    let mode = countdownSeconds != null ? 'timer' : task.due != null ? 'clock' : 'none';
    let automatic = !task.id && mode === 'none';

    // Only static markup is interpolated above. Stored text goes through DOM values.
    field.title.value = task.title || '';
    field.notes.value = task.notes || '';
    field.category.value = category;
    field.priority.value = task.priority || 0;
    const lists = form.querySelector('datalist');
    for (const name of new Set([...categories, category])) lists.append(new Option(name, name));
    field.date.value = localDate(original);
    field.time.value = localTime(original);
    for (const [key, label] of Object.entries(repeats)) field.repeat.add(new Option(label, key));
    field.repeat.value = task.repeat || 'none';
    field.interval.value = task.intervalMinutes || 60;
    field.skipHolidays.checked = !!task.skipHolidays;

    function setDuration(seconds) {
      field.hours.value = pad(Math.floor(seconds / 3600));
      field.minutes.value = pad(Math.floor(seconds / 60) % 60);
      field.seconds.value = pad(seconds % 60);
    }
    function refreshDetected() {
      const {task:quick, status} = automatic ? previewDraft(field.title.value) : {};
      detected.hidden = !status && quick?.due == null;
      schedule.hidden = completed || (automatic && (!quick || quick.due != null));
      field.manual.hidden = !schedule.hidden;
      let text = status || '';
      if (quick?.due != null) {
        const when = new Date(quick.due);
        const reminder = `提醒时间　${localDate(when)} ${localTime(when)}`;
        text = [status, reminder, taskView.repeat(quick)].filter(Boolean).join(' · ');
      }
      const label = detected.querySelector('span');
      if (label.textContent !== text) label.textContent = text;
    }
    function renderMode() {
      refreshDetected();
      for (const button of schedule.querySelectorAll('[data-mode]')) {
        button.setAttribute('aria-pressed', String(button.dataset.mode === mode));
      }
      schedule.querySelector('.editor-duration').hidden = mode !== 'timer';
      schedule.querySelector('.editor-clock').hidden = mode !== 'clock';
      schedule.querySelector('.editor-repeat').hidden = mode === 'none';
      field.interval.parentElement.hidden = field.repeat.value !== 'interval';
      field.skipHolidays.parentElement.hidden = !['daily', 'weekly'].includes(field.repeat.value);
      schedule.querySelector('.editor-repeat small').hidden = field.repeat.value !== 'weekdays';
    }
    function fail(control, message) {
      error.textContent = message;
      control.focus();
    }
    function submit(reply) {
      if (saving) return;
      if ([...field.notes.value].length > 10000) return fail(field.notes, '备注不能超过 10000 字');
      const category = field.category.value.trim();
      if (!category || [...category].length > 64) return fail(field.category, '请输入 1 到 64 字的清单名称');
      if (automatic && !reply && requestAI(field.title.value, submit)) return refreshDetected();
      // Relative phrases and timers start when saved, including after a long edit.
      const quick = automatic && submittedTask(field.title.value, reply);
      const title = (quick ? quick.title : field.title.value).trim();
      if (!title || [...title].length > 200) return fail(field.title, '请输入 1 到 200 字的待办标题');

      let due = null;
      let repeat = mode === 'none' ? 'none' : field.repeat.value;
      let intervalMinutes = 60;
      let skipHolidays = ['daily', 'weekly'].includes(repeat) && field.skipHolidays.checked;
      if (completed) {
        ({due, repeat, intervalMinutes, skipHolidays} = task);
      } else if (quick && quick.due != null) {
        ({due, repeat, intervalMinutes = 60, skipHolidays} = quick);
      } else if (mode === 'timer') {
        for (const control of [field.hours, field.minutes, field.seconds]) {
          if (!control.value || !control.validity.valid) {
            return fail(control, control === field.hours ? '小时应为非负整数' : '分和秒应为 0 到 59 的整数');
          }
        }
        const seconds = Number(field.hours.value) * 3600 + Number(field.minutes.value) * 60 + Number(field.seconds.value);
        if (!seconds) return fail(field.seconds, '倒计时至少需要 1 秒');
        due = Date.now() + seconds * 1000;
        if (due > maxDue) return fail(field.hours, '倒计时超出范围');
      } else if (mode === 'clock') {
        const date = field.date.value;
        const time = field.time.value.length === 5 ? field.time.value + ':00' : field.time.value;
        if (!date || !time) return fail(date ? field.time : field.date, '请填写日期和时间');
        const local = new Date(date + 'T' + time);
        if (localDate(local) !== date || localTime(local) !== time || +local < 0 || +local > maxDue) {
          return fail(field.date, '请输入有效的本地日期和时间');
        }
        // Preserve milliseconds and the original DST offset when only editing text.
        due = localDate(original) === date && localTime(original) === time ? +original : +local;
      }
      if (!completed && mode !== 'none' && repeat === 'interval') {
        if (!field.interval.value || !field.interval.validity.valid) {
          return fail(field.interval, '间隔应为 1 到 525600 分钟的整数');
        }
        intervalMinutes = Number(field.interval.value);
      }
      onSave({...task, title, notes: field.notes.value, category, priority: Number(field.priority.value),
        due, repeat, intervalMinutes, skipHolidays}, reply?.error);
    }

    form.onsubmit = event => { event.preventDefault(); submit(); };
    form.onkeydown = event => {
      if (event.key === 'Enter' && event.ctrlKey && !event.isComposing) {
        event.preventDefault();
        submit();
      }
    };
    form.oninput = event => {
      error.textContent = '';
      cancelSubmission();
      if (!automatic) return;
      if (event.target === field.title && event.isComposing) detected.hidden = true;
      else refreshDetected();
    };
    field.title.oncompositionend = refreshDetected;
    field.repeat.onchange = renderMode;
    form.onclick = event => {
      const button = event.target.closest('button');
      if (!button) return;
      if (button.name === 'cancel') return onCancel();
      if (button.dataset.mode || button.name === 'manual') {
        cancelSubmission();
        automatic = false;
        mode = button.dataset.mode || 'none';
        renderMode();
      }
      if (button.dataset.minutes) setDuration(Number(button.dataset.minutes) * 60);
      error.textContent = '';
    };
    setDuration(countdownSeconds ?? 900);
    renderMode();
    field.title.focus();
    field.title.select();
    // The application owns the only clock. Keep relative previews current
    // while the user is editing the title or notes.
    return () => { if (!detected.hidden) refreshDetected(); };
  };
})();
