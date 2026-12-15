export default function(el){
 // After the scissors logo: one flat black silhouette on white. Even rings, tapering arms, no outlines, shading or texture.
const CT={paper:'#ffffff',ink:'#0a0a0a'};

function drawCroptopArt(ctx, options) {
 const {kind,width,height,phase=0,density=12,peers=4,online=true,yaw=0,pitch=0,face=null}=options;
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
  const count=peers+1,spread=Math.min(1,Math.max(0,(count-9)/8));
  const turn=yaw+phase*.09,tilt=pitch-.12,cyaw=Math.cos(turn),syaw=Math.sin(turn),cp=Math.cos(tilt),sp=Math.sin(tilt);
  const project=({x,y,z})=>{const rx=x*cyaw+z*syaw,rz=-x*syaw+z*cyaw,ry=y*cp-rz*sp,depth=y*sp+rz*cp,f=260/(260-depth);return {x:100+rx*f,y:96+ry*f,z:depth,f}};
  const nodes=Array.from({length:count},(_,id)=>{const a=id/count*Math.PI*2-Math.PI/2,sy=1-2*(id+.5)/count,sr=Math.sqrt(1-sy*sy),sa=id*Math.PI*(3-Math.sqrt(5));const world={x:(Math.cos(a)*(1-spread)+Math.cos(sa)*sr*spread)*68,y:(Math.sin(a)*(1-spread)+sy*spread)*68,z:Math.sin(sa)*sr*spread*68};return {id,world,...project(world)}});
  const live=online?nodes:nodes.slice(1),edges=new Map();
  const connect=(a,b)=>{if(a.id===b.id)return;const key=Math.min(a.id,b.id)+':'+Math.max(a.id,b.id);edges.set(key,[a,b])};
  live.forEach((node,i)=>{if(live.length<2)return;connect(node,live[(i+1)%live.length]);const nearby=live.filter(n=>n!==node).sort((a,b)=>{const d=n=>(n.world.x-node.world.x)**2+(n.world.y-node.world.y)**2+(n.world.z-node.world.z)**2;return d(a)-d(b)});nearby.slice(0,2).forEach(n=>connect(node,n));});
  [...edges.values()].sort((a,b)=>(a[0].z+a[1].z)-(b[0].z+b[1].z)).forEach(([a,b])=>{
   bar(a.x,a.y,b.x,b.y,count>20?.9:2.6);
   const t=(phase*.16+(a.id+b.id)*.17)%1;const packet=project({x:a.world.x+(b.world.x-a.world.x)*t,y:a.world.y+(b.world.y-a.world.y)*t,z:a.world.z+(b.world.z-a.world.z)*t});oval(packet.x,packet.y,count>20?1.6:4.4,count>20?1.6:4.4);
  });
  const size=Math.max(.3,1-Math.max(0,count-8)*.017);
  nodes.sort((a,b)=>a.z-b.z).forEach(({id,x,y,z,f})=>{
   ctx.save();ctx.translate(x,y);ctx.scale(size*f,size*f);
   oval(0,0,13.5,13);if(id===0)oval(.6,-.4,8.2,7.6,white);if(id===0&&!online)bar(-13,13,13,-13,3);
   if(id===0){ctx.fillStyle=ink;ctx.font='700 10px sans-serif';ctx.textAlign='center';ctx.fillText('you',0,26)}ctx.restore();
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


 function mountCroptopRhythm(host, compact=false) {
 if(host.dataset.rhythmReady)return;host.dataset.rhythmReady='true';
 if(!document.getElementById('ct-rhythm-style')){
  const style=document.createElement('style');style.id='ct-rhythm-style';style.textContent=`
  .ct-rhythm{color:${CT.ink};font-family:var(--font-family,system-ui);width:100%;box-sizing:border-box}.ct-rhythm *{box-sizing:border-box}.ct-rhythm-grid{display:grid;grid-template-columns:86px repeat(8,minmax(0,1fr));gap:8px;align-items:center}.ct-rhythm-track{font:inherit;font-size:12px;width:100%;min-width:0;padding:8px 2px;border:1px solid #0a0a0a88;border-radius:3px;background:#ffffff;color:${CT.ink};cursor:pointer}.ct-rhythm button.ct-rhythm-step{appearance:none;min-width:0!important;min-height:0!important;width:100%!important;aspect-ratio:1;max-height:66px;padding:0!important;border:1.5px solid ${CT.ink}!important;border-radius:4px!important;background:#ffffff!important;color:#0a0a0aaa!important;cursor:pointer;display:grid;place-items:center}.ct-rhythm button.ct-rhythm-step[aria-pressed=true]{background:${CT.ink}!important;color:${CT.paper}!important}.ct-rhythm-step::after{content:'';width:28%;height:28%;border:2px solid currentColor;border-radius:50%}.ct-rhythm-step[data-track='1']::after{width:26%;height:26%;border-radius:0;transform:rotate(45deg)}.ct-rhythm-step[data-track='2']::after{width:26%;height:34%;border-radius:50% 50% 2px 2px}.ct-rhythm button.ct-rhythm-step[data-current=true]{outline:3px solid ${CT.ink};outline-offset:2px}.ct-rhythm-controls{display:flex;gap:12px;align-items:center;flex-wrap:wrap;margin-top:24px}.ct-rhythm .ct-rhythm-controls button{min-width:0!important;min-height:38px!important;width:auto!important;height:auto!important;padding:10px 16px!important;border:1px solid #0a0a0a88!important;border-radius:3px!important;background:transparent!important;color:${CT.ink}!important;font:500 13px/1.2 var(--font-family,system-ui)!important;cursor:pointer}.ct-rhythm .ct-rhythm-controls button[data-transport]{background:${CT.ink}!important;color:${CT.paper}!important;border-color:${CT.ink}!important;min-width:76px!important}.ct-rhythm-tempo{display:flex!important;align-items:center;gap:8px!important;font-size:12px!important;flex:1!important;min-width:140px!important;margin-left:auto}.ct-rhythm-tempo input{width:100%!important;max-width:120px;min-width:60px;accent-color:${CT.ink};min-height:28px}.ct-rhythm-tempo output{min-width:54px;font-variant-numeric:tabular-nums}.ct-rhythm-compact .ct-rhythm-tempo{flex:1!important;min-width:100px!important;gap:4px!important;margin:0}.ct-rhythm-compact .ct-rhythm-tempo input{min-width:30px!important}.ct-rhythm-compact .ct-rhythm-controls{gap:8px}.ct-rhythm-compact .ct-rhythm-swing{display:none!important}.ct-rhythm-status{font-size:12px;min-height:18px;margin-top:12px;opacity:.7}.ct-rhythm-status:empty{display:none}.ct-rhythm :focus-visible{outline:2px solid ${CT.ink}!important;outline-offset:3px}.ct-rhythm-compact .ct-rhythm-grid{gap:5px;grid-template-columns:repeat(8,minmax(0,1fr))}.ct-rhythm-compact .ct-rhythm-track{display:none}.ct-rhythm-compact button.ct-rhythm-step{border-width:1.5px!important;max-height:38px}.ct-rhythm-compact .ct-rhythm-controls{margin-top:16px;justify-content:center}.ct-rhythm-compact [data-clear],.ct-rhythm-compact [data-shuffle]{display:none!important}.ct-rhythm-compact .ct-rhythm-status{text-align:center}@media(max-width:600px){.ct-rhythm-grid{gap:5px;grid-template-columns:68px repeat(8,minmax(0,1fr))}.ct-rhythm-track{font-size:10px}.ct-rhythm-controls{gap:8px}.ct-rhythm .ct-rhythm-controls button{padding:9px 12px!important}.ct-rhythm:not(.ct-rhythm-compact) .ct-rhythm-tempo{margin-left:0;flex-basis:100%!important}.ct-rhythm-step::after{border-width:1.5px}}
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


 const cfg={"key": "documents", "label": "Documents", "order": 3},small=el.clientHeight<140;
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
 .ct-preview .ct-preview-document span{font:clamp(10px,min(4.2cqw,5.2cqh),14px)/1.45 var(--font-family,system-ui)}.ct-preview .ct-preview-document b{display:block;font-size:clamp(9px,min(3.2cqw,4cqh),11px);margin:clamp(5px,3cqh,14px) 0 3px;text-transform:uppercase;letter-spacing:.14em;color:#5c5c59}.ct-preview .ct-preview-essay span{font-size:clamp(11px,min(4.5cqw,5.6cqh),15px);line-height:1.45}.ct-preview .ct-preview-essay-note{margin-top:clamp(5px,3cqh,12px)}.ct-preview .ct-preview-instrument{position:absolute;left:24px;right:24px;top:clamp(40px,13cqh,52px);bottom:clamp(52px,17cqh,64px);display:flex;align-items:center;justify-content:center}.ct-preview .ct-preview-instrument>div{width:100%;max-width:min(339px,calc((100cqh - clamp(92px,30cqh,116px) - 62px) * 8 / 3 + 35px))}.ct-preview .ct-rhythm-compact button.ct-rhythm-step{height:auto!important;max-height:none}.ct-preview .ct-rhythm-compact .ct-rhythm-controls{margin-top:12px}@container(max-height:230px){.ct-preview .ct-rhythm-compact .ct-rhythm-tempo{display:none!important}}
 .ct-preview .ct-preview-video{position:absolute;left:8%;top:8%;width:84%;height:66%;object-fit:contain;background:${CT.ink};border:0;border-radius:4px}
 `;box.appendChild(style);
 const canvas=document.createElement('canvas');canvas.setAttribute('aria-hidden','true');canvas.style.cssText='position:absolute;inset:0;width:100%;height:100%';box.appendChild(canvas);

 const footer=document.createElement('div');footer.className='ct-preview-footer';const label=document.createElement('span');label.className='ct-preview-label';label.textContent=cfg.label;footer.appendChild(label);box.appendChild(footer);
 if(small){footer.style.cssText='left:10px;right:10px;bottom:5px;min-height:18px';label.style.fontSize='12px'}el.appendChild(box);
 const ctx=canvas.getContext('2d');if(!ctx)return;
 const reduced=matchMedia('(prefers-reduced-motion: reduce)').matches;
 let w=0,h=0,phase=.4,last=0,visible=true,running=!reduced,density=12,peers=4,media;
 const draw=()=>{
  if(!w||!h)return;ctx.clearRect(0,0,w,h);
  const area=h-(small?22:60),[cut,grow,shift]=places[cfg.key]||[0,.95,0],size=Math.min(w*.95,area*grow*200/(200-cut)),x=(w-size)/2+shift/200*size,y=cut?-cut/200*size:(area-size)/2+3;
  if(cfg.key==='writing'&&!small){const m=w>h*1.15?h*.74:w*.48;ctx.save();ctx.translate(w-m*.93,-m*.13);drawCroptopArt(ctx,{kind:'moon',width:m,height:m});ctx.restore();}
  if(cfg.key==='studio'||(['writing','essays','documents'].includes(cfg.key)&&!small))return;
  ctx.save();ctx.translate(x,y);drawCroptopArt(ctx,{kind:cfg.key==='bots'?'art':cfg.key==='art'?'site':cfg.key,width:size,height:size,phase,density,peers,face:cfg.key==='bots'?(density-8+Math.floor(phase*2))%7:null});ctx.restore();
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
 if(cfg.key==='studio'){const instrument=document.createElement('div');instrument.className='ct-preview-instrument';const inner=document.createElement('div');instrument.appendChild(inner);box.appendChild(instrument);mountCroptopRhythm(inner,true);if(small)instrument.style.display='none';}
 if(!small){
  footer.appendChild(choices);
  if(cfg.key==='bots'){
   const slider=document.createElement('input');slider.type='range';slider.min=8;slider.max=18;slider.step=1;slider.value=density;slider.setAttribute('aria-label','Petals');slider.oninput=()=>{density=+slider.value;draw()};choices.appendChild(slider);
   const pause=button(running?'Pause animation':'Play animation',running?'pause':'play',()=>{running=!running;setIcon(pause,running?'pause':'play');pause.title=running?'Pause animation':'Play animation';pause.setAttribute('aria-label',pause.title)});
  }else if(cfg.key==='network'){
   const update=()=>{minus.disabled=peers<=2;plus.disabled=peers>=96;canvas.setAttribute('aria-label',`Illustration: ${peers} peers keeping copies`);draw()};const minus=button('Remove peer','−',()=>{peers=Math.max(2,peers-1);update()});const plus=button('Add peer','+',()=>{peers=Math.min(96,peers+1);update()});update();
  }else if(cfg.key==='essays'){
   const text=document.createElement('div');text.className='ct-preview-writing ct-preview-essay';text.innerHTML='<strong>Croptop TLDR</strong><span>Self-serve websites with content feeds and revenue streams baked in.</span><span class="ct-preview-essay-note">You’re looking at it now. This site is a Croptop site.</span>';box.appendChild(text);
  }else if(cfg.key==='documents'){
   const text=document.createElement('div');text.className='ct-preview-writing ct-preview-document';text.innerHTML='<strong>How Croptop works</strong><span><b>Architecture</b>Local files. A publishing key. A network of copies.<b>Technical guide</b>From your first post to the peers that keep it.</span>';box.appendChild(text);
  }else if(cfg.key==='writing'){
   const text=document.createElement('div');text.className='ct-preview-writing';text.innerHTML='<strong>First cut</strong><span>Someone snips<br>the top off the night.<br><br>The morning<br>falls out.</span>';box.appendChild(text);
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
