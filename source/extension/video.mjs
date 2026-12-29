export const PRESETS = ['best','1080','720','480'];

export function videoFrom(tab) {
  if (!tab?.url) return null;
  try {
    const u = new URL(tab.url);
    if (!['https:', 'http:'].includes(u.protocol) || u.username || u.password || u.port) return null;
    const host = u.hostname.toLowerCase();
    let id, shorts = false;
    const path = u.pathname.replace(/\/$/, '');
    if (['www.youtu.be', 'youtu.be'].includes(host)) {
      id = path.slice(1);
    } else if (['youtube.com', 'www.youtube.com', 'm.youtube.com'].includes(host)) {
      if (path === '/watch') id = u.searchParams.get('v');
      else {
        const match = /^\/(shorts|embed|live)\/([a-zA-Z0-9_-]{11})$/.exec(path);
        if (!match) return null;
        id = match[2];
        shorts = match[1] === 'shorts';
      }
    }
    if (!id || !/^[\w-]{11}$/.test(id)) return null;
    const title = String(tab.title || '').replace(/^\(\d+\)\s*/, '')
      .replace(/\s*[-–—]\s*YouTube\s*$/i, '').trim().slice(0, 250);
    return {id, shorts, title: title && title !== 'YouTube' ? title : 'Видео YouTube'};
  } catch { return null; }
}

export async function activeVideo() {
  const tabs = await chrome.tabs.query({active:true, lastFocusedWindow:true});
  return videoFrom(tabs[0]);
}
export function normalize(q) { return PRESETS.includes(q) ? q : '1080'; }
export const BUSY = ['starting','progress','cancelling'];
export function busy(job) { return BUSY.includes(job?.type); }
export function bytes(n, rate=false) {
  if (!n || !Number.isFinite(n)) return '';
  const i = Math.max(0, Math.min(3, Math.floor(Math.log(n) / Math.log(1024))));
  const units = ['Б', 'КБ', 'МБ', 'ГБ'];
  return (n/1024**i).toLocaleString('ru-RU',{maximumFractionDigits:1})+' '+units[i]+(rate?'/с':'');
}
