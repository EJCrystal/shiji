function startDialog(type) {
  closePopup();
  cancelSubmission();
  if (!dialog) focusBack = document.activeElement;
  dialog = type;
  root.inert = true;
}
function closeDialog() {
  if (saving) return;
  cancelSubmission();
  const wasEditing = dialog === 'edit';
  refreshEditor = undefined;
  layer.replaceChildren();
  root.inert = false;
  dialog = '';
  if (wasEditing) preview();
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
function save(task, clearInput, original, aiError) {
  if (saving) return;
  saving = {clearInput, isNew:!task.id, input:$('#entry').value, aiError};
  post('save', {task, original});
}
function edit(task, seconds, fromEntry = false) {
  startDialog('edit');
  refreshEditor = openEditor({task, categories, countdownSeconds:seconds, onCancel:closeDialog,
    onSave: (result, aiError) => save(result, fromEntry, task.id ? task : undefined, aiError)});
}
let appVersion = '', updateInfo = {};

function settingsDialog() {
  const toggles = [
    ['notify','系统通知','到时弹窗始终开启'],
    ['sound','提示音','提醒到期时播放系统提示音'],
    ['autostart','登录时启动','登录桌面后在后台运行'],
    ['widget','显示悬浮窗','关闭主窗口后仍可查看清单'],
    ['pinned','悬浮窗置顶','在其他窗口上方显示']
  ];
  modal('settings','设置',
    `<div class="pref version">
       <div><span id="app-version"></span><small id="update-status" role="status"></small></div>
       <button type="button" class="secondary" id="check-update">检查更新</button>
       <button type="button" class="secondary" id="open-release" hidden>发布页</button>
       <button type="button" class="primary" id="install-update" hidden>立即更新</button>
       <button type="button" class="primary" id="restart" hidden>重启时记</button>
     </div>
     <div class="pref"><div>AI 解析<small id="ai-status"></small></div>
     <button type="button" class="secondary" id="configure-ai">配置 AI</button></div>` +
    toggles.map(([key,title,desc]) => `<div class="pref">
      <div>${title}<small>${desc}</small></div>
      <button type="button" class="switch" role="switch" aria-label="${title}" data-act="pref" data-key="${key}"></button></div>`).join('') +
    `<label class="pref">悬浮窗不透明度<input type="range" min="40" max="100" step="5" id="opacity"><output></output></label>
     <div class="pref"><div>应用菜单<small>在系统应用列表中搜索「时记」</small></div>
     <button type="button" class="secondary" data-act="install">添加快捷方式</button></div>`);
  updateSettings();
  $('#check-update').onclick = () => post('checkUpdate');
  $('#open-release').onclick = () => post('openRelease');
  $('#install-update').onclick = () => post('installUpdate');
  $('#restart').onclick = () => post('restart');
  $('#configure-ai').onclick = aiSettingsDialog;
  $('#opacity').oninput = e => $('.pref output').value = e.target.value + '%';
  $('#opacity').onchange = e => prefs({opacity:Number(e.target.value)});
}
function updateSettings() {
  $('#app-version').textContent = '当前版本 ' + appVersion;
  $('#update-status').textContent = updateInfo.message || '从 GitHub 获取最新正式版信息';
  $('#check-update').disabled = !appVersion || updateInfo.busy;
  $('#check-update').hidden = updateInfo.restart;
  $('#open-release').hidden = !updateInfo.tag;
  $('#install-update').hidden = !updateInfo.canInstall;
  $('#restart').hidden = !updateInfo.restart;
  $('#ai-status').textContent = aiConfig.enabled ? '添加时优先使用 AI，输入时仅本地预览' : '使用本地规则';
  const flags = {notify:true, sound:true, pinned:true, ...settings};
  for (const b of layer.querySelectorAll('[data-key]')) {
    b.setAttribute('aria-checked', String(!!flags[b.dataset.key]));
  }
  $('#opacity').value = settings.opacity ?? 100;
  $('.pref output').value = $('#opacity').value + '%';
}

function aiSettingsDialog() {
  const form = modal('aiSettings', 'AI 解析', `
    <div class="pref">
      <div>优先使用 AI 解析<small>仅在点击「添加」或用快捷键提交新待办时发送标题。解析失败时使用本地规则。</small></div>
      <button type="button" class="switch" name="enabled" role="switch" aria-label="优先使用 AI 解析"></button>
    </div>
    <div class="ai-fields">
      <label>接口地址<input type="text" name="baseURL" autocomplete="off" spellcheck="false"
        placeholder="https://api.openai.com/v1" aria-describedby="ai-format"></label>
      <small id="ai-format">支持兼容 OpenAI Chat Completions 的服务</small>
      <label>模型名称<input type="text" name="model" autocomplete="off" spellcheck="false" placeholder="服务提供的模型 ID"></label>
      <label>API 密钥<input type="password" name="apiKey" autocomplete="new-password"></label>
      <label class="clear-key" hidden><input type="checkbox" name="clearKey">清除已保存的密钥</label>
      <small role="alert"></small>
    </div>`, '<button type="submit" class="primary">保存配置</button>');
  const {baseURL, model, apiKey, enabled, clearKey} = form.elements;
  baseURL.value = aiConfig.baseURL;
  model.value = aiConfig.model;
  enabled.setAttribute('aria-checked', String(aiConfig.enabled || !aiConfig.baseURL));
  enabled.onclick = () => enabled.setAttribute('aria-checked', String(enabled.getAttribute('aria-checked') !== 'true'));

  function updateKey() {
    const changed = aiConfig.hasKey && baseURL.value.trim() !== aiConfig.baseURL;
    clearKey.parentElement.hidden = !aiConfig.hasKey || changed || !!apiKey.value;
    apiKey.disabled = clearKey.checked && !changed;
    apiKey.placeholder = changed ? '地址已更换，请按需重新填写密钥' : apiKey.disabled ? '保存后清除密钥' :
      aiConfig.hasKey ? '已保存，留空保留原密钥' : '服务无需密钥时可留空';
  }
  updateKey();
  form.oninput = () => {
    form.querySelector('[role="alert"]').textContent = '';
    updateKey();
  };
  form.onsubmit = e => {
    e.preventDefault();
    const submit = form.querySelector('[type="submit"]');
    if (submit.disabled) return;
    submit.disabled = true;
    post('saveAI', {config:{
      baseURL:baseURL.value.trim(), model:model.value.trim(), apiKey:apiKey.value.trim(),
      enabled:enabled.getAttribute('aria-checked') === 'true', clearKey:clearKey.checked && !clearKey.parentElement.hidden
    }});
  };
}

function aiSettingsResult(error) {
  if (dialog !== 'aiSettings') return;
  const submit = layer.querySelector('[type="submit"]');
  if (!submit.disabled) return;
  if (error) {
    submit.disabled = false;
    layer.querySelector('[role="alert"]').textContent = error;
    return;
  }
  closeDialog();
  toast('已保存 AI 设置');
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
