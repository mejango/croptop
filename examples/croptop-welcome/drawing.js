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
