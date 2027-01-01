// Instrument selection uses the channel first, then the equipment and unit.
function instrumentKind(s,m){
 const k=s.key.toLowerCase(),u=s.unit||'',device=(m.title+' '+s.path).toLowerCase()
 if(/runhours|operatinghours|hourmeter/.test(k)||u==='h')return 'hours'
 if(/state|status|running|enabled|healthy|^on$/.test(k)||['boolean','string'].includes(s.kind)){
  if(/насос|pump|\/p-\d/.test(device))return 'pump'
  if(/клапан|задвиж|valve/.test(device))return 'valve'
  if(/мотор|двигател|motor/.test(device))return 'motor'
  return 'state'
 }
 if(/pressure/.test(k)||/^(kPa|MPa|bar|бар)$/.test(u))return 'pressure'
 if(/temperature/.test(k)||u==='°C')return 'temp'
 if(/vibr/.test(k)||u==='mm/s')return 'vibration'
 if(/flow/.test(k)||/^(t\/h|m[³3]\/h|л\/с|L\/h)$/.test(u))return 'flow'
 if(/level|tankvolume/.test(k))return 'level'
 if(/position|opening/.test(k))return 'position'
 if(/speed|rpm|frequency/.test(k)||/^(rpm|об\/мин|Hz)$/.test(u))return 'speed'
 if(/power|voltage|current/.test(k)||/^(V|A|кВт|kW)$/.test(u))return 'electric'
 if(/latency|time$/.test(k)||u==='ms')return 'delay'
 if(u==='%')return 'percent'
 return 'trace'
}
// The blue marker is the reference, the light pointer is the sample.
// The arc is a relative comparison, not an equipment safety limit.
function pressureSVG(id){
 const point=(r,a)=>[130+r*Math.cos(a*Math.PI/180),126+r*Math.sin(a*Math.PI/180)].join(' ')
 const arc=(r,a,b,color,width)=>'<path d="M'+point(r,a)+' A'+r+' '+r+' 0 '+(b-a>180?1:0)+' 1 '+point(r,b)+'" fill="none" stroke="'+color+'" stroke-width="'+width+'"/>'
 return `<svg class="instrument pressure" viewBox="0 0 260 198" aria-hidden="true">
 <defs>
 <linearGradient id="blue${id}"><stop stop-color="#1c2c48"/><stop offset="1" stop-color="#3177fc"/></linearGradient>
 <linearGradient id="fade${id}" x1="50%" x2="50%" y1="0%" y2="100%"><stop stop-color="#d7dce7" stop-opacity="0"/><stop offset="1" stop-color="#d7dce7" stop-opacity=".24"/></linearGradient>
 <linearGradient id="hand${id}"><stop stop-color="#c6cad4" stop-opacity="0"/><stop offset="1" stop-color="#edf0f8"/></linearGradient>
 <linearGradient id="face${id}" x1="50%" x2="50%" y1="0%" y2="100%"><stop stop-color="#13171f"/><stop offset="1" stop-color="#191e27"/></linearGradient>
 </defs>
 <path d="M35 181 A110 110 0 1 1 225 181Z" fill="url(#face${id})"/>
 ${arc(119,150,328,'#542625',7.5)}${arc(119,330,359,'#49321f',7.5)}${arc(119,361,390,'#009556',7.5)}
 <g class="hand"><path d="M130 126L226 72A110 110 0 0 1 240 126Z" fill="url(#fade${id})"/>
 <path d="M130 126L238 124.6 240 127 130 126.6Z" fill="url(#hand${id})"/></g>
 ${arc(110,150,360,'url(#blue'+id+')',1.9)}
 <path d="M232 121Q233 119 235 121L240 126 235 131Q232 133 232 130Z" fill="#4783f1"/>
 <text class="ref" x="130" y="98"/><text class="reading" x="130" y="130"/><text class="delta" x="130" y="157"/><text class="dialUnit" x="130" y="182"/>
 </svg>`
}
function instrumentSVG(kind,id){
 if(kind==='pressure')return pressureSVG(id)
 if(!['speed','trace','vibration'].includes(kind))return equipmentSVG(kind,id)
 const metal='url(#steel'+id+')',dark='#0e141f',blue='#408aff'
 const lines=(count,fn)=>Array.from({length:count},(_,j)=>fn(j)).join('')
 const line=(x,y,x2,y2,c='#737e91',w=1)=>'<path d="M'+x+' '+y+'L'+x2+' '+y2+'" stroke="'+c+'" stroke-width="'+w+'"/>'
 const face='<rect x="11" y="15" width="118" height="57" rx="5" fill="'+dark+'" stroke="#485367"/>'
 const grid=lines(5,j=>line(12,22+j*11,128,22+j*11,'#263142'))+lines(9,j=>line(18+j*13,16,18+j*13,71,'#232e41'))
 let body=''
 if(kind==='speed'){
 body='<circle cx="70" cy="44" r="40" fill="'+metal+'" stroke="#8591a6"/><circle cx="70" cy="44" r="36.7" fill="'+dark+'"/><path d="M46 64A31 31 0 1 1 94 64" stroke="#39465d" fill="none" stroke-width="3"/><path d="M53 18A31 31 0 0 1 87 18" stroke="'+blue+'" fill="none" stroke-width="3"/>'+
 lines(27,j=>'<path d="M70 12v'+(j%2?4:7)+'" stroke="'+(j===13?blue:'#c4ccda')+'" transform="rotate('+(-130+10*j)+' 70 44)"/>')+
 '<text class="dialUnit" x="70" y="61"/><path class="needle" d="M68 51L70 14 72 51Z" fill="#fbba50"/><circle cx="70" cy="44" r="4" fill="'+metal+'" stroke="#dbe5f5"/><text class="low" x="48" y="69"/><text class="high" x="92" y="69"/>'
 }else{
 body=face+grid+'<path d="M12 44H128" stroke="#527193" stroke-dasharray="3 3"/><path class="trace" fill="none" stroke="'+(kind==='vibration'?'#59baff':'#84aaff')+'" stroke-linejoin="round" stroke-width="1.8"/><circle class="tip" r="2.6" fill="white"/>'
 }
 return '<svg class="instrument" viewBox="0 0 140 87" aria-hidden="true"><defs><linearGradient id="steel'+id+'" x1="0" x2="0" y1="0" y2="1">'+['#7c899c','#333f50','#202a3b','#121823','#4f5c71'].map((c,i)=>'<stop offset="'+i/4+'" stop-color="'+c+'"/>').join('')+'</linearGradient></defs>'+body+'</svg>'
}
function updateInstrument(tile,value,t){
 const {b,i,s,kind}=tile,el=q=>b.querySelector('.'+q)
 const nominal=num(s.base)?s.base:0,valid=num(value)
 const state=['pump','motor','valve','state'].includes(kind)
 const isPercent=s.unit==='%'
 const lo=isPercent?0:Math.min(0,Math.floor(Math.min(value,nominal)*1.2))
 const hi=isPercent?100:Math.max(1,Math.ceil(Math.max(value*1.15,nominal*2)))
 const f=valid?Math.min(1,Math.max(0,(value-lo)/(hi-lo))):0
 const label=(q,x)=>{if(el(q))el(q).textContent=x}
 const attr=(q,k,x)=>el(q).setAttribute(k,x)
 b.querySelector('svg').style.display=state||valid?'block':'none'
 el('symbol').hidden=state||valid
 if(!state&&!valid){el('symbol').textContent=short(value);return}
 const readout=el('readback')
 if(readout){
 const difference=value-nominal
 const reference=!state&&num(s.base)
 label('actual',short(value));label('measure',s.unit||'')
 label('referenceValue',reference?'Ном. '+short(nominal):'')
 label('difference',reference?(difference>0?'+':'')+short(difference):'')
 b.style.setProperty('--accent',Math.abs(difference)>.1*Math.abs(nominal)?'#ffb653':'#15c590')
 b.title=titleOf(s)+' · '+short(value)+' '+s.unit+(reference?' · Номинал '+short(nominal):'')
 b.setAttribute('aria-label',b.title)
 }
 if(state){
 const on=/^(running|true|on|open|1|good|active|работает)$/i.test(String(value))
 const off=/^(off|false|closed|0|stopped)$/i.test(String(value))
 b.dataset.state=on?'on':off?'off':'other'
 b.style.setProperty('--light',on?'#11c893':off?'#8b9bb0':'#ffb348')
 if(el('rotor'))attr('rotor','transform','rotate('+(on?t*50:0)+' 80 48)')
 if(el('gate'))attr('gate','transform','rotate('+(on?0:90)+' 80 59)')
 b.querySelector('.pair b').className=on?'good':off?'':'amber'
 return
 }
 label('low',short(lo));label('high',short(hi));label('dialUnit',s.unit)
 if(kind==='pressure'){
 const delta=value-nominal
 const scale=Math.max(Math.abs(nominal),1)
 const angle=Math.max(-210,Math.min(30,210*delta/scale))
 attr('hand','transform','rotate('+angle+' 130 126)')
 const fmt=x=>Math.abs(x)>=10000?x.toFixed(1):x.toFixed(3)
 label('ref',fmt(nominal));label('reading',fmt(value));label('delta',fmt(delta))
 el('delta').style.fill=delta>=0?'#00aa65':delta<-.15*scale?'#ee6765':'#efa749'
 b.title=titleOf(s)+' · '+fmt(value)+' '+s.unit+' · Номинал '+fmt(nominal)+' · Отклонение '+fmt(delta)
 b.setAttribute('aria-label',b.title)
 return
 }else if(kind==='hours'){
 const digits=Math.round(Math.abs(value)*10).toString().padStart(7,'0')
 b.querySelectorAll('.digit').forEach((d,j)=>d.textContent=digits.length>7?'–':digits[j])
 }else if(kind==='speed'){
 attr('needle','transform','rotate('+(260*f-130)+' 70 44)')
 }else if(kind==='temp'){
 const y=66-54*f;attr('mercury','y',y);attr('mercury','height',76-y);attr('pointer','transform','translate(0 '+y+')')
 }else if(kind==='level'){
 const y=82-69*f
 const wave='M35 '+y+'q14 -3 28 0t28 0'
 attr('fill','d',wave+'V83H35Z');attr('rim','d',wave)
 attr('pointer','transform','translate(0 '+y+')')
 }else if(kind==='position'){
 attr('gate','transform','rotate('+(90-90*f)+' 80 59)')
 }else if(kind==='flow'){
 const dt=Math.max(0,Math.min(.5,t-(tile.at??t)));tile.at=t
 tile.angle=((tile.angle||0)+dt*value/Math.max(.01,Math.abs(nominal)||hi)*100)%360
 attr('rotor','transform','rotate('+tile.angle+' 80 48)');attr('stream','stroke-dashoffset',-tile.angle/5)
 }else if(kind==='trace'||kind==='vibration'){
 const vs=(tile.series||series.slice(-48).map(p=>p.v[i])).filter(num);if(!vs.length)vs.push(value)
 const min=Math.min(...vs),range=Math.max(...vs)-min
 const y=x=>range?65-43*(x-min)/range:44
 attr('trace','d',vs.map((x,j)=>(j?'L':'M')+(vs.length===1?125:15+110*j/(vs.length-1))+' '+y(x)).join(''))
 attr('tip','cx',125);attr('tip','cy',y(value))
 }else{
 attr('reference','transform','translate('+(11+137*(nominal-lo)/(hi-lo))+' 0)')
 b.querySelectorAll('.cell').forEach((c,j)=>c.setAttribute('fill',j<Math.round(23*f)?(j>=20?'#f5aa40':j>=15?'#13ba98':'#408cff'):'#2b3545'))
 }
 b.title=titleOf(s)+' · '+short(value)+' '+s.unit
}


