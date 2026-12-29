import {activeVideo, busy, normalize, bytes} from './video.mjs';

const $ = id => document.getElementById(id);
const send = (op,extra={}) => chrome.runtime.sendMessage({op,...extra});
const presets = [...document.querySelectorAll('[data-q]')];
const stages = {prepare:'Получаю видео',video:'Видео',audio:'Звук',both:'Скачивание',merge:'Сборка MP4',verify:'Проверка MP4'};
let video, quality, job, online = false, sending = false;

function problem(message) {
  $('problem').hidden = !message;
  $('reason').textContent = message || '';
}
function setVideo(info) {
  video = info;
  $('cover').hidden = !video;
  $('empty').hidden = !!video;
  if (!video) return;
  $('title').textContent = video.title;
  $('cover').title = video.title+'\nhttps://www.youtube.com/watch?v='+video.id;
  $('source').textContent = video.shorts ? 'Shorts' : 'YouTube';
  const picture = $('thumbnail');
  picture.hidden=true;
  picture.onload=()=>{picture.hidden=picture.naturalWidth<=120;};
  picture.onerror=()=>{picture.hidden=true;};
  picture.src='https://i.ytimg.com/vi/'+video.id+'/mqdefault.jpg';
}
function render() {
  const running=busy(job), same=job?.id===video?.id;
  $('options').hidden = !video || running;
  for (const b of presets) b.setAttribute('aria-pressed',String(quality===b.dataset.q));
  $('download').hidden = !video || running || !online;
  $('download').disabled = sending || !online;
  $('download').querySelector('span').textContent = job?.type==='done' && same ? 'Скачать ещё раз' : 'Скачать видео';
  $('folder').disabled = !online;
  $('job').hidden = !job || (!running && !$('problem').hidden);
  if (!job) return;
  $('job').dataset.kind=job.type;
  $('progress').hidden = !running;
  const close=$('dismiss');
  close.title=running?'Отменить загрузку':'Скрыть';
  close.setAttribute('aria-label',close.title);
  close.disabled = job.type==='cancelling';
  $('speed').textContent='';
  if (running) {
    $('status').textContent=job.type==='cancelling'?'Отмена…':(stages[job.phase] || 'Подготовка')+(job.percent?' · '+job.percent+'%':'…');
    $('speed').textContent=job.phase!=='merge'?bytes(job.rate,true):'';
    $('detail').textContent=same?'Можно закрыть это окно. Оставьте браузер открытым.':job.title;
    if (job.percent) $('progress').value=job.percent;
    else $('progress').removeAttribute('value');
  } else if (job.type==='done') {
    $('status').textContent=same || !video ? 'Видео сохранено' : 'Последняя загрузка';
    $('speed').textContent=[job.height?job.height+'p':'', bytes(job.size)].filter(Boolean).join(' · ');
    $('detail').textContent=job.file;
  } else {
    $('status').textContent=job.id && video && !same ? 'Ошибка прошлой загрузки' : 'Не удалось скачать видео';
    $('detail').textContent=job.message;
  }
  $('detail').title=$('detail').textContent;
}

async function check() {
  $('retry').disabled=true;
  try {
    const msg=await send('ping');
    online=msg.type==='ready';
    problem(online?'':msg.message || msg.error);
    $('folder').title=msg.folder || 'Загрузки / VidPort';
  } catch { problem('Откройте расширение заново.'); online=false; }
  $('retry').disabled=false;
  render();
}
$('retry').onclick=check;
$('help').onclick=()=>chrome.tabs.create({url:chrome.runtime.getURL('help.html')});
$('youtube').onclick=()=>chrome.tabs.create({url:'https://www.youtube.com/'});
$('folder').onclick=async()=>{
  const result=await send('folder');
  if (result.type!=='opened') { problem(result.message||result.error); render(); }
};
for(const b of presets) b.onclick=()=>{
  quality=b.dataset.q;
  chrome.storage.local.set({quality});
  render();
};
$('download').onclick=async()=>{
  if (!video || sending || busy(job)) return;
  problem('');
  sending=true;
  render();
  try {
    const result=await send('start',{id:video.id, quality});
    if (result.changed) setVideo(await activeVideo());
    if (result.error) problem(result.error);
  } catch { problem('Не удалось запустить загрузку. Откройте расширение ещё раз.'); }
  finally { sending=false;render(); }
};
$('dismiss').onclick=()=>send(busy(job)?'cancel':'dismiss');
chrome.storage.onChanged.addListener((changes,area)=>{
  if (area==='session' && changes.job) {job=changes.job.newValue;render();}
});
const [active,settings,snapshot] = await Promise.all([activeVideo(),chrome.storage.local.get('quality'),chrome.storage.session.get('job')]);
quality=normalize(settings.quality);
job=snapshot.job;
setVideo(active);
render();
await check();
