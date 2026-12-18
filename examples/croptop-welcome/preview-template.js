export default function(el){
 ILLUSTRATIONS

 RHYTHM

 const cfg=CONFIG,small=el.clientHeight<140;
 // Where each silhouette sits in the 200-unit box above the label: how far the top edge cuts into it, its size, its shift sideways.
 const places={start:[44,1.1,0],music:[8,1,0],video:[8,.9,0],audio:[0,.98,8],film:[42,1.02,-18],art:[33,1,4],bots:[38,1.02,0],faq:[16,.98,0]};
 el.innerHTML='';const box=document.createElement('div');box.className='ct-preview';box.dataset.preview=cfg.key;
 box.style.cssText=`position:absolute;inset:0;background:${CT.paper};color:${CT.ink};overflow:hidden;`;
 const style=document.createElement('style');style.textContent=`
 .ct-preview *{box-sizing:border-box}.ct-preview .ct-preview-footer{position:absolute;left:24px;right:24px;bottom:18px;display:flex;align-items:center;justify-content:space-between;gap:12px;min-height:36px}
 .ct-preview .ct-preview-label{font:700 17px var(--font-family,system-ui);color:${CT.ink};background:${CT.paper};padding:2px 7px;margin-left:-7px}.ct-preview .ct-preview-choices{display:flex;gap:4px;align-items:center}
 .ct-preview button{display:grid;place-items:center;width:36px;height:36px;padding:0;border:1.5px solid transparent;border-radius:3px;background:transparent;color:${CT.ink};font:16px/1 var(--font-family,system-ui);cursor:pointer}
 .ct-preview button:hover{border-color:${CT.ink}}.ct-preview button[aria-pressed=true]{background:${CT.ink};color:${CT.paper}}.ct-preview button:disabled{opacity:.3;cursor:default}.ct-preview :focus-visible{outline:2px solid ${CT.ink};outline-offset:3px}
 .ct-preview input[type=range]{width:84px;accent-color:${CT.ink};cursor:ew-resize}.ct-preview svg{width:16px;height:16px;fill:none;stroke:currentColor;stroke-width:1.5}
 .ct-preview{container-type:size} .ct-preview .ct-preview-writing{position:absolute;inset:clamp(14px,8cqh,28px) clamp(16px,8cqw,30px) clamp(46px,17cqh,70px);display:flex;flex-direction:column;justify-content:center;font:clamp(11px,min(4.6cqw,6cqh),16px)/1.6 var(--font-family,system-ui);color:${CT.ink}}.ct-preview .ct-preview-writing strong{font-weight:800;font-size:clamp(17px,min(8.4cqw,10cqh),30px);line-height:1.2;letter-spacing:-.01em;padding-right:.15em;margin-bottom:clamp(6px,3.5cqh,16px)}
 .ct-preview .ct-preview-poem{top:0;bottom:66px;font-size:clamp(11px,min(5cqw,6cqh),17px);line-height:1.32}
 .ct-preview .ct-preview-poem span{white-space:pre}
 @container(max-height:205px){.ct-preview .ct-preview-poem{font-size:11px;line-height:1.2}.ct-preview .ct-preview-poem strong{font-size:16px;margin-bottom:4px}}
 .ct-preview .ct-preview-document span{font:clamp(10px,min(4.2cqw,5.2cqh),14px)/1.45 var(--font-family,system-ui)}.ct-preview .ct-preview-document b{display:block;font-size:clamp(9px,min(3.2cqw,4cqh),11px);margin:clamp(5px,3cqh,14px) 0 3px;text-transform:uppercase;letter-spacing:.14em;color:#5c5c59}.ct-preview .ct-preview-essay span{font-size:clamp(11px,min(4.5cqw,5.6cqh),15px);line-height:1.45}.ct-preview .ct-preview-essay-note{margin-top:clamp(5px,3cqh,12px)}.ct-preview .ct-preview-instrument{position:absolute;left:24px;right:24px;top:clamp(40px,13cqh,52px);bottom:clamp(52px,17cqh,64px);display:flex;align-items:center;justify-content:center}.ct-preview .ct-preview-instrument>div{width:100%;max-width:min(339px,calc((100cqh - clamp(92px,30cqh,116px) - 62px) * 8 / 3 + 35px))}.ct-preview .ct-rhythm-compact button.ct-rhythm-step{height:auto!important;max-height:none}.ct-preview .ct-rhythm-compact .ct-rhythm-controls{margin-top:12px}@container(max-height:230px){.ct-preview .ct-rhythm-compact .ct-rhythm-tempo{display:none!important}}
 .ct-preview .ct-preview-video{position:absolute;left:8%;top:8%;width:84%;height:66%;object-fit:contain;background:${CT.ink};border:0;border-radius:4px}
 `;box.appendChild(style);
 style.textContent+=`.ct-preview-photo-steps .ct-preview-instrument{inset:0 0 ${66}px 0;display:block}.ct-preview-photo-steps .ct-preview-instrument .ct-rhythm{height:100%}
 .ct-preview-photo-steps .ct-rhythm-grid{height:100%;gap:0!important;grid-template-columns:repeat(8,minmax(0,1fr))!important;grid-template-rows:repeat(3,1fr)}
 .ct-preview-photo-steps .ct-rhythm button.ct-rhythm-step{height:100%!important;max-height:none!important;aspect-ratio:auto;border:0!important;border-radius:0!important;background:rgba(244,242,236,.8)!important;box-shadow:inset 0 0 0 .5px rgba(244,242,236,.9)}
 .ct-preview-photo-steps .ct-rhythm button.ct-rhythm-step[aria-pressed=true]{background:transparent!important}
 .ct-preview-photo-steps .ct-rhythm button.ct-rhythm-step[data-current=true]{outline:0;background:rgba(244,242,236,.45)!important}.ct-preview-photo-steps .ct-rhythm button.ct-rhythm-step[aria-pressed=true][data-current=true]{background:transparent!important;box-shadow:inset 0 0 0 3px ${CT.ink}}
 .ct-preview-photo-steps .ct-rhythm-step::after{display:none}.ct-preview-photo-steps .ct-rhythm button.ct-rhythm-step:not([aria-pressed=true]):hover{background:rgba(244,242,236,.6)!important}
 .ct-preview-photo-steps .ct-rhythm-status{display:none}.ct-preview-photo-steps output{white-space:nowrap}
 .ct-preview-photo-steps .ct-preview-footer .ct-rhythm-controls{margin:0;gap:8px;flex-wrap:nowrap;justify-content:flex-end}.ct-preview-photo-steps .ct-preview-footer .ct-rhythm-controls button[data-transport]{min-height:32px!important;padding:6px 12px!important;min-width:0!important}
 .ct-preview-photo-steps .ct-preview-footer .ct-rhythm-tempo{flex:0 1 150px!important;min-width:90px!important;margin:0}`;
 const canvas=document.createElement('canvas');canvas.setAttribute('aria-hidden','true');canvas.style.cssText='position:absolute;inset:0;width:100%;height:100%';box.appendChild(canvas);

 const footer=document.createElement('div');footer.className='ct-preview-footer';const label=document.createElement('span');label.className='ct-preview-label';label.textContent=cfg.label;footer.appendChild(label);box.appendChild(footer);
 if(small){footer.style.cssText='left:10px;right:10px;bottom:5px;min-height:18px';label.style.fontSize='12px'}el.appendChild(box);
 const ctx=canvas.getContext('2d');if(!ctx)return;
 const view={yaw:0,pitch:0};
 const reduced=matchMedia('(prefers-reduced-motion: reduce)').matches;
 let w=0,h=0,phase=.4,last=0,visible=true,running=!reduced,density=12,peers=4,media;
 // Every card: one photograph in the same full-width frame, cut by the card's top edge, on the same levels.
 // On the interactive cards the photograph is the instrument: Custom's steps are tiles of it, Bots turns it
 // into a kaleidoscope with as many petals as the slider, and Peers sharpens it as copies are added.
 const photo=cfg.photo?Object.assign(new Image(),{src:cfg.photo}):null,pale=['essays','documents','writing'].includes(cfg.key),live=['bots','network'].includes(cfg.key);
 if(photo)photo.onload=()=>{layer=null;draw()};
 let layer=null;
 const paper=()=>{
  if(layer&&layer.w===w&&layer.h===h)return layer;
  const d=Math.min(devicePixelRatio||1,2),c=document.createElement('canvas');c.width=w*d;c.height=h*d;const x=c.getContext('2d');x.scale(d,d);
  x.fillStyle=CT.paper;x.fillRect(0,0,w,h);layer={c,w,h};
  if(photo&&photo.complete&&photo.naturalWidth){
   const [zoom,focus]=cfg.photoCrop||[1.05,.5],bh=h-(small?24:66),s=Math.max(w/photo.width,bh/photo.height)*zoom,iw=photo.width*s,ih=photo.height*s,iy=Math.min(0,Math.max(bh-ih,bh*.45-ih*focus));
   const p=document.createElement('canvas');p.width=Math.ceil(w*d);p.height=Math.ceil(bh*d);const px=p.getContext('2d');px.drawImage(photo,(w-iw)/2*d,iy*d,iw*d,ih*d);
   const img=px.getImageData(0,0,p.width,p.height),v=img.data,L=new Float32Array(v.length/4);
   for(let k=0;k<L.length;k++)L[k]=(v[k*4]*.3+v[k*4+1]*.59+v[k*4+2]*.11)/255;
   const sorted=Float32Array.from(L).sort(),lo=sorted[Math.floor(L.length*.02)],hi=sorted[Math.floor(L.length*.98)];
   for(let k=0;k<L.length;k++){let l=Math.min(1,Math.max(0,(L[k]-lo)/((hi-lo)||1)));l=.1+l*.84;if(pale)l=.8+l*.2;v[k*4]=l*246+3;v[k*4+1]=l*244+3;v[k*4+2]=l*238+3;v[k*4+3]=255;}
   px.putImageData(img,0,0);
   if(!live)x.drawImage(p,0,0,w,bh);
   Object.assign(layer,{p,bh});
  }
  return layer;};
 const living=({p,bh})=>{
  ctx.save();ctx.beginPath();ctx.rect(0,0,w,bh);ctx.clip();
  if(cfg.key==='bots'){
   // A kaleidoscope of the flowers: one mirrored wedge per petal, turning slowly.
   const n=density,seg=Math.PI*2/n,R=Math.hypot(w,bh)/2+2;
   for(let i=0;i<n;i++){ctx.save();ctx.translate(w/2,bh/2);if(i%2){ctx.rotate(phase*.12+(i+1)*seg);ctx.scale(1,-1)}else ctx.rotate(phase*.12+i*seg);
    ctx.beginPath();ctx.moveTo(0,0);ctx.arc(0,0,R,-.012,seg+.012);ctx.closePath();ctx.clip();const k=R/Math.min(w,bh);ctx.drawImage(p,-w*k,-bh*k,w*2*k,bh*2*k);ctx.restore();}
  }else{
   // The peer web from the Peers post, every node a copy of the photograph.
   ctx.fillStyle='#ebe9e3';ctx.fillRect(0,0,w,bh);drawCroptopArt(ctx,{kind:'network',width:w,height:bh,phase,peers,...view,photo:p});
  }
  ctx.restore();};
 const draw=()=>{
  if(!w||!h)return;ctx.clearRect(0,0,w,h);const sheet=paper();ctx.drawImage(sheet.c,0,0,w,h);if(live&&sheet.p&&!small){living(sheet);return}
  const area=h-(small?22:60),[cut,grow,shift]=places[cfg.key]||[0,.95,0],size=Math.min(w*.95,area*grow*200/(200-cut)),x=(w-size)/2+shift/200*size,y=cut?-cut/200*size:(area-size)/2+3;
  const art=!photo||(live&&small);
  if(cfg.key==='writing'&&!small&&!photo){const m=w>h*1.15?h*.74:w*.48;ctx.save();ctx.translate(w-m*.93,-m*.13);drawCroptopArt(ctx,{kind:'moon',width:m,height:m});ctx.restore();}
  if(cfg.key==='studio'||(['writing','essays','documents'].includes(cfg.key)&&!small))return;
  if(art){ctx.save();ctx.translate(x,y);drawCroptopArt(ctx,{kind:cfg.key==='bots'?'art':cfg.key==='art'?'site':cfg.key,width:size,height:size,phase,density,peers,...view,face:cfg.key==='bots'?(density-8+Math.floor(phase*2))%7:null});ctx.restore();}
  // The sound itself appears once it plays: heavy for what you have heard, fine for what is left.
  const progress=media&&media.duration?media.currentTime/media.duration:0;
  if(cfg.waveform&&!small&&progress){
   const bars=cfg.waveform,yy=h-36;ctx.strokeStyle=CT.ink;
   bars.forEach((v,i)=>{ctx.lineWidth=i/bars.length<progress?2.4:.8;ctx.beginPath();const xx=w*.3+i/bars.length*w*.48;ctx.moveTo(xx,yy-v*9);ctx.lineTo(xx,yy+v*9);ctx.stroke()});
  }
 };
 const choices=document.createElement('div');choices.className='ct-preview-choices';choices.addEventListener('click',e=>e.stopPropagation());choices.addEventListener('keydown',e=>e.stopPropagation());
 const icons={grid:'<rect x="2" y="2" width="5" height="5"/><rect x="11" y="2" width="5" height="5"/><rect x="2" y="11" width="5" height="5"/><rect x="11" y="11" width="5" height="5"/>',list:'<path d="M2 3h14M2 9h14M2 15h14"/>',symbol:'<path d="M9 1v16M1 9h16M3 3l12 12M3 15L15 3"/>',pause:'<path d="M6 3v12M12 3v12"/>',play:'<path d="m6 3 8 6-8 6z"/>'};
 const setIcon=(b,icon)=>b.innerHTML=`<svg viewBox="0 0 18 18" aria-hidden="true">${icons[icon]}</svg>`;
 const button=(name,content,action)=>{const b=document.createElement('button');b.type='button';b.title=name;b.setAttribute('aria-label',name);if(icons[content])setIcon(b,content);else b.textContent=content;b.onclick=action;choices.appendChild(b);return b;};
 if(cfg.key==='studio'){const instrument=document.createElement('div');instrument.className='ct-preview-instrument';const inner=document.createElement('div');instrument.appendChild(inner);box.appendChild(instrument);mountCroptopRhythm(inner,true);if(small)instrument.style.display='none';else if(photo){box.classList.add('ct-preview-photo-steps');const controls=inner.querySelector('.ct-rhythm-controls');if(controls){choices.classList.add('ct-rhythm','ct-rhythm-compact');choices.style.width='auto';choices.appendChild(controls);}}}
 if(!small){
  footer.appendChild(choices);
  if(cfg.key==='extensions'){
   icons.notice='<path d="M2 6h4l9-4v14l-9-4H2zM6 6v6l2 4H5l-2-4"/>';
   icons.reply='<path d="M2 3h14v10H8l-4 3v-3H2zM5 7h8M5 10h5"/>';
   const overlay=(name,icon,text,position,visible)=>{
    const strip=document.createElement('div');
    strip.style.cssText='position:absolute;pointer-events:none;font:600 14px/1.4 var(--font-family,system-ui);color:#171717;padding:9px 13px;'+position;
    strip.textContent=text;box.appendChild(strip);
    const toggle=button(name,icon,()=>{strip.hidden=!strip.hidden;toggle.setAttribute('aria-pressed',String(!strip.hidden))});
    strip.hidden=!visible;toggle.setAttribute('aria-pressed',String(visible));
   };
   overlay('Announcement','notice','Seven Dials, London, 1877','top:0;left:0;right:0;background:#f7e5ef',true);
   overlay('Comments','reply','Where was this taken?','bottom:78px;left:12px;background:white',false);
  }else if(cfg.key==='bots'){
   const slider=document.createElement('input');slider.type='range';slider.min=8;slider.max=18;slider.step=1;slider.value=density;slider.setAttribute('aria-label','Petals');slider.oninput=()=>{density=+slider.value;draw()};choices.appendChild(slider);
   const pause=button(running?'Pause animation':'Play animation',running?'pause':'play',()=>{running=!running;setIcon(pause,running?'pause':'play');pause.title=running?'Pause animation':'Play animation';pause.setAttribute('aria-label',pause.title)});
  }else if(cfg.key==='network'){
   rotatePeers(canvas,view,draw);
   const update=()=>{minus.disabled=peers<=2;plus.disabled=peers>=96;canvas.setAttribute('aria-label',`${peers+1} peers. Drag or use arrow keys to rotate.`);draw()};const minus=button('Remove peer','−',()=>{peers=Math.max(2,peers-1);update()});const plus=button('Add peer','+',()=>{peers=Math.min(96,peers+1);update()});update();
  }else if(cfg.key==='essays'){
   const text=document.createElement('div');text.className='ct-preview-writing ct-preview-essay';text.innerHTML='<strong>Croptop TLDR</strong><span>Make a website on your computer and share it with peers.</span><span class="ct-preview-essay-note">You’re looking at it now. This site is a Croptop site.</span>';box.appendChild(text);
  }else if(cfg.key==='documents'){
   const text=document.createElement('div');text.className='ct-preview-writing ct-preview-document';text.innerHTML='<strong>How Croptop works</strong><span><b>Architecture</b>Local files. A publishing key. A network of copies.<b>Technical guide</b>From your first post to the peers that keep it.</span>';box.appendChild(text);
  }else if(cfg.poem){
   const text=document.createElement('div');text.className='ct-preview-writing ct-preview-poem';
   const title=document.createElement('strong'),verse=document.createElement('span');
   title.textContent=cfg.poem.title;verse.textContent=cfg.poem.verse;
   text.append(title,verse);box.appendChild(text);
  }else if(cfg.media){
   const type=cfg.poster?'video':'audio';
   media=document.createElement(type);media.src=cfg.media;media.preload='metadata';media.setAttribute('aria-label',cfg.mediaLabel);
   if(type==='video'){media.className='ct-preview-video';media.poster=cfg.poster;media.playsInline=true;media.controls=true;media.hidden=true;media.addEventListener('click',e=>e.stopPropagation());}else media.style.display='none';
   const play=button('Play '+cfg.key,'play',async()=>{if(media.paused){try{if(type==='video')media.hidden=false;await media.play()}catch{play.title='Try playing again';}}else media.pause()});
   const state=()=>{const name=(media.paused?'Play ':'Pause ')+cfg.key;play.title=name;play.setAttribute('aria-label',name);setIcon(play,media.paused?'play':'pause');draw()};
   media.addEventListener('play',()=>{document.querySelectorAll('audio,video').forEach(other=>{if(other!==media)other.pause()});state()});media.addEventListener('pause',state);media.addEventListener('ended',state);media.addEventListener('timeupdate',draw);box.appendChild(media);
  }
 }
 const resize=()=>{const d=Math.min(devicePixelRatio||1,2);w=el.clientWidth;h=el.clientHeight;canvas.width=w*d;canvas.height=h*d;ctx.setTransform(d,0,0,d,0,0);draw()};const ro=new ResizeObserver(resize);ro.observe(el);resize();
 const io=new IntersectionObserver(es=>{visible=es[0].isIntersecting});io.observe(el);
 const animate=t=>{if(!el.isConnected){ro.disconnect();io.disconnect();if(media)media.pause();return}if(running&&visible&&!document.hidden&&t-last>48){phase+=.025;draw();last=t}requestAnimationFrame(animate)};requestAnimationFrame(animate);
}
