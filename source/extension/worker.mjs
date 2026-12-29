import {activeVideo, busy, normalize, videoFrom} from './video.mjs';

const HOST = 'local.vidport.downloader';
const last = chrome.storage.session;
const missing = 'Нет связи с VidPort. Запустите установщик и заново откройте расширение.';
let current = null, port = null, update = Promise.resolve();

function show(next) {
  current = next;
  const isBusy = busy(next);
  const badge = isBusy ? (next.percent ? next.percent+'%' : '…') :
    ({done:'✓',error:'!'}[next?.type] || '');
  const color = isBusy ? '#6548dc' : next?.type === 'error' ? '#bf324c' : '#04775b';
  const hint = next?.type === 'done' ? 'Сохранено • '+next.file :
    next?.type === 'error' ? next.message : isBusy ? 'Скачивание • '+next.title : 'Скачать видео';
  // Keep the popup, badge and session snapshot ordered even on a burst of progress events.
  update = update.catch(()=>{}).then(()=>Promise.all([
    last.set({job:next}),
    chrome.action.setBadgeBackgroundColor({color}),
    chrome.action.setBadgeText({text:badge}),
    chrome.action.setTitle({title:'VidPort • '+hint}),
  ]));
  return update;
}
const restored = last.get('job').then(({job}) => {
  if (busy(job)) return show({...job,type:'error',message:'Загрузка прервалась. Попробуйте ещё раз.'});
  return show(job || null);
});

async function start(video,quality) {
  if (!video) return {error:'Откройте ролик YouTube или Shorts.'};
  if (port || busy(current)) return {error:'Дождитесь окончания текущей загрузки.'};
  const base = {id:video.id,title:video.title,quality:normalize(quality)};
  show({...base,type:'starting',phase:'prepare'});
  try {
    const session = chrome.runtime.connectNative(HOST);
    port = session;
    function finish(state) {
      if (port !== session) return;
      port = null;
      show(state);
      session.disconnect();
    }
    session.onMessage.addListener(msg => {
      if (session !== port) return;
      if (msg.type === 'progress') {
        if (current.type !== 'cancelling') show({...base,...msg});
      } else if (msg.type === 'cancelled') finish(null);
      else if (msg.type === 'done' || msg.type === 'error') finish({...base,...msg});
    });
    session.onDisconnect.addListener(() => {
      const problem = chrome.runtime.lastError?.message;
      if (port !== session) return;
      port = null;
      show(current.type === 'cancelling' ? null : {...base,type:'error',message:
        problem?.includes('not found') ? missing : 'Помощник отключился. Проверьте установку VidPort и повторите попытку.'});
    });
    session.postMessage({op:'save',id:video.id,quality:base.quality});
    return {ok:true};
  } catch {
    port?.disconnect();
    port = null;
    show({...base,type:'error', message:missing});
    return {error:missing};
  }
}
async function handle(request) {
  await restored;
  switch (request.op) {
    case 'start': {
      const video = await activeVideo();
      if (!video || video.id !== request.id) return {changed:true};
      return start(video,request.quality);
    }
    case 'cancel':
      if (port && busy(current)) {
        show({...current,type:'cancelling'});
        port.postMessage({op:'cancel'});
      }
      break;
    case 'dismiss':
      if (!busy(current)) await show(null);
      break;
    case 'ping':
    case 'folder':
      try { return await chrome.runtime.sendNativeMessage(HOST,{op:request.op}); }
      catch { return {type:'error',message:missing}; }
  }
  return {ok:true};
}
chrome.runtime.onMessage.addListener((message,sender,reply)=>{
  if (sender.id !== chrome.runtime.id || sender.url !== chrome.runtime.getURL('popup.html')) return false;
  handle(message).then(reply,()=>reply({error:'Не удалось выполнить действие. Откройте расширение ещё раз.'}));
  return true;
});
chrome.commands.onCommand.addListener(async (command,tab)=>{
  if (command !== 'save-video') return;
  await restored;
  const video = videoFrom(tab) || await activeVideo();
  const {quality} = await chrome.storage.local.get('quality');
  if (busy(current)) return;
  if (!video) return show({type:'error',message:'Откройте видео на YouTube и нажмите сочетание клавиш ещё раз.'});
  await start(video,quality);
});
