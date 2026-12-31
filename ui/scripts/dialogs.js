function startDialog(type) {
  closePopup();
  if (!dialog) focusBack = document.activeElement;
  dialog = type;
  root.inert = true;
}
function closeDialog() {
  if (saving) return;
  refreshEditor = undefined;
  layer.replaceChildren();
  root.inert = false;
  dialog = '';
  if (focusBack?.isConnected) focusBack.focus({preventScroll:true});
}
function modal(type, title, body, actions = '') {
  startDialog(type);
  layer.innerHTML = `<div class="overlay">
    <form class="modal basic" role="dialog" aria-modal="true" aria-labelledby="modal-title">
      <header><h2 id="modal-title">${title}</h2>${button('cancel','close','关闭')}</header>
      ${body}${actions ? `<footer><button type="button" data-act="cancel" class="secondary">取消</button>${actions}</footer>` : ''}
    </form></div>`;
  const form = $('.basic');
  form.onsubmit = e => e.preventDefault();
  (form.querySelector('input[type="text"]') || form.querySelector('button')).focus();
  return form;
}
function confirmAction(title, body, action, onConfirm) {
  const form = modal('confirm',title,`<p>${esc(body)}</p>`,`<button type="submit" class="primary red">${action}</button>`);
  form.onsubmit = e => {
    e.preventDefault();
    closeDialog();
    onConfirm();
  };
}
function save(task, clearInput, original) {
  if (saving) return;
  saving = {clearInput, isNew:!task.id, input: $('#entry').value};
  post('save', {task, original});
}
function edit(task, seconds, fromEntry = false) {
  startDialog('edit');
  refreshEditor = openEditor({task, categories, countdownSeconds:seconds, onCancel:closeDialog,
    onSave: result => save(result, fromEntry, task.id ? task : undefined)});
}
function settingsDialog() {
  const toggles = [
    ['notify','系统通知','到时弹窗始终开启'],
    ['sound','提示音','提醒到期时播放系统提示音'],
    ['autostart','登录时启动','登录桌面后在后台运行'],
    ['widget','显示悬浮窗','关闭主窗口后仍可查看清单'],
    ['pinned','悬浮窗置顶','在其他窗口上方显示']
  ];
  modal('settings','设置',
    toggles.map(([key,title,desc]) => `<div class="pref">
      <div>${title}<small>${desc}</small></div>
      <button type="button" class="switch" role="switch" aria-label="${title}" data-act="pref" data-key="${key}"></button></div>`).join('') +
    `<label class="pref">悬浮窗不透明度<input type="range" min="40" max="100" step="5" id="opacity"><output></output></label>
     <div class="pref"><div>应用菜单<small>在系统应用列表中搜索「时记」</small></div>
     <button type="button" class="secondary" data-act="install">添加快捷方式</button></div>`);
  updateSettings();
  $('#opacity').oninput = e => $('.pref output').value = e.target.value + '%';
  $('#opacity').onchange = e => prefs({opacity:Number(e.target.value)});
}
function updateSettings() {
  const flags = {notify:true, sound:true, pinned:true, ...settings};
  for (const b of layer.querySelectorAll('[data-key]')) {
    b.setAttribute('aria-checked', String(!!flags[b.dataset.key]));
  }
  $('#opacity').value = settings.opacity ?? 100;
  $('.pref output').value = $('#opacity').value + '%';
}

function newList() {
  const form = modal('list', '新建清单',
    '<input type="text" placeholder="清单名称" aria-label="清单名称" name="category" maxlength="64" required>',
    '<button type="submit" class="primary">创建</button>');
  form.onsubmit = e => {
    e.preventDefault();
    const name = form.elements.category.value.trim();
    if (!name || categories.includes(name)) return toast(name ? '清单已存在' : '请输入清单名称');
    prefs({lists:[...(settings.lists || []), name]});
    closeDialog();
    view = 'cat:' + name;
    search(false);
    $('#entry').focus();
  };
}
