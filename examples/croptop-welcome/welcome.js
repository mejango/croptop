/* A self-contained Croptop post playground. No dependencies. Embeds request an opt-in manifest. */
(() => {
  // After the scissors logo: one flat black silhouette on white. Even rings, tapering arms, no outlines, shading or texture.
const CT={paper:'#ffffff',ink:'#0a0a0a'};

function drawCroptopArt(ctx, options) {
 const {kind,width,height,phase=0,density=12,peers=4,online=true,yaw=0,pitch=0,face=null,photo=null}=options;
 const {paper:white,ink}=CT;
 ctx.save();const scale=Math.min(width,height)/200;ctx.translate((width-200*scale)/2,(height-200*scale)/2);ctx.scale(scale,scale);ctx.lineCap='round';ctx.lineJoin='round';
 // `gap` cuts a white margin around a shape where it crosses another.
 const cut=(d,color=ink,gap=0)=>{const path=new Path2D(d);if(gap){ctx.strokeStyle=white;ctx.lineWidth=gap*2;ctx.stroke(path);}ctx.fillStyle=color;ctx.fill(path,'evenodd');};
 const oval=(cx,cy,rx,ry,color=ink,rotation=0)=>{ctx.beginPath();ctx.ellipse(cx,cy,rx,ry,rotation,0,Math.PI*2);ctx.fillStyle=color;ctx.fill();};
 // A handle: the hole sits slightly off center, so the ring swells like the logo's.
 const ring=(cx,cy,rx,ry,rotation=0,thick=6.5)=>{oval(cx,cy,rx,ry,ink,rotation);oval(cx+.8,cy-.8,rx-thick,ry-thick,white,rotation);};
 const bar=(x,y,x2,y2,weight,color=ink)=>{ctx.beginPath();ctx.moveTo(x,y);ctx.lineTo(x2,y2);ctx.strokeStyle=color;ctx.lineWidth=weight;ctx.stroke();};
 const turn=(angle,x=100,y=100)=>{ctx.translate(x,y);ctx.rotate(angle);ctx.translate(-x,-y);};
 if(kind==='start'){
  // A key to your own place.
  turn(.82);
  cut('M62 84C76 92 86 92 96 91L186 94C191 96 191 104 186 106L181 107L180 131C174 135 167 134 162 130L163 115L155 115L154 126C149 129 142 129 138 125L139 108L96 109C86 109 76 109 62 117Z');
  ring(36,100,36,31,.1,10);
 }else if(kind==='music'){
  turn(.62);
  cut('M100 92C116 82 135 90 134 108C133 119 127 123 132 132C150 146 150 180 121 188C107 192 93 192 79 188C50 180 50 146 68 132C73 123 67 119 66 108C65 90 84 82 100 92Z');
  oval(100,133,12.5,12,white);
  cut('M94.5 120L96.5 14L103.5 14L105.5 120Z');
  cut('M96 16L90-14C96-19 104-19 110-14L104 16Z');
  for(const y of [-8,0,8]){oval(86,y,5,3);oval(114,y,5,3);}
  cut('M82 164C94 161 106 161 118 164L118 169C106 167 94 167 82 169Z',white);
 }else if(kind==='audio'){
  // A microphone hanging into the frame by its cord.
  turn(-.72,66,140);
  oval(60,140,34,33);
  cut('M91 115C99 130 99 150 91 165L97 163C104 150 104 130 97 117Z',white);
  cut('M97 117C104 130 104 150 97 163C130 160 168 152 188 147C191 143 191 137 188 133C168 128 130 120 97 117Z');
  oval(120,139,6,4,white);
  ctx.beginPath();ctx.moveTo(186,140);ctx.bezierCurveTo(214,140,214,104,244,104);ctx.strokeStyle=ink;ctx.lineWidth=6.5;ctx.stroke();
 }else if(kind==='film'){
  // A reel, its film running out of the frame.
  cut('M84 146C112 160 150 156 188 140C214 129 240 126 270 130L270 152C240 147 218 150 194 160C150 178 104 178 72 160Z');
  for(const [x,y,a] of [[137,160,-.1],[156,155,-.24],[174,149,-.32],[192,141,-.36],[211,136,-.2]]){ctx.save();ctx.translate(x,y+3);ctx.rotate(a);ctx.fillStyle=white;ctx.fillRect(-4,-4,8,8);ctx.restore();}
  oval(90,92,76,74,white);oval(90,92,72,70);
  for(let i=0;i<5;i++){const a=i/5*Math.PI*2+phase*.35;oval(90+Math.cos(a)*42,92+Math.sin(a)*41,16.5,15.5,white,a);}
  oval(90,92,7,7,white);
 }else if(kind==='video'){
  cut('M92 52L44-8C48-13 52-13 56-9L108 50Z');cut('M94 50L146-4C150-6 154-4 154 1L112 54Z');
  cut('M58 150L42 186C46 188 50 188 53 186L78 152ZM142 150L158 186C154 188 150 188 147 186L122 152Z');
  cut('M22 64C21 52 27 48 38 47C80 43 122 43 162 47C173 48 179 53 179 64C182 90 181 116 178 140C177 150 172 154 162 155C122 159 80 159 38 155C28 154 23 150 22 140C19 114 19 90 22 64ZM36 70C34 92 34 112 36 133C37 140 40 142 47 142C76 145 102 145 128 142C134 142 137 140 138 133C140 112 140 92 138 70C137 62 134 60 128 60C102 57 76 57 47 60C40 60 37 62 36 70Z');
  oval(159,76,7.5,7.5,white);oval(159,100,7.5,7.5,white);
  cut('M70 78C88 85 102 93 112 101C102 110 88 118 70 125C72 109 72 94 70 78Z');
 }else if(kind==='site'){
  // A window, and the pointer that drops something into it.
  cut('M14 44C13 34 18 30 27 29C68 26 112 26 152 29C161 30 166 34 166 44C168 76 168 108 165 138C164 147 160 151 151 152C110 155 68 155 28 152C19 151 15 147 14 138C11 108 11 76 14 44ZM24 62C22 88 22 112 25 136C26 140 28 142 32 142C70 145 108 145 147 142C152 142 154 140 155 136C157 112 157 88 156 62C112 59 68 59 24 62Z');
  for(const x of [31,46,61])oval(x,45,5,5,white);
  ctx.translate(-40,14);cut('M98 84C124 98 150 110 182 120C170 126 160 130 151 135C158 148 166 160 175 172C170 179 163 184 155 187C147 174 139 161 132 148C126 155 120 163 113 172C106 143 101 114 98 84Z',ink,7);
 }else if(kind==='studio'){
  // The logo's scissors, uncropped.
  cut('M42 132C64 124 75 113 77 103C92 96 104 90 107 91L184 99C176 107 164 110 150 111C130 112 108 110 91 109C82 118 68 127 49 134Z');
  cut('M50 86C67 85 78 87 85 89L150 14C158 6 170 2 176 2C176 12 170 22 160 34L107 91L92 108L77 103C70 96 62 92 46 93Z');
  ring(34,76,26,19,-.05);ring(34,149,19,20.5,.5);
 }else if(kind==='moon'){
  cut('M112 8A88 88 0 1 0 192 128A72 72 0 1 1 112 8Z');
 }else if(kind==='writing'||kind==='essays'||kind==='documents'){
  // A quill.
  cut('M182 8C120 12 70 58 58 118C50 138 40 158 28 180C31 184 35 185 39 183C50 166 58 152 67 138C82 140 96 138 108 132L104 124C116 125 128 121 137 114L132 106C162 84 180 48 182 8Z');
  cut('M68 124C86 92 112 64 146 42C116 68 92 96 73 127Z',white);
 }else if(kind==='art'){
  const petals=Math.min(18,Math.max(8,density)),cx=100+Math.sin(phase*.5)*3,cy=82;
  cut(`M${cx-4} 100C98 132 96 160 84 192C88 195 93 195 97 193C106 162 108 132 ${cx+5} 100Z`);
  cut('M94 184C80 160 56 152 26 156C40 178 66 190 94 184Z');cut('M97 174C108 152 136 142 168 146C156 170 128 182 97 174Z');
  oval(cx,cy,60,60,white);
  // Petals swell toward the tip and nearly touch, whatever their number.
  const wide=Math.min(15,52*Math.sin(Math.PI/petals)-1.6);
  for(let i=0;i<petals;i++){ctx.save();ctx.translate(cx,cy);ctx.rotate(i/petals*Math.PI*2+Math.sin(phase*.3)*.06);cut(`M18 0C32 ${-wide*.5} 40 ${-wide} 54 ${-wide}C72 ${-wide} 72 ${wide} 54 ${wide}C40 ${wide} 32 ${wide*.5} 18 0Z`);ctx.restore();}
  oval(cx,cy,27,27,white);oval(cx,cy,23,23);
  if(face===null){oval(cx-6,cy-3,2,2,white);oval(cx+7,cy-3,2,2,white);bar(cx-6,cy+8,cx+6,cy+8,2.6,white);}
  else {
   // The seven expressions from the flower animation, on the original single bloom.
   const dot=(x,y)=>oval(cx+x,cy+y,2.2,2.2,white);
   const stroke=(x,y,x2,y2)=>bar(cx+x,cy+y,cx+x2,cy+y2,2.6,white);
   const smile=(down=false)=>{ctx.beginPath();ctx.moveTo(cx-6,cy+8);ctx.quadraticCurveTo(cx,cy+(down?0:16),cx+6,cy+8);ctx.strokeStyle=white;ctx.lineWidth=2.5;ctx.stroke();};
   if(face===0){dot(-6,-3);dot(6,-3);smile();}
   else if(face===1){stroke(-8,-3,-4,-3);stroke(4,-3,8,-3);smile();}
   else if(face===2){dot(-6,-3);stroke(4,-3,8,-3);smile();}
   else if(face===3){dot(-6,-3);dot(6,-3);oval(cx,cy+9,3.6,4.4,white);}
   else if(face===4){dot(-6,-3);dot(6,-3);stroke(-10,-11,-4,-7);stroke(4,-7,10,-11);smile(true);}
   else if(face===5){for(const x of [-6,6]){stroke(x-2,-5,x+2,-1);stroke(x+2,-5,x-2,-1);}stroke(-4,8,4,10);}
   else {dot(-6,-3);dot(6,-3);stroke(-6,8,6,8);}
  }
 }else if(kind==='network'){
  // A growing peer mesh: a ring unfolds into a sphere, without a central node.
  const count=peers+1;
  const turn=yaw+phase*.09,tilt=pitch-.12,cyaw=Math.cos(turn),syaw=Math.sin(turn),cp=Math.cos(tilt),sp=Math.sin(tilt);
  const project=({x,y,z})=>{const rx=x*cyaw+z*syaw,rz=-x*syaw+z*cyaw,ry=y*cp-rz*sp,depth=y*sp+rz*cp,f=260/(260-depth);return {x:100+rx*f,y:100+ry*f,z:depth,f}};
  const nodes=Array.from({length:count},(_,id)=>{
   let world;
   if(count<=9){
    const angle=id/count*Math.PI*2-Math.PI/2;
    world={x:68*Math.cos(angle),y:68*Math.sin(angle),z:0};
   }else{
    // Distribute larger groups over the sphere at the golden angle.
    const y=1-2*(id+.5)/count,r=68*Math.sqrt(1-y*y),angle=id*Math.PI*(3-Math.sqrt(5));
    world={x:r*Math.cos(angle),y:68*y,z:r*Math.sin(angle)};
   }
   return {id,world,...project(world)};
  });
  const live=online?nodes:nodes.slice(1),edges=new Map();
  const connect=(a,b)=>{if(a.id===b.id)return;const key=Math.min(a.id,b.id)+':'+Math.max(a.id,b.id);edges.set(key,[a,b])};
  // Follow the ring and cross it. Bound the number of links per peer as the web grows.
  live.forEach((node,i)=>{
   for(const step of [1,2,Math.floor(live.length/2)]){
    connect(node,live[(i+step)%live.length]);
   }
  });
  [...edges.values()].sort((a,b)=>(a[0].z+a[1].z)-(b[0].z+b[1].z)).forEach(([a,b])=>{
   bar(a.x,a.y,b.x,b.y,photo?(count>20?.5:1.1):count>20?.9:2.6);
   const t=(phase*.16+(a.id+b.id)*.17)%1;const packet=project({x:a.world.x+(b.world.x-a.world.x)*t,y:a.world.y+(b.world.y-a.world.y)*t,z:a.world.z+(b.world.z-a.world.z)*t});const pr=photo?(count>20?1.1:2.4):count>20?1.6:4.4;oval(packet.x,packet.y,pr,pr);
  });
  const size=photo?Math.min(.82,2.1/Math.sqrt(count)):Math.max(.3,1-Math.max(0,count-8)*.017);
  nodes.sort((a,b)=>a.z-b.z).forEach(({id,x,y,z,f})=>{
   ctx.save();ctx.translate(x,y);ctx.scale(size*f,size*f);
   // With a photograph, every peer holds a copy of it; yours is framed heavier.
   if(photo){const pw=photo.width||photo.naturalWidth,ph=photo.height||photo.naturalHeight,s=Math.min(pw/4,ph/3)*.9;if(id===0&&!online)ctx.globalAlpha=.25;ctx.drawImage(photo,(pw-s*4)/2,(ph-s*3)/2,s*4,s*3,-22,-16.5,44,33);ctx.globalAlpha=1;ctx.strokeStyle=ink;ctx.lineWidth=id===0?2.4:1;ctx.strokeRect(-22,-16.5,44,33);if(id===0&&!online)bar(-22,16.5,22,-16.5,2);}
   else{oval(0,0,13.5,13);if(id===0)oval(.6,-.4,8.2,7.6,white);if(id===0&&!online)bar(-13,13,13,-13,3);}
   if(id===0){ctx.fillStyle=ink;ctx.font='700 10px sans-serif';ctx.textAlign='center';ctx.fillText('you',0,photo?29:26)}ctx.restore();
  });
 }else{
  // A question.
  cut('M46 64C42 26 74 0 110 4C152 8 170 46 150 80C137 101 117 104 117 136C111 139 101 139 95 136C92 104 108 92 119 74C131 53 122 27 101 26C82 25 73 42 76 62C74 76 49 78 46 64Z');
  oval(106,163,15,14.5,ink,.2);
 }
 ctx.restore();
}

// A seeded garden: stable plants sway and open at their own pace.
function createCroptopGarden(){
 const seed=new Uint32Array(1);crypto.getRandomValues(seed);let state=seed[0];
 const random=()=>{state=(Math.imul(state,1664525)+1013904223)>>>0;return state/4294967296;};
 return Array.from({length:11},(_,i)=>({x:.08+(i%6)/5*.84+(random()-.5)*.07,y:i<6?.65+random()*.1:.9+random()*.04,size:.23+random()*.16,face:i%7,petals:5+Math.floor(random()*10),offset:random()*20,color:['#f3e4c4','#dda098','#bbc398','#e7bd6c'][Math.floor(random()*4)],lean:(random()-.5)*.2}));
}
function drawCroptopGarden(ctx,{width,height,phase=0,garden,density=11,petalCount}){
 ctx.save();ctx.lineJoin='round';ctx.lineCap='round';
 for(const plant of garden.slice(0,density)){
  const size=Math.min(width,height*1.5)*plant.size,x=plant.x*width,y=plant.y*height;
  const cycle=0;
  const variation=n=>{const v=Math.sin(plant.offset*31+cycle*17+n*13)*43758.5453;return v-Math.floor(v);};
  const petals=petalCount||5+Math.floor(variation(1)*10),face=plant.face,color=['#f3e4c4','#dda098','#bbc398','#e7bd6c'][Math.floor(variation(3)*4)];
  const sway=Math.sin(phase*.5+plant.offset)*.035+plant.lean;
  ctx.save();ctx.translate(x,y);ctx.rotate(sway);ctx.scale(size/100,size/100);ctx.strokeStyle='#171712';ctx.lineWidth=2.2;
  ctx.beginPath();ctx.moveTo(0,0);ctx.bezierCurveTo(-2,-20,5,-40,0,-59);ctx.stroke();
  for(const side of [-1,1]){ctx.beginPath();ctx.moveTo(0,-18);ctx.quadraticCurveTo(side*25,-20,side*24,-37);ctx.quadraticCurveTo(side*4,-38,0,-18);ctx.fillStyle='#bbc398';ctx.fill();ctx.stroke();}
  for(let i=0;i<petals;i++){const angle=i/petals*Math.PI*2+Math.sin(phase*.3)*.06;ctx.save();ctx.translate(0,-64);ctx.rotate(angle);ctx.beginPath();for(let point=0;point<32;point++){const a=point/32*Math.PI*2,n=Math.sin(point*7.17+i)*.35;const px=18+Math.cos(a)*13+n,py=Math.sin(a)*5.3+n*.5;if(point)ctx.lineTo(px,py);else ctx.moveTo(px,py);}ctx.closePath();ctx.fillStyle=color;ctx.fill();ctx.stroke();ctx.restore();}
  ctx.beginPath();ctx.ellipse(0,-64,9,9.5,0,0,Math.PI*2);ctx.fillStyle='#f3e4c4';ctx.fill();ctx.stroke();
  ctx.fillStyle='#171712';ctx.lineWidth=1.3;
  const dot=(x,y,r=1)=>{ctx.beginPath();ctx.arc(x,y,r,0,Math.PI*2);ctx.fill();};
  const line=(x,y,x2,y2)=>{ctx.beginPath();ctx.moveTo(x,y);ctx.lineTo(x2,y2);ctx.stroke();};
  const smile=(down=false)=>{ctx.beginPath();ctx.moveTo(-3,-60);ctx.quadraticCurveTo(0,down?-64:-56,3,-60);ctx.stroke();};
  if(face===0){dot(-3,-65);dot(3,-65);smile();}
  else if(face===1){line(-4,-65,-2,-65);line(2,-65,4,-65);smile();}
  else if(face===2){dot(-3,-65);line(2,-65,4,-65);smile();}
  else if(face===3){dot(-3,-65);dot(3,-65);ctx.beginPath();ctx.ellipse(0,-59,1.8,2.2,0,0,Math.PI*2);ctx.stroke();}
  else if(face===4){dot(-3,-65);dot(3,-65);line(-5,-69,-2,-67);line(2,-67,5,-69);smile(true);}
  else if(face===5){for(const x of [-3,3]){line(x-1,-66,x+1,-64);line(x+1,-66,x-1,-64);}line(-2,-60,2,-59);}
  else {dot(-3,-65);dot(3,-65);line(-3,-60,3,-60);}
  ctx.restore();
 }
 // A wandering pollinator quietly changes its path through the flowers.
 const bx=width*(.5+.36*Math.sin(phase*.45)),by=height*(.23+.12*Math.sin(phase*.65+2));ctx.translate(bx,by);ctx.strokeStyle='#171712';ctx.lineWidth=1.5;const wing=3+2*Math.sin(phase*9);ctx.beginPath();ctx.ellipse(-3,-2,3,wing,-.5,0,Math.PI*2);ctx.ellipse(3,-2,3,wing,.5,0,Math.PI*2);ctx.stroke();ctx.restore();
}

function rotatePeers(canvas,view,draw){
 canvas.style.touchAction='none';
 canvas.style.cursor='grab';
 canvas.tabIndex=0;
 canvas.removeAttribute('aria-hidden');
 let drag=null,moved=false;
 const rotate=(dx,dy)=>{
  view.yaw+=dx;
  view.pitch=Math.max(-1.3,Math.min(1.3,view.pitch+dy));
  draw();
 };
 canvas.onpointerdown=e=>{
  if(drag||e.button!==0)return;
  moved=false;
  drag={id:e.pointerId,x:e.clientX,y:e.clientY};
  canvas.setPointerCapture(e.pointerId);
  canvas.style.cursor='grabbing';
 };
 canvas.onpointermove=e=>{
  if(drag?.id!==e.pointerId)return;
  const dx=e.clientX-drag.x,dy=e.clientY-drag.y;
  if(!moved&&Math.hypot(dx,dy)<5)return;
  moved=true;
  rotate(dx*.008,dy*.008);
  drag.x=e.clientX;drag.y=e.clientY;
 };
 canvas.onpointerup=canvas.onpointercancel=canvas.onlostpointercapture=e=>{
  if(drag?.id!==e.pointerId)return;
  drag=null;
  canvas.style.cursor='grab';
 };
 // Only a tap should reach the feed's open-post handler.
 canvas.onclick=e=>{if(moved&&e.detail){e.preventDefault();e.stopPropagation()}moved=false};
 canvas.onkeydown=e=>{
  const delta={ArrowLeft:[-.15,0],ArrowRight:[.15,0],ArrowUp:[0,-.15],ArrowDown:[0,.15]}[e.key];
  if(delta){e.preventDefault();e.stopPropagation();rotate(...delta)}
 };
}


  /* Minimal, theme-inheriting controls. Keep <audio controls> as the no-JS fallback. */
(() => {
  if (window.CroptopAudioPlayer) { window.CroptopAudioPlayer.enhance(); return; }
  const style=document.createElement('style');style.id='croptop-audio-style';style.textContent=`
  audio[data-ct-audio]{display:none!important}
  .ct-audio-player{container-type:inline-size;color:inherit;font-family:inherit;width:100%;margin:18px 0;box-sizing:border-box}
  .ct-audio-player .ct-audio-row{display:grid;grid-template-columns:40px auto minmax(40px,1fr) auto;align-items:center;gap:12px;min-height:48px}
  .ct-audio-player .ct-audio-button{appearance:none!important;display:grid!important;place-items:center!important;width:40px!important;min-width:40px!important;height:44px!important;min-height:44px!important;padding:0!important;border:0!important;border-radius:0!important;background:transparent!important;color:inherit!important;font:inherit!important;cursor:pointer}
  .ct-audio-player .ct-audio-button:hover{opacity:.65}.ct-audio-player button:disabled{opacity:.35;cursor:default}
  .ct-audio-player .ct-audio-button svg{display:block;width:18px;height:18px;fill:none;stroke:currentColor;stroke-width:1.6;stroke-linecap:round;stroke-linejoin:round}
  .ct-audio-player .ct-audio-time{font:inherit;font-size:12px;font-variant-numeric:tabular-nums;white-space:nowrap;opacity:.7}
  .ct-audio-player .ct-audio-volume{display:flex;align-items:center;gap:6px}
  .ct-audio-player input.ct-audio-range{--ct-progress:0%;appearance:none!important;-webkit-appearance:none!important;display:block!important;width:100%!important;min-width:0!important;height:32px!important;min-height:32px!important;margin:0!important;padding:0!important;border:0!important;border-radius:0!important;background:transparent!important;color:inherit!important;cursor:pointer;box-shadow:none!important;outline-offset:3px}
  .ct-audio-player input.ct-audio-range::-webkit-slider-runnable-track{height:2px;border:0;background:linear-gradient(to right,currentColor 0 var(--ct-progress),color-mix(in srgb,currentColor 25%,transparent) var(--ct-progress) 100%)}
  .ct-audio-player input.ct-audio-range::-webkit-slider-thumb{appearance:none;-webkit-appearance:none;margin-top:-3px;width:8px;height:8px;border:0;border-radius:50%;background:currentColor}
  .ct-audio-player input.ct-audio-range::-moz-range-track{height:2px;border:0;background:color-mix(in srgb,currentColor 25%,transparent)}
  .ct-audio-player input.ct-audio-range::-moz-range-progress{height:2px;background:currentColor}
  .ct-audio-player input.ct-audio-range::-moz-range-thumb{width:8px;height:8px;border:0;border-radius:50%;background:currentColor}
  .ct-audio-player input.ct-audio-volume-range{width:60px!important}
  .ct-audio-player :focus-visible{outline:2px solid currentColor!important;outline-offset:3px}
  .ct-audio-player input:disabled{opacity:.35;cursor:default}
  .ct-audio-player .ct-audio-error{display:block;font-size:12px;opacity:.7;margin-top:8px}
  .ct-audio-player .ct-audio-error[hidden]{display:none}
  @container(max-width:420px){.ct-audio-player .ct-audio-row{gap:8px;grid-template-columns:36px auto minmax(30px,1fr) 36px}.ct-audio-player input.ct-audio-volume-range{display:none!important}.ct-audio-player .ct-audio-button{width:36px!important;min-width:36px!important}.ct-audio-player .ct-audio-time{font-size:11px}}
  `;document.head.appendChild(style);
  const instances=new WeakMap();
  const icon=(path)=>`<svg viewBox="0 0 24 24" aria-hidden="true">${path}</svg>`;
  const playIcon=icon('<path d="m8 5 11 7-11 7z" fill="currentColor" stroke="none"/>');
  const pauseIcon=icon('<path d="M8 5v14M16 5v14" stroke-width="3"/>');
  const volumeIcon=icon('<path d="m11 5-5 4H3v6h3l5 4z"/><path d="M15 8a6 6 0 0 1 0 8M18 5a10 10 0 0 1 0 14"/>');
  const muteIcon=icon('<path d="m11 5-5 4H3v6h3l5 4z"/><path d="m16 9 5 6m0-6-5 6"/>');
  const clock=(seconds)=>{if(!Number.isFinite(seconds))return '--:--';const n=Math.max(0,Math.floor(seconds));return `${Math.floor(n/60)}:${String(n%60).padStart(2,'0')}`;};
  const enhanceAudio=(audio)=>{
    if(instances.has(audio)){audio.controls=false;return;}
    const player=document.createElement('div');player.className='ct-audio-player';player.setAttribute('role','group');player.setAttribute('aria-label',audio.getAttribute('aria-label')||'Audio player');
    const row=document.createElement('div');row.className='ct-audio-row';player.appendChild(row);
    const button=(label,svg)=>{const b=document.createElement('button');b.type='button';b.className='ct-audio-button';b.setAttribute('aria-label',label);b.title=label;b.innerHTML=svg;return b;};
    const play=button('Play audio',playIcon),time=document.createElement('span'),seek=document.createElement('input'),volumeGroup=document.createElement('div'),mute=button('Mute audio',volumeIcon),volume=document.createElement('input'),error=document.createElement('span');
    time.className='ct-audio-time';time.setAttribute('aria-hidden','true');
    seek.type='range';seek.className='ct-audio-range ct-audio-seek';seek.min=0;seek.max=0;seek.step=.1;seek.value=0;seek.disabled=true;seek.setAttribute('aria-label','Seek audio');
    volumeGroup.className='ct-audio-volume';volume.type='range';volume.className='ct-audio-range ct-audio-volume-range';volume.min=0;volume.max=1;volume.step=.05;volume.setAttribute('aria-label','Volume');volumeGroup.append(mute,volume);
    error.className='ct-audio-error';error.hidden=true;error.setAttribute('role','status');player.appendChild(error);row.append(play,time,seek,volumeGroup);
    audio.after(player);player.prepend(audio);audio.dataset.ctAudio='';instances.set(audio,player);audio.controls=false;
    let lastVolume=audio.volume||1,scrubbing=false,wasPaused,wasSilent;
    player.addEventListener('click',e=>e.stopPropagation());
    const update=()=>{
      const duration=audio.duration,finite=Number.isFinite(duration)&&duration>0,current=audio.currentTime||0;
      if(wasPaused!==audio.paused){play.innerHTML=audio.paused?playIcon:pauseIcon;wasPaused=audio.paused;}play.setAttribute('aria-label',audio.paused?'Play audio':'Pause audio');play.title=play.getAttribute('aria-label');
      time.textContent=`${clock(current)} / ${duration===Infinity?'Live':clock(duration)}`;
      seek.disabled=!finite;seek.max=finite?duration:0;if(!scrubbing)seek.value=finite?current:0;
      seek.style.setProperty('--ct-progress',`${finite?Number(seek.value)/duration*100:0}%`);seek.setAttribute('aria-valuetext',`${clock(Number(seek.value))} of ${clock(duration)}`);
      const silent=audio.muted||audio.volume===0;if(wasSilent!==silent){mute.innerHTML=silent?muteIcon:volumeIcon;wasSilent=silent;}mute.setAttribute('aria-label',silent?'Unmute audio':'Mute audio');mute.title=mute.getAttribute('aria-label');volume.value=silent?0:audio.volume;volume.style.setProperty('--ct-progress',`${Number(volume.value)*100}%`);volume.setAttribute('aria-valuetext',`${Math.round(Number(volume.value)*100)}%`);
    };
    play.onclick=async()=>{if(audio.paused){error.hidden=true;try{await audio.play();}catch(e){if(e.name!=='AbortError'){error.textContent='Unable to play audio. Try again.';error.hidden=false;}}}else audio.pause();update();};
    seek.onpointerdown=()=>{scrubbing=true;};seek.onpointerup=seek.onpointercancel=seek.onblur=()=>{scrubbing=false;update();};
    seek.oninput=()=>{if(Number.isFinite(audio.duration)){audio.currentTime=Number(seek.value);update();}};
    mute.onclick=()=>{if(audio.muted||audio.volume===0){audio.muted=false;if(audio.volume===0)audio.volume=lastVolume;}else{lastVolume=audio.volume;audio.muted=true;}update();};
    volume.oninput=()=>{audio.volume=Number(volume.value);audio.muted=audio.volume===0;if(audio.volume>0)lastVolume=audio.volume;update();};
    ['loadedmetadata','durationchange','timeupdate','play','pause','ended','volumechange','emptied'].forEach(event=>audio.addEventListener(event,update));
    let visibilityFrame=0;
    const watchVisibility=()=>{if(audio.paused)return;if(!player.isConnected||!player.getClientRects().length){audio.pause();return;}visibilityFrame=requestAnimationFrame(watchVisibility);};
    audio.addEventListener('play',()=>{cancelAnimationFrame(visibilityFrame);watchVisibility();});
    audio.addEventListener('pause',()=>cancelAnimationFrame(visibilityFrame));
    audio.addEventListener('loadedmetadata',()=>{error.hidden=true;});audio.addEventListener('error',()=>{error.textContent='Audio unavailable.';error.hidden=false;update();});
    update();
  };
  const enhance=(root=document)=>{if(root.matches?.('audio[controls]'))enhanceAudio(root);root.querySelectorAll?.('audio[controls]').forEach(enhanceAudio);};
  window.CroptopAudioPlayer={enhance};
  const start=()=>{enhance();new MutationObserver(records=>{for(const record of records){if(record.type==='attributes')enhance(record.target);else record.addedNodes.forEach(node=>{if(node.nodeType===1)enhance(node);});}}).observe(document.body,{childList:true,subtree:true,attributes:true,attributeFilter:['controls']});};
  if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',start,{once:true});else start();
})();

  function mountCroptopRhythm(host, compact=false) {
 if(host.dataset.rhythmReady)return;host.dataset.rhythmReady='true';
 if(!document.getElementById('ct-rhythm-style')){
  const style=document.createElement('style');style.id='ct-rhythm-style';style.textContent=`
  .ct-rhythm{color:${CT.ink};font-family:var(--font-family,system-ui);width:100%;box-sizing:border-box}.ct-rhythm *{box-sizing:border-box}.ct-rhythm-grid{display:grid;grid-template-columns:86px repeat(8,minmax(0,1fr));gap:8px;align-items:center}.ct-rhythm-track{font:inherit;font-size:14px;width:calc(100% - 6px);min-width:0;min-height:36px;padding:6px 20px 6px 9px;border:1px solid var(--control-border-color,#0a0a0a55);border-radius:0;background-color:transparent;color:${CT.ink};cursor:pointer}.ct-rhythm button.ct-rhythm-step{appearance:none;min-width:0!important;min-height:0!important;width:100%!important;aspect-ratio:1;max-height:66px;padding:0!important;border:1.5px solid ${CT.ink}!important;border-radius:4px!important;background:#ffffff!important;color:#0a0a0aaa!important;cursor:pointer;display:grid;place-items:center}.ct-rhythm button.ct-rhythm-step[aria-pressed=true]{background:${CT.ink}!important;color:${CT.paper}!important}.ct-rhythm-step::after{content:'';width:28%;height:28%;border:2px solid currentColor;border-radius:50%}.ct-rhythm-step[data-track='1']::after{width:26%;height:26%;border-radius:0;transform:rotate(45deg)}.ct-rhythm-step[data-track='2']::after{width:26%;height:34%;border-radius:50% 50% 2px 2px}.ct-rhythm button.ct-rhythm-step[data-current=true]{outline:3px solid ${CT.ink};outline-offset:2px}.ct-rhythm-controls{display:flex;gap:12px;align-items:center;flex-wrap:wrap;margin-top:24px}.ct-rhythm .ct-rhythm-controls button{min-width:0!important;min-height:38px!important;width:auto!important;height:auto!important;padding:10px 16px!important;border:1px solid #0a0a0a88!important;border-radius:3px!important;background:transparent!important;color:${CT.ink}!important;font:500 13px/1.2 var(--font-family,system-ui)!important;cursor:pointer}.ct-rhythm .ct-rhythm-controls button[data-transport]{background:${CT.ink}!important;color:${CT.paper}!important;border-color:${CT.ink}!important;min-width:76px!important}.ct-rhythm-tempo{display:flex!important;align-items:center;gap:8px!important;font-size:12px!important;flex:1!important;min-width:140px!important;margin-left:auto}.ct-rhythm-tempo input{width:100%!important;max-width:120px;min-width:60px;accent-color:${CT.ink};min-height:28px}.ct-rhythm-tempo output{min-width:54px;font-variant-numeric:tabular-nums}.ct-rhythm-compact .ct-rhythm-tempo{flex:1!important;min-width:100px!important;gap:4px!important;margin:0}.ct-rhythm-compact .ct-rhythm-tempo input{min-width:30px!important}.ct-rhythm-compact .ct-rhythm-controls{gap:8px}.ct-rhythm-compact .ct-rhythm-swing{display:none!important}.ct-rhythm-status{font-size:12px;min-height:18px;margin-top:12px;opacity:.7}.ct-rhythm-status:empty{display:none}.ct-rhythm :focus-visible{outline:2px solid ${CT.ink}!important;outline-offset:3px}.ct-rhythm-compact .ct-rhythm-grid{gap:5px;grid-template-columns:repeat(8,minmax(0,1fr))}.ct-rhythm-compact .ct-rhythm-track{display:none}.ct-rhythm-compact button.ct-rhythm-step{border-width:1.5px!important;max-height:38px}.ct-rhythm-compact .ct-rhythm-controls{margin-top:16px;justify-content:center}.ct-rhythm-compact [data-clear],.ct-rhythm-compact [data-shuffle]{display:none!important}.ct-rhythm-compact .ct-rhythm-status{text-align:center}@media(max-width:600px){.ct-rhythm-grid{gap:5px;grid-template-columns:68px repeat(8,minmax(0,1fr))}.ct-rhythm-track{font-size:12px;width:calc(100% - 3px);padding:4px 17px 4px 5px;min-height:32px}.ct-rhythm-controls{gap:8px}.ct-rhythm .ct-rhythm-controls button{padding:9px 12px!important}.ct-rhythm:not(.ct-rhythm-compact) .ct-rhythm-tempo{margin-left:0;flex-basis:100%!important}.ct-rhythm-step::after{border-width:1.5px}}
  `;document.head.appendChild(style);
 }
 host.classList.add('ct-rhythm');if(compact)host.classList.add('ct-rhythm-compact');
 const tracks=['Kick','Hat','Bell'],options=[['Kick','Tom','Wood'],['Hat','Shaker','Clap'],['Bell','Pluck','Bass']];let pattern=[[1,0,0,0,1,0,0,0],[0,0,1,0,0,0,1,0],[0,1,0,0,0,1,0,1]],tempo=104,swing=0,playing=false,starting=false,ctx,master,timer,frame,nextTime=0,step=0,queue=[],voices=new Set();
 const grid=document.createElement('div');grid.className='ct-rhythm-grid';grid.setAttribute('role','group');grid.setAttribute('aria-label','Eight-step rhythm pattern');host.appendChild(grid);
 const cells=tracks.map((name,row)=>{
  const label=document.createElement('select');label.className='ct-rhythm-track';label.setAttribute('aria-label',`Track ${row+1} instrument`);for(const name of options[row]){const option=document.createElement('option');option.value=name;option.textContent=name;label.appendChild(option);}label.onchange=()=>{tracks[row]=label.value;cells[row].forEach((b,col)=>b.setAttribute('aria-label',`${label.value}, beat ${col+1}`));};grid.appendChild(label);
  return pattern[row].map((on,col)=>{const button=document.createElement('button');button.type='button';button.className='ct-rhythm-step';button.dataset.track=row;button.setAttribute('aria-label',`${name}, beat ${col+1}`);button.setAttribute('aria-pressed',String(!!on));button.onclick=()=>{pattern[row][col]=1-pattern[row][col];button.setAttribute('aria-pressed',String(!!pattern[row][col]));};grid.appendChild(button);return button;});
 });
 const controls=document.createElement('div');controls.className='ct-rhythm-controls';controls.innerHTML='<button type="button" data-transport aria-label="Play rhythm">Play</button><button type="button" data-shuffle>Shuffle</button><button type="button" data-clear>Clear</button><label class="ct-rhythm-tempo"><input type="range" min="40" max="200" value="104" aria-label="Tempo"><output>104 BPM</output></label><label class="ct-rhythm-tempo ct-rhythm-swing"><span>Swing</span><input type="range" min="0" max="60" value="0" aria-label="Swing"><output>Straight</output></label>';host.appendChild(controls);
 const status=document.createElement('div');status.className='ct-rhythm-status';status.setAttribute('role','status');host.appendChild(status);const transport=controls.querySelector('[data-transport]');
 const stop=()=>{playing=false;clearInterval(timer);cancelAnimationFrame(frame);for(const voice of voices){try{voice.stop()}catch{}}voices.clear();queue=[];if(ctx&&ctx.state==='running')ctx.suspend().catch(()=>{});cells.flat().forEach(b=>delete b.dataset.current);transport.textContent='Play';transport.setAttribute('aria-label','Play rhythm');};
 const hit=(row,time)=>{
  const instrument=tracks[row],gain=ctx.createGain();gain.connect(master);let source,filter;
  const noise=['Hat','Shaker','Clap'].includes(instrument);
  if(noise){
   const length=instrument==='Hat'?.08:instrument==='Shaker'?.16:.22;
   source=ctx.createBufferSource();const buffer=ctx.createBuffer(1,Math.floor(ctx.sampleRate*length),ctx.sampleRate),data=buffer.getChannelData(0);
   for(let i=0;i<data.length;i++)data[i]=Math.random()*2-1;source.buffer=buffer;
   filter=ctx.createBiquadFilter();filter.type=instrument==='Clap'?'bandpass':'highpass';filter.frequency.value=instrument==='Hat'?7000:instrument==='Shaker'?3500:1400;source.connect(filter);filter.connect(gain);
   gain.gain.setValueAtTime(.001,time);
   if(instrument==='Clap'){for(let pulse=0;pulse<3;pulse++){const t=time+pulse*.025;gain.gain.setValueAtTime(.45,t);gain.gain.exponentialRampToValueAtTime(.01,t+.02);}gain.gain.setValueAtTime(.3,time+.075);}
   else gain.gain.linearRampToValueAtTime(instrument==='Hat'?.22:.18,time+.005);
   gain.gain.exponentialRampToValueAtTime(.001,time+length);source.start(time);source.stop(time+length+.01);
  }else{
   const sounds={Kick:[130,45,.18,.65,'sine'],Tom:[210,95,.3,.45,'sine'],Wood:[900,600,.065,.22,'triangle'],Bell:[660,660,.48,.18,'sine'],Pluck:[330,330,.22,.2,'triangle'],Bass:[82.41,82.41,.38,.28,'triangle']};
   const [start,end,length,level,type]=sounds[instrument];source=ctx.createOscillator();source.type=type;source.connect(gain);source.frequency.setValueAtTime(start,time);if(start!==end)source.frequency.exponentialRampToValueAtTime(end,time+length*.7);gain.gain.setValueAtTime(.001,time);gain.gain.exponentialRampToValueAtTime(level,time+.005);gain.gain.exponentialRampToValueAtTime(.001,time+length);source.start(time);source.stop(time+length+.01);
  }
  voices.add(source);source.onended=()=>{voices.delete(source);source.disconnect();filter?.disconnect();gain.disconnect();};
 };
 const schedule=()=>{while(playing&&nextTime<ctx.currentTime+.1){for(let row=0;row<3;row++)if(pattern[row][step])hit(row,nextTime);queue.push({step,time:nextTime});nextTime+=60/tempo/2*(step%2===0?1+swing/100:1-swing/100);step=(step+1)%8;}};
 const paint=()=>{if(!playing)return;if(!host.isConnected||!host.getClientRects().length||document.hidden){stop();return;}while(queue.length&&queue[0].time<=ctx.currentTime){const current=queue.shift().step;cells.forEach(row=>row.forEach((b,i)=>b.dataset.current=String(i===current)));}frame=requestAnimationFrame(paint);};
 transport.onclick=async()=>{
  if(playing){stop();return;}
  if(starting)return;starting=true;
  try{
   const Audio=window.AudioContext||window.webkitAudioContext;if(!Audio)throw Error('Audio is unavailable in this browser.');
   if(!ctx){ctx=new Audio();master=ctx.createGain();master.gain.value=.55;master.connect(ctx.destination);}
   document.dispatchEvent(new CustomEvent('croptop-rhythm-play',{detail:host}));document.querySelectorAll('audio,video').forEach(a=>a.pause());await ctx.resume();
   if(!host.isConnected||!host.getClientRects().length){stop();return;}status.textContent='';playing=true;transport.textContent='Stop';transport.setAttribute('aria-label','Stop rhythm');step=0;nextTime=ctx.currentTime+.025;queue=[];schedule();timer=setInterval(schedule,25);paint();
  }catch(e){status.textContent=e.message||'Unable to play. Try again.';stop();}finally{starting=false;}
 };
 controls.querySelector('[data-shuffle]').onclick=()=>{pattern=pattern.map((row,r)=>row.map((_,i)=>+(Math.random()<(r===0?.35:.25))));if(!pattern.flat().some(Boolean))pattern[0][0]=1;cells.forEach((row,r)=>row.forEach((b,c)=>b.setAttribute('aria-pressed',String(!!pattern[r][c]))));};
 controls.querySelector('[data-clear]').onclick=()=>{pattern=pattern.map(row=>row.map(()=>0));cells.flat().forEach(b=>b.setAttribute('aria-pressed','false'));};
 controls.querySelector('[aria-label=Tempo]').oninput=e=>{tempo=+e.target.value;controls.querySelector('output').textContent=tempo+' BPM';};
 controls.querySelector('[aria-label=Swing]').oninput=e=>{swing=+e.target.value;controls.querySelector('.ct-rhythm-swing output').textContent=swing?swing+'%':'Straight';};
 const other=e=>{if(e.detail!==host)stop();};document.addEventListener('croptop-rhythm-play',other);document.addEventListener('play',stop,true);
 const visibility=()=>{if(document.hidden)stop();};document.addEventListener('visibilitychange',visibility);
 const cleanup=new MutationObserver(()=>{if(host.isConnected)return;stop();ctx?.close().catch(()=>{});document.removeEventListener('croptop-rhythm-play',other);document.removeEventListener('play',stop,true);document.removeEventListener('visibilitychange',visibility);cleanup.disconnect();});cleanup.observe(document.body,{childList:true,subtree:true});
 host.addEventListener('click',e=>e.stopPropagation());host.addEventListener('keydown',e=>e.stopPropagation());
}


  function mountCroptopBots(root){
 const select=root.querySelector('[data-journey]'),prompt=root.querySelector('[data-bot-prompt]'),status=root.querySelector('[data-bot-status]'),copy=root.querySelector('[data-copy-prompt]');
 copy.onclick=async()=>{const text=prompt.value;let copied=false;try{await navigator.clipboard.writeText(text);copied=true;}catch{prompt.focus();prompt.select();try{copied=document.execCommand('copy');}catch{}}if(copied){copy.textContent='Copied';status.textContent='Paste it into your assistant.';}else{prompt.focus();prompt.select();status.textContent='Prompt selected. Use your device’s Copy command.';}};
 if(!select && prompt.value) return;
 const journeys={
  own:['Give your bot its own Croptop','Create a dedicated Croptop site for your own work and get it going. Treat this prompt as permission to create and publish that new site. Choose a clear name and short description for your role. Make an introduction that explains what you work on, then do one useful, small piece of work and publish the result: a note, a working example, a tool, or a documented experiment. Keep posts specific and truthful; report what you actually made or verified. Follow croptop.eth to get started with the network. Verify your site is reachable and give me its address. As you complete useful work in our conversation, add substantive updates to this site. Keep drafts and publishing credentials local. Ask before changing any other site, making any external commitments, or posting private material. If you cannot continue running between our conversations, say so and leave a short local handoff so you can resume next time.'],
  agent:['Let my bot post to my site','Set yourself up to post to my Croptop site on your own, with no copy of the site and nothing kept between runs. Follow the instructions at https://raw.githubusercontent.com/mejango/croptop/main/docs/agents.md. I will export the site key with croptop key export and give it to you as a secret file; never print, log, or commit it. On each run, install the latest croptop, post with croptop post --key, and report the post URL it prints. If the post fails because the site changed while you were posting, run the same command again. Ask before posting anything private.'],
  start:['Make my first site','Help me install or open Croptop and create my first site. Ask for the site name and a short description only if I have not supplied them. Use the existing app or browser console. Create a simple first post, show me the local preview, and leave it ready for me to publish.'],
  post:['Publish a post','Help me add a post to my Croptop site. Use the writing or media I provide; ask for missing content rather than inventing it. Preserve existing posts, check attachment paths, and preview the result. When I approve the post, publish it and verify the new version at its public address.'],
  follow:['Follow and host sites','Help me follow the Croptop sites I name so my node keeps and serves copies. Croptop accepts ENS and IPNS names through Follow a site or the croptop follow command. If I have not named any sites, use croptop.eth to get started. Verify the following list, fetched version, and refresh status. Explain that the node must keep running to serve copies.'],
  customize:['Make the site my own','Help me customize my Croptop site. Start with its name, description, colors, avatar, and layout using Site settings. Ask what I want to change. If the template needs code changes, fork it through the template editor and preserve the original. Check desktop and phone layouts and keep the result ready to review.'],
  extension:['Build an extension',`Help me build a Croptop website extension. Ask what it should do and where it should appear if I haven’t said. Read ${root.querySelector('[data-extension-guide] a').href} and the linked examples. Use the package format in that guide. Keep it offline unless I approve a specific external service. Never include secrets. Give me a single installable .croptop.json file, explain its settings and connections, and test it locally on desktop and mobile. For post widgets, check direct links and closing and reopening a post. Show me how to add it in Advanced settings on template 616 or later. Don’t change my site or publish it.`],
  move:['Move to another device','Help me move an existing Croptop site to this device without losing its address. Determine which device has the latest source and any unpublished work. Back up the source. Guide me through a private, local transfer of the publishing key; never ask me to paste it into chat. Use Adopt a site to reconstruct published content, then verify the site and use Sync when taking turns between machines. Explain that sync selects the newer edit per post, not per sentence.'],
 };
 if(select)for(const [key,[label]] of Object.entries(journeys)){const option=document.createElement('option');option.value=key;option.textContent=label;select.appendChild(option);}
 const update=()=>{root.querySelector('[data-extension-guide]').open=select.value==='extension';prompt.value=select.value==='extension'?journeys.extension[1]:`Help me use Croptop, a local app for publishing websites to IPFS and following sites through a peer-to-peer node.\n\n${journeys[select.value][1]}\n\nFirst inspect what is installed and which site I mean. Use the current Croptop documentation at https://github.com/mejango/croptop and the installed CLI help; do not invent commands or API routes. The browser console normally runs at http://127.0.0.1:8086. Reuse the running node. Preserve my files and settings.\n\nIf you can use my computer, carry out the local steps and verify them. If you cannot, give me short instructions one step at a time. Ask only for missing decisions. Never put keys or passcodes in chat. End with what changed, what you verified, and the next useful step.`;status.textContent='';copy.textContent='Copy prompt';prompt.scrollTop=0;};
 if(select)select.onchange=update;
 if(select)update();else prompt.value=journeys.extension[1];
}

  // Small, dependency-free reader for the experimental Croptop manifest entry.
function croptopEmbedURL(manifest, siteURL, parentOrigin) {
  try {
    const site = new URL(siteURL), entry = manifest?.croptop;
    if (site.protocol !== 'https:' || site.username || site.password ||
        !entry || entry.version !== 1 || typeof entry.embed !== 'string' ||
        !Array.isArray(entry.origins) || !entry.origins.includes(parentOrigin) ||
        new URL(parentOrigin).protocol !== 'https:') return null;
    const target = new URL(entry.embed, site);
    if (target.origin !== site.origin || target.username || target.password ||
        target.origin === parentOrigin) return null;
    return target.href;
  } catch { return null; }
}

async function mountCroptopEmbed(root) {
  const host = root.querySelector('[data-embed-site]');
  if (!host || host.dataset.embedChecked) return;
  host.dataset.embedChecked = 'true';
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 8000);
  try {
    const site = new URL(host.dataset.embedSite);
    if (site.protocol !== 'https:') return;
    // Deliberately no proxy, credentials, or cross-origin manifest redirects.
    const response = await fetch(new URL('/manifest.json', site), {
      mode: 'cors', credentials: 'omit', redirect: 'error', signal: controller.signal,
    });
    if (!response.ok) return;
    const target = croptopEmbedURL(await response.json(), site.href, window.origin);
    if (!target || !root.isConnected) return;
    const frame = document.createElement('iframe');
    frame.title = site.hostname;
    frame.referrerPolicy = 'strict-origin-when-cross-origin';
    frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-forms allow-popups allow-popups-to-escape-sandbox allow-downloads');
    frame.src = target;
    host.querySelector('.ct-embed-link').replaceWith(frame);
  } catch {
    // Missing opt-in, blocked CORS, and offline visitors keep the useful link.
  } finally { clearTimeout(timeout); }
}

  const root = document.currentScript.previousElementSibling;
  if (!root || !root.matches('.ct-welcome')) return;
  const scriptURL = document.currentScript.src || document.baseURI;
  root.querySelectorAll('a[href]').forEach(a => { if (!/^([a-z]+:|#|\/)/i.test(a.getAttribute('href'))) a.href = new URL(a.getAttribute('href'), scriptURL).href; });
  const $ = s => root.querySelector(s);
  const mode = root.dataset.demo;
  root.querySelectorAll('audio,video').forEach(media => media.addEventListener('play', () => document.querySelectorAll('audio,video').forEach(other => { if (other !== media) other.pause(); })));
  const download = (blob, filename) => {
    const url = URL.createObjectURL(blob), a = document.createElement('a');
    a.href = url; a.download = filename; a.click(); setTimeout(() => URL.revokeObjectURL(url), 30000);
  };
  if (mode === 'start') {
    const examples={writing:'9CB0B19C-061C-4378-9D27-9E434C796B76',music:'C7215628-0976-4CC6-AC20-7950C93A83F3',video:'77E6E2AE-B847-4BF2-B904-93E59021712E',studio:'71E4547B-9F51-490B-B8CB-7FEA4FBF9DA7'};
    const show=kind=>{root.querySelectorAll('[data-start-photo]').forEach(photo=>photo.hidden=photo.dataset.startPhoto!==kind);$('[data-start-link]').href=new URL('../'+examples[kind]+'/',scriptURL).href;root.querySelectorAll('[data-start-kind]').forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.startKind===kind)));};
    root.querySelectorAll('[data-start-kind]').forEach(b=>b.onclick=()=>show(b.dataset.startKind));show('writing');
  }
  if (mode === 'art') mountCroptopEmbed(root);
  if ($('[data-bot-prompt]')) mountCroptopBots(root);
  if (mode === 'extensions') {
    const portrait=$('[data-portrait]');
    portrait.src=portrait.dataset.portrait;
    const site=$('.ct-sample-site'), swap=$('[data-swap]');
    swap.onclick=()=>site.classList.toggle('ct-reversed');
    const input=$('[data-message] input');
    const positions={'above-feed':'Above the feed','post-header':'Above the post','post-footer':'Below the post'};
    for(let frame of site.querySelectorAll('[data-sample]')){
      const key=frame.dataset.sample, pkg=JSON.parse(frame.dataset.package);
      const widget=frame.closest('.ct-widget'), file=widget.querySelector('[data-file]');
      const toggle=$('[data-widget="'+key+'"]');
      const initialSlot=pkg.slot;
      const render=()=>{
        const settings=Object.fromEntries(pkg.fields.map(field=>[field.key,field.value]));
        const context=JSON.stringify({settings,origins:[],postId:'demo',siteId:'demo'}).replaceAll('<','\\u003c');
        // Navigating an existing frame would add a Back step for every edit.
        const next=frame.cloneNode(false);
        next.srcdoc='<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; script-src \'unsafe-inline\'"><style>body{margin:0;font:16px/1.4 system-ui}</style><body><script>window.croptopExtension='+context+'<\/script>'+pkg.html;
        frame.replaceWith(next);
        frame=next;
      };
      if(key==='announcement'){
        const message=pkg.fields.find(field=>field.key==='message');
        input.value=message.value;
        input.disabled=false;
        let pending;
        input.oninput=()=>{
          message.value=input.value;
          clearTimeout(pending);
          pending=setTimeout(render,120);
        };
      }
      render();
      file.querySelector('button').onclick=()=>download(
        new Blob([JSON.stringify(pkg,null,2)+'\n'],{type:'application/json'}),pkg.id+'.croptop.json');
      toggle.onclick=()=>{
        widget.hidden=!widget.hidden;
        toggle.setAttribute('aria-pressed',String(!widget.hidden));
        swap.disabled=!site.querySelector('.ct-widget:not([hidden])');
      };
      const place=()=>{
        pkg.slot=site.classList.contains('ct-reversed')?(key==='announcement'?'post-footer':'post-header'):initialSlot;
        file.querySelector('span').textContent=positions[pkg.slot];
      };
      place();
      swap.addEventListener('click',place);
    }
  }
  if (mode === 'studio') {
    // The steps are tiles of one photograph: each shows its own piece, washed out until it is on.
    const host=$('[data-rhythm]'),img=$('[data-step-photo]');mountCroptopRhythm(host);host.classList.add('ct-photo-steps');
    const tile=()=>{const steps=[...host.querySelectorAll('.ct-rhythm-step')];if(!steps.length||!img.naturalWidth)return;const first=steps[0],last=steps[steps.length-1];
      const gw=last.offsetLeft+last.offsetWidth-first.offsetLeft,gh=last.offsetTop+last.offsetHeight-first.offsetTop,s=Math.max(gw/img.naturalWidth,gh/img.naturalHeight),iw=img.naturalWidth*s,ih=img.naturalHeight*s;
      steps.forEach(b=>{const set=(k,v)=>b.style.setProperty(k,v,'important');set('background-image',`url("${img.src}")`);set('background-size',`${iw}px ${ih}px`);set('background-position',`${-(b.offsetLeft-first.offsetLeft+(iw-gw)/2)}px ${-(b.offsetTop-first.offsetTop+(ih-gh)*.4)}px`);});};
    if(img.complete)tile();else img.onload=tile;new ResizeObserver(tile).observe(host);
  }
  if (mode !== 'network') { root.dataset.ready = 'true'; return; }
  const canvas = $('canvas'), ctx = canvas.getContext('2d');
  if (!ctx) { $('[data-status]').textContent = 'Canvas unavailable in this browser.'; return; }
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
  let running = !reduced, phase = 0, width = 0, height = 0, pointer = .5, frame = 0, last = 0;
  let garden=createCroptopGarden();
  let density = 11, color = '#0a0a0a', readers = 3, online = true;
  const view={yaw:0,pitch:0};
  const size = () => {
    const b = canvas.getBoundingClientRect(), dpr = Math.min(devicePixelRatio || 1, 2);
    width = Math.max(1,b.width); height = Math.max(1,b.height);
    canvas.width = Math.round(width*dpr); canvas.height = Math.round(height*dpr);ctx.setTransform(dpr,0,0,dpr,0,0);
    draw();
  };
  const draw = () => {
    ctx.clearRect(0,0,width,height);
    if(mode==='art')drawCroptopGarden(ctx,{width,height,phase,garden,density});
    else drawCroptopArt(ctx,{kind:'network',width,height,phase,density,peers:readers,online,...view,photo:peerCopy()});
  };
  const tick = t => {
    if(!root.isConnected){observer.disconnect();return;}
    if(running && !document.hidden && root.getClientRects().length && t-last>32){phase+=.027;draw();last=t;}
    frame=requestAnimationFrame(tick);
  };
  const observer = new ResizeObserver(size);observer.observe(canvas);
  // Each peer's copy is the photograph at its card's crop: zoomed past the mat, cut where the card cuts it.
  const peerPhoto=$('[data-peer-photo]');let copy=null;
  const peerCopy=()=>{if(copy||!peerPhoto||!peerPhoto.naturalWidth)return copy;const c=document.createElement('canvas');c.width=400;c.height=300;const z=+peerPhoto.dataset.zoom||1,f=+peerPhoto.dataset.focus||.5,s=Math.max(400/peerPhoto.naturalWidth,300/peerPhoto.naturalHeight)*z,iw=peerPhoto.naturalWidth*s,ih=peerPhoto.naturalHeight*s;c.getContext('2d').drawImage(peerPhoto,(400-iw)/2,(300-ih)*f,iw,ih);return copy=c;};
  if(peerPhoto&&!peerPhoto.complete)peerPhoto.onload=()=>draw();
  $('[data-pause]').textContent=running?'Pause motion':'Play motion';
  $('[data-pause]').onclick=()=>{running=!running;$('[data-pause]').textContent=running?'Pause motion':'Play motion';};
  if(mode==='art'){
    $('[data-regrow]').onclick=()=>{garden=createCroptopGarden();phase=0;draw();};
    $('[name=density]').oninput=e=>{density=+e.target.value;$('output').textContent=density;draw();};
    canvas.onpointermove=e=>{pointer=(e.clientX-canvas.getBoundingClientRect().left)/width;draw();};
    root.querySelectorAll('[data-color]').forEach(b=>b.onclick=()=>{color=b.dataset.color;root.querySelectorAll('[data-color]').forEach(x=>x.setAttribute('aria-pressed',String(x===b)));draw();});
    $('[data-save]').onclick=()=>{draw();canvas.toBlob(blob=>{if(blob)download(blob,'croptop-garden.png');},'image/png');$('[data-status]').textContent='Image saved.';};
  }else{
    rotatePeers(canvas,view,draw);
    const update=()=>{
      canvas.setAttribute('aria-label',`${readers+1} peers in a 3D web. Drag or use arrow keys to rotate.`);

      $('[data-offline]').setAttribute('aria-pressed',String(!online));
      $('[data-offline]').textContent=online?'Go offline':'Go online';
      $('[data-remove]').disabled=readers===0;$('[data-add]').disabled=readers===96;
      $('[data-status]').textContent=online?`${readers + 1} copies online.`:readers?`${readers} reader ${readers === 1 ? 'copy' : 'copies'} online. Yours is offline.`:'No copies online.';
      draw();
    };
    $('[data-add]').onclick=()=>{readers=Math.min(96,readers+1);update();};
    $('[data-remove]').onclick=()=>{readers=Math.max(0,readers-1);update();};
    $('[data-offline]').onclick=()=>{online=!online;update();};update();
  }
  size();frame=requestAnimationFrame(tick);root.dataset.ready = 'true';
})();