// Equipment faces use a common scale, outline and light source.
function equipmentSVG(kind,id){
 const key='equipment'+id
 const metal='url(#'+key+'m)',liquid='url(#'+key+'l)',glow='url(#'+key+'g)'
 const repeat=(n,fn)=>Array.from({length:n},(_,i)=>fn(i)).join('')
 const defs=`<defs>
 <linearGradient id="${key}m" x2="0" y2="1"><stop stop-color="#51647d"/><stop offset=".16" stop-color="#33455e"/><stop offset=".56" stop-color="#1e2a3f"/><stop offset="1" stop-color="#111928"/></linearGradient>
 <linearGradient id="${key}l" x2="0" y2="1"><stop stop-color="#419aff"/><stop offset="1" stop-color="#15449b"/></linearGradient>
 <radialGradient id="${key}g"><stop stop-color="#2367dc" stop-opacity=".28"/><stop offset="1" stop-color="#2367dc" stop-opacity="0"/></radialGradient>
 </defs>`
 const pipe=(x,y,w)=>`<rect x="${x}" y="${y-9}" width="${w}" height="18" fill="${metal}" stroke="#556984"/><path d="M${x} ${y-5}h${w}" stroke="#8caccb" opacity=".35"/>`
 const flange=(x,y)=>`<rect x="${x-3}" y="${y-14}" width="6" height="28" rx="1" fill="${metal}" stroke="#7890aa"/>`
 const hub=(r)=>`<circle cx="80" cy="48" r="${r}" fill="${metal}" stroke="#758da9"/><circle cx="80" cy="48" r="${r-5}" fill="#101925" stroke="#435b79"/>`
 const wheel=`<g class="rotor">${repeat(6,i=>`<path transform="rotate(${60*i} 80 48)" d="M80 44 Q70 34 78 26 Q88 29 83 43Z" fill="currentColor"/>`)}</g><circle cx="80" cy="48" r="5.4" fill="#152439" stroke="#bed8fa" stroke-width="1.6"/>`
 const flow=(x,y,w)=>`<path class="stream" d="M${x} ${y}h${w}" stroke="#61beff" stroke-width="2.3" stroke-dasharray="8 5"/>`
 const casing=`<path d="M47 82h66M55 82l9-15h32l9 15" fill="${metal}" stroke="#7991ac" stroke-width="2"/>`
 const ticks=(x,y,h)=>repeat(11,i=>`<path d="M${x} ${y+h*i/10}h${i%5?5:11}" stroke="${i%5?'#52647f':'#a5b8d4'}" stroke-width="1.25"/>`)
 let face=''
 if(kind==='flow'){
 face=pipe(5,48,150)+flow(6,48,148)+flange(24,48)+flange(136,48)+hub(33)+wheel+
 '<path d="M109 14Q83 -3 54 13M53 82Q81 99 109 82" fill="none" stroke="#355c94" stroke-width="1.5"/><path d="M116 43l6 5-6 5" fill="none" stroke="#d4e6ff" stroke-width="2"/>'
 }else if(kind==='pump'){
 face=casing+pipe(5,48,66)+flange(24,48)+pipe(78,24,77)+flange(136,24)+hub(32)+wheel+
 '<path d="M111 24h13m-5-5 5 5-5 5" fill="none" stroke="currentColor" stroke-width="2"/>'
 }else if(kind==='motor'){
 face=casing+pipe(111,48,33)+`<rect x="33" y="21" width="88" height="54" rx="10" fill="${metal}" stroke="#6681a2"/>`+
 repeat(5,i=>`<path d="M83 ${32+i*8}h31" stroke="#728eac" stroke-width="2"/>`)+
 '<circle cx="59" cy="48" r="22" fill="#111a28" stroke="currentColor" stroke-width="2"/><text x="59" y="56" style="font-size:22px;fill:currentColor">M</text>'
 }else if(kind==='valve'||kind==='position'){
 face=pipe(5,59,150)+flange(30,59)+flange(130,59)+
 `<path d="M80 59V26" stroke="#829cbf" stroke-width="4"/><path d="M44 36L116 82V36L44 82Z" fill="${metal}" stroke="#8ea6c9" stroke-width="2"/><rect x="59" y="11" width="42" height="17" rx="4" fill="${metal}" stroke="#7796bd"/><path d="M65 19h30" stroke="currentColor" stroke-width="3"/><circle cx="80" cy="59" r="11" fill="#101927" stroke="#7091ba"/><path class="gate" d="M72 59h16" stroke="currentColor" stroke-width="4" stroke-linecap="round"/>`
 }else if(kind==='state'){
 face=`<circle cx="80" cy="48" r="36" fill="#121a27" stroke="#35455c" stroke-width="2"/><circle cx="80" cy="48" r="31" fill="none" stroke="currentColor" stroke-dasharray="2 4" stroke-width="3"/><path d="M80 25v21m-12-14a20 20 0 1 0 24 0" fill="none" stroke="currentColor" stroke-width="4.5" stroke-linecap="round"/>`
 }else if(kind==='hours'){
 face=`<circle cx="80" cy="24" r="18" fill="#111926" stroke="#478bff" stroke-width="2"/>`+repeat(12,i=>`<path transform="rotate(${i*30} 80 24)" d="M80 9v3" stroke="#8aa2c4"/>`)+
 `<path d="M80 13v11l8 4" stroke="#dce7ff" stroke-width="2" fill="none" stroke-linecap="round"/><rect x="4" y="47" width="152" height="42" rx="6" fill="#0e131e" stroke="#405470" stroke-width="1.4"/>`+
 repeat(7,j=>`<rect x="${9+20.5*j}" y="51" width="18" height="34" rx="2.5" fill="${j===6?'#1d50a4':metal}"/><text class="digit" x="${18+20.5*j}" y="76"/>`)+
 '<circle cx="130.5" cy="81" r="1.8" fill="white"/>'
 }else if(kind==='temp'){
 face=`<path d="M50 64V14a9 9 0 0 1 18 0v50a15 15 0 1 1-18 0Z" fill="#0e1623" stroke="#8199ba" stroke-width="2"/>
 <rect x="55" y="12" width="8" height="64" rx="4" fill="#2a354a"/><rect class="mercury" x="55" width="8" rx="4" fill="#ffab45"/><circle cx="59" cy="76" r="10" fill="#ffab45"/><path d="M53 77q0-6 6-7" stroke="#ffe7c5" stroke-width="2" fill="none"/>
 ${ticks(77,12,54)}<text class="high" x="111" y="16"/><text class="low" x="111" y="70"/><text x="111" y="45" style="fill:#b6c8df;font-size:16px">°C</text>
 <path class="pointer" d="M46 0l-9 -5v10Z" fill="#448dff"/>`
 }else if(kind==='level'){
 face=`<rect x="31" y="9" width="64" height="77" rx="12" fill="#101926" stroke="#7893b4" stroke-width="2"/><clipPath id="${key}c"><rect x="35" y="13" width="56" height="69" rx="9"/></clipPath><g clip-path="url(#${key}c)"><path class="fill" fill="${liquid}"/><path class="rim" fill="none" stroke="#82d5ff" stroke-width="2"/><path d="M42 12v74" stroke="#c4ecff" stroke-width="4" opacity=".14"/></g>
 ${ticks(102,13,69)}<text class="high" x="131" y="17"/><text class="low" x="131" y="86"/><path class="pointer" d="M27 0l-8-5v10Z" fill="#498bff"/>`
 }else{
 const symbol={electric:'M84 6L67 26H79L75 39L94 17H82Z',percent:'M71 34L89 10M71 12a4 4 0 1 0 1 0M89 26a4 4 0 1 0 1 0',delay:'M80 10a14 14 0 1 0 1 0M80 14v11l7 3M76 5h8'}[kind]
 face=`<path d="${symbol}" stroke="#579aff" fill="${kind==='electric'?'#347cff':'none'}" stroke-width="2.2" stroke-linecap="round"/><rect x="6" y="45" width="148" height="24" rx="5" fill="#0d1522" stroke="#405574"/>`+
 repeat(23,j=>`<rect class="cell" x="${11+6.05*j}" y="49" width="4" height="16" rx="1"/>`)+
 '<text class="low" x="21" y="84"/><text class="high" x="138" y="84"/><path class="reference" d="M0 44l-4-5h8Z" fill="#5495ff"/>'
 }
 return `<svg class="instrument equipment" viewBox="0 0 160 96" aria-hidden="true">${defs}<ellipse cx="80" cy="48" rx="78" ry="48" fill="${glow}"/>${face}</svg>`
}

