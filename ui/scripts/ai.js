let aiConfig = {enabled:false, baseURL:'', model:'', hasKey:false};
let pendingAI = null, nextRequest = 0;

function cancelSubmission() {
  if (!pendingAI) return;
  pendingAI = null;
  post('cancelAI');
}

// Only explicit submissions reach the provider. Ignore repeated clicks while waiting.
function requestAI(raw, submit) {
  const text = raw.trim();
  if (!aiConfig.enabled || !text) return false;
  if (pendingAI) return true;
  const id = String(++nextRequest);
  pendingAI = {id, submit};
  post('parseAI', {id, text});
  return true;
}

function receiveAI(reply) {
  if (!pendingAI || pendingAI.id !== reply.id) return;
  const {submit} = pendingAI;
  pendingAI = null;
  if (reply.result?.due != null && reply.result.due <= Date.now()) {
    reply = {error:'AI 返回的提醒时间已过'};
  }
  submit(reply);
}

function previewDraft(text) {
  if (pendingAI) return {task:null, status:'AI 正在解析，完成后添加…'};
  const task = parseQuick(text);
  if (!aiConfig.enabled || !text.trim()) return {task};
  return {task, status:task.due == null ? '添加时使用 AI 解析' : '本地预览'};
}

function submittedTask(text, reply) {
  if (!reply?.result) return parseQuick(text);
  const {days = 0, seconds = 0, ...task} = reply.result;
  if (task.due == null) {
    const base = new Date(Date.now());
    base.setDate(base.getDate() + days);
    task.due = base.getTime() + seconds * 1000;
  }
  return task;
}
