(() => {
 const mount = () => document.querySelectorAll('.ct-download:not([data-ready])').forEach(root => {
  root.dataset.ready='true';
  const latest='https://github.com/mejango/croptop/releases/latest/download/';
  root.querySelectorAll('.ct-download-card').forEach(card=>{
   const link=card.querySelector('.ct-download-link'),os=card.dataset.os;
   const defaultURL=link.href;
   let arch='amd64',format='deb';
   const update=()=>{
    link.href=os==='mac'?latest+'Croptop.dmg':os==='windows'?latest+`croptop-setup-${arch}.exe`:defaultURL.replace(/amd64[.]deb$/,arch+'.'+format);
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
