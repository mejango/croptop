(() => {
 const mount = () => document.querySelectorAll('.ct-download:not([data-ready])').forEach(root => {
  root.dataset.ready='true';
  const latest='https://github.com/mejango/croptop/releases/latest/download/';
  const linuxAsset=(format,arch)=>`https://github.com/mejango/croptop/releases/download/v0.11.0/croptop_0.11.0_linux_${arch}.${format}`;
  root.querySelectorAll('.ct-download-card').forEach(card=>{
   let arch='amd64',format='deb';
   const update=()=>{
    const os=card.dataset.os,link=card.querySelector('.ct-download-link');
    link.href=os==='mac'?latest+'Croptop.dmg':os==='windows'?latest+`croptop-setup-${arch}.exe`:linuxAsset(format,arch);
    link.setAttribute('aria-label',`Download for ${os==='mac'?'Mac, Apple Silicon and Intel':os==='windows'?`Windows, ${arch==='amd64'?'Intel and AMD':'ARM'}`:`Linux, ${format}, ${arch==='amd64'?'Intel and AMD':'ARM'}`}`);
    card.querySelectorAll('[data-arch]').forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.arch===arch)));
    card.querySelectorAll('[data-format]').forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.format===format)));
    if(os==='linux')card.querySelector('.ct-download-note').textContent=format==='deb'?'Ubuntu / Debian':'Fedora / Red Hat';
   };
   card.querySelectorAll('[data-arch]').forEach(b=>b.onclick=()=>{arch=b.dataset.arch;update()});
   card.querySelectorAll('[data-format]').forEach(b=>b.onclick=()=>{format=b.dataset.format;update()});update();
  });
 });
 if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',mount,{once:true});else mount();
})();
