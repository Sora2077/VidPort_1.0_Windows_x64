const byId=id=>document.getElementById(id);
function choose(browser) {
  const edge=browser==='edge';
  byId('chrome').setAttribute('aria-pressed',String(!edge));
  byId('edge').setAttribute('aria-pressed',String(edge));
  byId('browser').textContent=browser+'://extensions';
  byId('shortcuts').textContent=browser+'://extensions/shortcuts';
  byId('load').textContent=edge?'«Загрузить распакованное»':'«Загрузить распакованное расширение»';
}
for(const name of ['chrome','edge'])byId(name).onclick=()=>choose(name);
choose(navigator.userAgent.includes('Edg/')?'edge':'chrome');
for(const button of document.querySelectorAll('[data-copy]')) {
  button.onclick=async()=>{
    const el=byId(button.dataset.copy);
    try {
      await navigator.clipboard.writeText(el.textContent);
      button.textContent='Готово';
    } catch {
      const selection=window.getSelection();
      selection.selectAllChildren(el);
      button.textContent='Ctrl + C';
    }
    setTimeout(()=>button.textContent='Копировать',1800);
  };
}
