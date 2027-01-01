const display=v=>Array.isArray(v)?v.length+' точек':typeof v=='object'?'JSON':fmt(v)
const $=id=>document.getElementById(id), fmt=n=>n.toLocaleString('ru-RU',{maximumFractionDigits:4})
let models=[],picked=new Set(),current,idx=0,values=[],historyData=[],running=false,origin=performance.now(),error='',busy=false
$('branch').value='studio-'+crypto.randomUUID().slice(0,8)
const direct=()=>$('target').selectedIndex===3
const isPair=m=>/^HTS-001 · TE-10[12] · Определения каналов и наблюдений$/.test(m.title)
const topic=s=>root()+'/'+s.path
$('target').onchange=()=>{
 error=''
 if(!direct()&&$('filter').selectedIndex===3)$('filter').selectedIndex=0
 if(direct()){
 const pair=models.filter(isPair);picked=new Set(pair.map(m=>m.id));$('filter').selectedIndex=3;$('search').value='';select(pair[0])
 }
 brokerView();render();poll()
}
function stats(){
 $('branch').parentElement.hidden=direct()||custom();$('all').disabled=$('clear').disabled=direct();let n=new Set(models.filter(m=>picked.has(m.id)).flatMap(m=>m.signals.map(s=>s.path))).size,ms=+$('period').value
 $('channels').textContent=fmt(running?activeCount:n)
 $('total').textContent=picked.size+' / '+models.length+' · '+fmt(n)+' топиков'
 $('pickNote').textContent=direct()?'Режим HTS закреплён за двумя температурами. Для произвольного набора смените назначение в настройках.':(running?'Выбор для следующего запуска. Сейчас активны '+activeCount+' каналов. ':'')+'Отметьте модели флажками. Нажмите название для просмотра.'
 $('pickDone').textContent=direct()?'Готово':running?'Сохранить для следующего запуска':'Применить выбор'
 $('pickDone').disabled=!n
 if($('modelCount'))$('modelCount').textContent=picked.size+' / '+models.length
 $('hz').textContent=ms>=10?fmt(1000/ms)+' Гц':'от 10 мс'
 $('rate').textContent=ms>=10?fmt((running?activeCount:n)*1000/ms):'—'
 $('toggle').disabled=!connected||!running&&(auto.checked&&steps.some(v=>v.Seconds*1000<ms)||!n||ms<10||!$('period').validity.valid||!custom()&&!direct()&&!$('branch').validity.valid)
}
function filtered(){
 let q=$('search').value.toLowerCase().trim(),f=$('filter').selectedIndex
 return models.filter(m=>(!direct()||isPair(m))&&(!f||f==1&&m.linked||f==2&&!m.linked||f==3&&picked.has(m.id)||f==4&&m.source.startsWith("HTS")||f==5&&m.source==="LINK"||f==6&&m.title.startsWith("DEXPI")||f==7&&/^(20[01]|502|510|YARTSEVO|LESNOY|PIPING|История · Лесной|Источники · Ярцево)/.test(m.title))&&(!q||[m.title,m.id,...m.signals.flatMap(s=>[s.key,s.label,s.path])].join(' ').toLowerCase().includes(q)))
}
function render(){
 let l=$('list');l.replaceChildren()
 for(let m of filtered()){
 let row=document.createElement('div'),cb=document.createElement('input'),txt=document.createElement('span'),info=document.createElement('small')
 row.className='item'+(m==current?' chosen':'');cb.type='checkbox';cb.checked=picked.has(m.id);cb.disabled=direct();cb.ariaLabel=m.title
 txt.textContent=m.title;info.textContent=m.source+'  ·  '+m.signals.length+' кан.'
 txt.append(info);row.append(cb,txt);l.append(row)
 cb.onclick=e=>{e.stopPropagation();cb.checked?picked.add(m.id):picked.delete(m.id);stats();if($('filter').selectedIndex==3)render()}
 txt.tabIndex=0;txt.role='button';txt.onkeydown=e=>{if(e.key=='Enter')row.click()};row.onclick=()=>{select(m);$('catalog').close();save()}
 }
 if(!l.children.length)l.textContent='Нет подходящих моделей'
 stats()
}
function select(m){
 if(largeTile)$('largeMeter').close();dismissMenu();current=m;idx=0;historyData=[];values=[]
 $('title').textContent=m.title;$('source').textContent=m.source+' · '+m.revision+' · '+m.updated+(m.linked?'':' · расчётный')
 $('signal').replaceChildren();$('fields').replaceChildren()
 m.signals.forEach((s,i)=>{
 $('signal').add(new Option((m.signals.filter(q=>q.key==s.key).length>1?s.path.split('/').slice(-3).join('/') : titleOf(s))+(s.unit?' · '+s.unit:''),i))
 const btn=document.createElement('button');btn.className='param';btn.textContent=m.signals.filter(q=>q.key==s.key).length>1?s.path.split('/').at(-3)+' · '+s.key:s.key;btn.title=s.label;btn.append(document.createElement('b'));btn.onclick=()=>{$('signal').selectedIndex=i;$('signal').onchange()};$('fields').append(btn)
 });render();preview()
}
const num=x=>Number.isFinite(x),short=x=>num(x)?x.toLocaleString('ru-RU',{maximumFractionDigits:Math.abs(x)<10?3:2}):x==null?'—':typeof x==='object'?'JSON':String(x)
const titleOf=s=>s.label||s.key
let series=[],tiles=[],minis=[],view,previous=-1,hover=null
function inspect(i){$('signal').selectedIndex=i;$('signal').onchange();if(innerWidth<1031)window.scrollTo(0,0)}
function buildViews(m){
 view=m;previous=idx;tiles=[];minis=[];series=[];hover=null
 const grid=$('meters'),trends=$('trends')
 grid.replaceChildren();trends.replaceChildren()
 const order=m.signals.map((s,i)=>i).filter(i=>i!==idx)
 const visible=[idx,...order.filter(i=>bound(m,m.signals[i])),...order.filter(i=>!bound(m,m.signals[i]))].slice(0,7).sort((a,b)=>a-b)
 for(const i of visible){
 const s=m.signals[i],b=document.createElement('button')
 b.className='panel meter'+(i===idx?' selected':'');b.title=titleOf(s);b.onclick=()=>inspect(i)
 const record=bound(m,s),kind=record&&Object.hasOwn(kinds,record.kind)?record.kind:instrumentKind(s,m)
 face(b,s,kind,i,record?.label)
 b.setAttribute('aria-keyshortcuts','Shift+F10');grid.append(b);tiles.push({i,b,s,kind})
 }
 const add=document.createElement('button');add.className='panel meter catalogTile'
 add.innerHTML='<span class="cut">Модели УСЕПИ</span><div class="symbol"><svg viewBox="0 0 100 70" fill="none" stroke="#569afe" stroke-width="2"><path d="M10 42L50 24L90 42L50 62Z" fill="#192e51"/><path d="M10 30L50 12L90 30L50 50Z" fill="#20427a"/><path d="M10 19L50 2L90 19L50 37Z" fill="#2856a1"/><path d="M39 19h22M50 13v12" stroke="white" stroke-linecap="round"/></svg><span id="modelCount"></span></div><span class="selectAction">Выбрать ↗</span>';add.onclick=()=>openLibrary(idx,"add");grid.append(add)
 for(const i of order.filter(i=>!['string','boolean'].includes(m.signals[i].kind)).slice(0,4)){
 const b=document.createElement('button'),s=m.signals[i]
 b.className='panel trend';b.title=titleOf(s);b.onclick=()=>inspect(i)
 b.innerHTML='<div class="head"><span></span><b></b></div><canvas></canvas><div class="legend"><i></i>Номинал<i></i>Сигнал<span></span></div>'
 b.querySelector('span').textContent=titleOf(s);b.querySelector('.legend span').textContent=s.unit
 b.setAttribute('aria-keyshortcuts','Shift+F10');trends.append(b);minis.push({i,b,s})
 }
 trends.hidden=!minis.length
 document.querySelector('.hero').style.gridColumn=trends.hidden?'1/-1':''
 trends.dataset.count=minis.length
 
 grid.dataset.count=visible.length+1
 
}
function plot(c,i,bars=false){
 const w=c.clientWidth,h=c.clientHeight,d=devicePixelRatio
 if(!w||!h)return
 if(c.width!==Math.round(w*d)||c.height!==Math.round(h*d)){c.width=Math.round(w*d);c.height=Math.round(h*d)}
 const a=c.getContext('2d');a.setTransform(d,0,0,d,0,0);a.clearRect(0,0,w,h)
 a.font=(w>420?11:10)+'px Inter,Arial,sans-serif';a.fillStyle='#a3aabb'
 const base=current.signals[i].base,rows=series.filter(x=>num(x.v[i]))
 if(!rows.length||bars&&!num(base)){a.fillText('Нет числовых данных',10,h/2);return}
 const last=rows.at(-1).t,points=[]
 for(let j=0;j<=10;j++){
 const t=last-20+2*j
 const p=rows.find(x=>x.t>=t-.09)
 if(p&&Math.abs(p.t-t)<.4)points.push([j,p.v[i]-(bars?base:0)])
 }
 const vals=rows.map(x=>x.v[i]-(bars?base:0));if(num(base))vals.push(bars?0:base)
 let lo=Math.min(...vals),hi=Math.max(...vals),pad=(hi-lo)*.23||.1;lo-=pad;hi+=pad
 const left=Math.max(38,a.measureText(short(hi)).width+19,a.measureText(short(lo)).width+19),right=w-21,bottom=h-20
 const X=j=>left+(right-left)*j/10,Y=v=>8+(hi-v)*(bottom-8)/(hi-lo)
 a.strokeStyle='#2b313c';a.lineWidth=1;a.setLineDash([2,3]);a.textAlign='right'
 for(let k=0;k<=4;k++){
 const v=lo+(hi-lo)*k/4,y=Y(v)
 a.fillText(short(v),left-18,y+3);a.beginPath();a.moveTo(left,y);a.lineTo(right,y);a.stroke()
 }
 a.textAlign='center'
 for(let j=0;j<=10;j+=(w<370?2:1)){const x=X(j);a.fillText(j===10?'0 с':String(2*j-20),x,h-4);a.beginPath();a.moveTo(x,7);a.lineTo(x,bottom);a.stroke()}
 a.setLineDash([])
 const g=a.createLinearGradient(0,7,0,bottom);g.addColorStop(0,bars?'#d3d7dd':'#c6cad579');g.addColorStop(1,'#9198ab02')
 if(bars){
 for(const [j,v] of points){const x=X(j),y=Y(v),bw=(right-left)/17
 a.fillStyle=g;a.fillRect(x-bw/2,Y(0),bw,y-Y(0));a.fillStyle='#d8dce4';if(w>440||j%2===0)a.fillText(short(v),x,Math.min(bottom+2,Math.max(10,y+(v>=0?-4:11))))}
 return
 }
 if(num(base)){a.strokeStyle='#397fff';a.beginPath();a.moveTo(left,Y(base));a.lineTo(right,Y(base));a.stroke()}
 a.strokeStyle='#dadfe9';a.lineWidth=1.3;a.beginPath()
 const pos=x=>X(10+(x.t-last)/2)
 for(const r of rows)a.lineTo(pos(r),Y(r.v[i]))
 a.stroke();a.lineTo(right,bottom);a.lineTo(pos(rows[0]),bottom);a.closePath();a.fillStyle=g;a.fill()
 for(const [j,v] of points){
 if(j%2&&w<540)continue
 a.fillStyle='#e1e5ec';a.beginPath();a.arc(X(j),Y(v),2,0,7);a.fill()
 const label=short(v),x=Math.min(w-a.measureText(label).width/2,X(j))
 a.strokeStyle='#191d26';a.lineWidth=3;a.strokeText(label,x,Y(v)-5);a.fillText(label,x,Y(v)-5)
 }
 if(c.id==='chart'&&hover!==null){
 const p=rows.reduce((a,b)=>Math.abs(pos(a)-hover)<Math.abs(pos(b)-hover)?a:b),x=pos(p)
 a.strokeStyle='#6a849d';a.lineWidth=1;a.beginPath();a.moveTo(x,0);a.lineTo(x,bottom);a.stroke()
 const text=short(p.t-last)+' с · '+short(p.v[i]),tw=a.measureText(text).width+18,tx=Math.min(w-tw,Math.max(0,x-tw/2))
 a.fillStyle='#1b58bc';a.fillRect(tx,0,tw,20);a.fillStyle='white';a.fillText(text,tx+tw/2,14)
 }
}
$('chart').onpointermove=e=>{hover=e.offsetX;plot($('chart'),idx)}
$('chart').onpointerleave=()=>{hover=null}
function paint(m,t,data){
 if(view!==m||previous!==idx){const old=view===m?series:[];buildViews(m);series=old}
 if(!historyData.length||series.at(-1)?.t>t)series=[]
 if(!series.length&&window.studioPreview&&!running&&!auto.checked&&t>=20){
 for(let j=0;j<80;j++){const x=t-20+j/4;series.push({t:x,v:JSON.parse(studioPreview(m.id,manual,x)).map(p=>p[0].value)})}
 }
 const v=data.map(x=>x[0].value)
 if(series.at(-1)?.t!==t)series.push({t,v})
 series=series.filter(x=>x.t>=t-20)
 const s=m.signals[idx],n=v[idx],numeric=num(n)&&num(s.base)
 $('nominal').textContent=numeric?short(s.base):'—';$('value').textContent=short(n)
 $('delta').textContent=numeric?(n>s.base?'+':'')+short(n-s.base):'—'
 $('barUnit').textContent=titleOf(s)+' · '+s.unit
 $('modelCount').textContent=picked.size+' / '+models.length
 $('dest').textContent=$('target').selectedOptions[0].textContent
 const period=+$('period').value||100
 $('limit').textContent=period+' мс'
 $('needle').style.width=Math.min(100,parseFloat($('spread').textContent.replace(',','.'))*100/period||0)+'%'
 $('missed').className=+$('missed').textContent?'amber':'good'
 plot($('chart'),idx);plot($('bars'),idx,true)
 for(const {b,i} of minis){b.querySelector('b').textContent=short(v[i]);plot(b.querySelector('canvas'),i)}
 for(const tile of tiles){
 const {i,b,s}=tile
 const value=v[i],ratio=num(value)&&s.base?value/s.base:null,ns=b.querySelectorAll('b')
 ns[0].textContent=short(value);ns[0].className=ratio!==null&&Math.abs(ratio-1)>.1?'amber':'good';ns[1].textContent=num(value)?short(s.base):'—'
 updateInstrument(tile,value,t)
 }
 if(largeTile)refreshLarge(v[largeTile.i],t)
}
function openPanel(id){
 if(id==='editor'){if(!running)$('edit').click();return}
 $(id).showModal()
 if(id==='settings')brokerView()
 if(id==='catalog'){$('search').focus();$('list').querySelector('.chosen')?.scrollIntoView({block:'nearest'})}
}
for(const b of document.querySelectorAll('[data-open]'))b.onclick=()=>openPanel(b.dataset.open)


async function preview(){
 if(!current||busy||(!connected&&!window.studioPreview))return;busy=true
 const m=current,t=clock()/1000,mode=phase(t*1000)
 try{
 let data=window.studioPreview?JSON.parse(studioPreview(m.id,mode,t)):await (await fetch('/preview?id='+encodeURIComponent(m.id)+'&mode='+mode+'&t='+t)).json()
 if(current!==m)return;values=data
 let s=m.signals[idx],v=data[idx][0].value
 $('value').textContent=display(v);$('unit').textContent=s.unit;$('topic').textContent=topic(s)
 $('json').textContent=JSON.stringify(data[idx],null,2)
 data.forEach((packet,i)=>{$('fields').children[i].lastChild.textContent=display(packet[0].value)+' '+m.signals[i].unit;$('fields').children[i].classList.toggle('chosen',idx===i)})
 paint(m,t,data);historyData=[t];paintPins(m,t,data,mode)
 }catch(e){if(window.studioPreview)console.error(e); $('value').textContent='—' }finally{busy=false}
}

async function poll(){
 try{
 const wasConnected=connected;let {run:r,broker,defaultBroker}=await(await fetch('/status',{signal:AbortSignal.timeout(2200)})).json();connected=true
 engineBroker=defaultBroker||broker
 if(!custom()&&!direct())$('endpoint').textContent=engineBroker
 $('broker').textContent=(r&&r.state!='stopped'&&r.config.Live?broker:custom()&&$('host').value?brokerURL():engineBroker)+'  ·  MQTT 3.1.1'
 let on=!!r&&r.state!='stopped'
 if(on&&(!running||!wasConnected||pendingFor!==r.sessionID)){
 activeCount=r.channels;activeSet=r.config.IDs
 applyConfig(r.config);picked=new Set(pendingFor===r.sessionID||(!running&&pendingFor&&!r.config.Live&&picked.size)?[...picked]:r.config.IDs);pendingFor=r.sessionID;
 if(r.config.MQTT){if(brokerURL()!==r.config.MQTT.URL)for(const k of ['password','key','cert','ca'])$(k).value='';loadProfile(r.config.MQTT,r.config.Prefix)}
 else if(r.config.Live)$('connection').selectedIndex=0
 $('period').value=r.config.Period;$('target').selectedIndex=!r.config.MQTT&&r.config.Prefix=='USEPI'?3:r.config.Bundle?2:+r.config.Live;if(!direct()&&!r.config.MQTT)$('branch').value=r.config.Prefix.split('/').pop()
 }
 if(on&&(!running||!wasConnected)&&!saved?.id)select(models.find(m=>activeSet.includes(m.id)))
 if(on){engineTime=r.elapsedMs;anchor=performance.now();liveClock=r.state==='running'}

 $('observer').hidden=!$('target').selectedIndex
 $('subscription').textContent=direct()?'USEPI/HTS-001/TE-101/temperature и USEPI/HTS-001/TE-102/temperature':'Фильтр подписки   '+(on?r.config.Prefix:root())+'/#'
 const paths=(r?.recent||[]).sort()
 $('feedback').textContent=!on?'Передача остановлена':!r.config.Live?'Локальный расчёт':r.config.MQTT||r.channels>64||broker!='tcp://demo.blue-traktor.com:1883'?'Статистика отправителя · без обратной подписки':r.state=='connecting'?'Подключение':('Подписчик получил '+paths.length+' из '+r.channels+' топиков за '+Math.max(5,r.config.Period*.003)+' с')
 $('metrics').hidden=!r?.config.Live
 if(r?.config.Live){
 $('sockets').textContent=fmt(r.sockets||0)
 $('lateFrames').textContent=fmt(r.overruns)+' / '+fmt(r.ticks)
 $('startMax').textContent=fmt(r.lastStartUs/1000)+' мс'
 $('endMax').textContent=fmt(r.completionUs/1000)+' мс'
 }
 $('received').textContent=on?paths.join('\n'):''
 if(on!==running){if(!on){pendingFor=null;origin=performance.now();historyData=[]}running=on;for(let k of ['mode','period','target','branch'])$(k).disabled=on;brokerView();render()}
 $('toggle').textContent=on?'■　Остановить':'▶　Запустить';$('toggle').classList.toggle('stop',on)
 $('state').textContent='● '+(!on?'Остановлен':r.state=='running'&&r.ready<r.channels?'Восстановление MQTT '+r.ready+' / '+r.channels:r.state=='connecting'?'Подключение '+r.ready+' / '+r.channels:r.config.Live?'Публикация MQTT':'Локальный расчёт')
 $('state').classList.toggle('ok',on&&r.state=='running'&&r.ready===r.channels)
 $('sentTitle').textContent=r?.config.Live?'Отправлено · QoS '+(r.config.MQTT?.QoS||0):'Рассчитано'
 for(const [id,n] of Object.entries({sessionTicks:r?.ticks,frameMax:r?.ticks && r.completionUs!=null?r.completionUs/1000:null,sessionOverruns:r?.overruns,sessionUnknown:r?.config?.Live?r.unsent:null})){
   const el=$(id)
   el.textContent=n==null?'—':fmt(n)
   el.className=n==null?'':id==='sessionTicks'||id==='frameMax'?'blue':n?'amber':'good'
 }
 for(let k of ['sent','missed','spread'])$(k).textContent=r?fmt(r[k]):k==='spread'?'—':'0'
 $('warn').textContent=error||r?.error||(r?.unsent?'Переподключений MQTT '+r.reconnects+'. Сообщений с неизвестной доставкой '+r.unsent+'. Пропущено тактов '+r.missed+'. Повторной отправки нет.':'')||(r?.overruns?'Кадров с опозданием — '+fmt(r.overruns)+'. Максимальное время до завершения кадра — '+fmt(r.completionUs/1000)+' мс.':'')||(on&&r.missed?'Есть пропуски. Увеличьте период или уменьшите число каналов. Максимальное опоздание '+fmt(r.late)+' мс.':'')||(direct()?'Прямой эфир двух температур на демостенде. Перед запуском проверяем отсутствие других публикаций 8 секунд.':$('target').selectedIndex?($('target').selectedIndex===2?'До 32 параллельных соединений MQTT. В каждом пакеты идут последовательно.':'Отдельное соединение на каждый уникальный канал. Только синтетические данные.'):'')
 if(!on&&auto.checked&&steps.some(v=>v.Seconds*1000<+$('period').value))$('warn').textContent='Этап короче периода отправки. Увеличьте длительность этапа.'
 lock();stats()
 }catch{
 if(connected&&running){origin=performance.now()-engineTime;historyData=[]}connected=false;$('state').classList.remove('ok');$('state').textContent='● Автономно'
 $('broker').textContent='Предпросмотр на устройстве';$('observer').hidden=true
 $('warn').textContent=running?'Связь потеряна. Статус отправки неизвестен.':'Запустите локальный движок Signal Studio. Предпросмотр работает локально.'
 $('toggle').disabled=true;for(const k of ['sent','missed','spread'])$(k).textContent='—'
 }
}
$('toggle').onclick=async()=>{
 error=''
 const c={IDs:[...picked],Period:+$('period').value,Mode:manual,Cycle:auto.checked?steps:[],Bundle:$('target').selectedIndex==2,Live:!!$('target').selectedIndex,Prefix:root()}
 if(!running&&c.Live&&custom()){
 try{Object.assign(c,await brokerRequest())}catch(e){error=e.message;$('warn').textContent=error;openPanel('settings');$('probeResult').textContent=error;return}
 }
 if(!c.Live)c.Prefix='USEPI/SIM/'+$('branch').value
 if(!running&&c.Live&&!confirm('Публиковать в '+(direct()?'USEPI/HTS-001/TE-101 и TE-102':c.Prefix)+' на '+(c.MQTT?.URL||engineBroker)+' · QoS '+(c.MQTT?.QoS||0)+(c.MQTT?.Retain?' · Retain':'')+'? Каналов: '+$('channels').textContent+', сообщений/с: '+$('rate').textContent))return
 try{error='';let res=await fetch(running?'/stop':'/start',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(running?{}:c)})
 if(!res.ok)error=await res.text()
 else if(!running){origin=performance.now();historyData=[]}
 }catch{error='Проверьте состояние движка'}
 await poll()
}
$('copy').onclick=async()=>{await navigator.clipboard.writeText($('json').textContent);$('copy').textContent='Скопировано';setTimeout(()=>$('copy').textContent='Копировать',1500)}
$('download').onclick=()=>{
 if(!values.length)return;let a=document.createElement('a');a.href=URL.createObjectURL(new Blob([JSON.stringify(values.map((payload,i)=>({topic:topic(current.signals[i]),payload})),null,2)],{type:'application/json'}));a.download=current.id+'.json';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000)}
$('period').oninput=$('branch').oninput=stats;$('search').oninput=$('filter').onchange=render
$('all').onclick=()=>{filtered().forEach(m=>picked.add(m.id));render()}
$('pickDone').onclick=()=>{
 const chosen=models.find(m=>picked.has(m.id))
 if(chosen&&!picked.has(current.id))select(chosen)
 $('catalog').close();save()
}
$('clear').onclick=()=>{picked.clear();render()}
$('mode').onchange=()=>{manual=$('mode').value;resetTime();origin-=20000}
$('signal').onchange=()=>{idx=$('signal').selectedIndex;preview()}
const names={normal:'Штатный режим',load:'Рост нагрузки',drift:'Дрейф датчиков',eco:'Экономичный режим',pulse:'Пульсация',surge:'Скачок нагрузки',thermal:'Перегрев',unstable:'Нестабильная работа',vibration:'Повышенная вибрация'}
const notes=['Номинальная нагрузка с небольшими колебаниями','Плавное увеличение нагрузки','Постепенное смещение показаний','Пониженная рабочая нагрузка','Периодические колебания с циклом 8 с','Кратковременные пики каждые 12 с','Повышенная тепловая нагрузка','Колебания на нескольких частотах','Быстрые колебания сигнала']
const presets=['normal:10 load:15 surge:12 eco:10','normal:600 load:1800 eco:600 normal:300','normal:10 pulse:16 thermal:20 vibration:15 unstable:15 drift:30']
const recipe=i=>presets[i].split(' ').map(pair=>{const [Mode,s]=pair.split(':');return {Mode,Seconds:+s}})
const auto=$('auto'),options=el=>el.replaceChildren(...Object.entries(names).map(([id,title])=>new Option(title,id)))
options($('mode'))
let manual='normal',steps=recipe(0),draft,connected=false,anchor=0,engineTime=0,liveClock=false,saved,last=-1
function clock(){
 if(running&&connected){const ms=+$('period').value;return engineTime+(liveClock?Math.floor((performance.now()-anchor)/ms)*ms:0)}
 return Math.floor(performance.now()-origin)
}
function lock(){
 $('mode').disabled=running||auto.checked
 $('edit').disabled=auto.disabled=running
}
function phase(ms){
 if(!auto.checked){
 $('now').textContent=names[manual]
 $('hint').textContent=notes[Object.keys(names).indexOf(manual)]
 return manual
 }
 let pos=ms%steps.reduce((sum,x)=>sum+x.Seconds*1000,0),i=0
 while(i<steps.length-1&&pos>=steps[i].Seconds*1000)pos-=steps[i++].Seconds*1000
 const step=steps[i],item=$('track').children[i]
 if(i!==last){
 $('track').children[last]?.classList.remove('active')
 item.classList.add('active');last=i
 if(item.offsetLeft+item.offsetWidth>$('track').clientWidth+$('track').scrollLeft||i===0)$('track').scrollLeft=item.offsetLeft-$('track').children[0].offsetLeft
 $('mode').value=step.Mode
 $('now').textContent=(i+1)+' / '+steps.length+' · '+names[step.Mode]
 }
 item.style.setProperty('--fill',pos/(step.Seconds*10)+'%')
 $('hint').textContent='Через '+Math.ceil(step.Seconds-pos/1000)+' с → '+names[steps[(i+1)%steps.length].Mode]
 return step.Mode
}
function resetTime(){
 origin=performance.now();historyData=[];last=-1
 $('mode').value=manual;$('track').hidden=!auto.checked
 $('track').replaceChildren(...steps.map((x,i)=>{let el=document.createElement('span');el.title=el.textContent=(i+1)+' · '+names[x.Mode]+' · '+x.Seconds+' с';return el}))
 lock();phase(0);stats()
}
auto.onchange=resetTime
$('edit').onclick=()=>{draft=structuredClone(steps);drawEditor();$('editor').showModal()}
$('cancel').onclick=()=>$('editor').close()
document.querySelectorAll('.presets button').forEach((b,i)=>b.onclick=()=>{draft=recipe(i);drawEditor()})
function duration(){
 $('length').textContent='Этапы · '+draft.length+' / '+fmt(draft.reduce((a,v)=>a+v.Seconds,0))+' с'
}
function drawEditor(){
 $('stages').replaceChildren()
 draft.forEach((x,i)=>{
 const row=document.createElement('div');row.className='stage'
 row.innerHTML='<small>'+(i+1)+'</small><select aria-label="Сценарий '+(i+1)+'"></select><input aria-label="Секунды '+(i+1)+'" required type="number" max="86400"><button type="button" aria-label="Вверх">↑</button><button type="button" aria-label="Вниз">↓</button><button type="button" aria-label="Удалить">×</button>'
 const [,mode,time,up,down,del]=row.children;options(mode);mode.value=x.Mode;time.value=x.Seconds;time.min=Math.max(1,Math.ceil(+$('period').value/1000))
 mode.onchange=()=>x.Mode=mode.value;time.oninput=()=>{x.Seconds=+time.value;duration()}
 up.disabled=!i;down.disabled=i===draft.length-1;del.disabled=draft.length<=2
 const move=j=>{draft.splice(j,0,...draft.splice(i,1));drawEditor();$('stages').children[j].querySelector('select').focus()}
 up.onclick=()=>move(i-1);down.onclick=()=>move(i+1);del.onclick=()=>{draft.splice(i,1);drawEditor()}
 $('stages').append(row)
 })
 $('add').disabled=draft.length>=24;duration()
}
$('add').onclick=()=>{draft.push({Mode:'normal',Seconds:Math.max(10,Math.ceil(+$('period').value/1000))});drawEditor();$('stages').lastChild.querySelector('select').focus()}
$('schedule').onsubmit=e=>{e.preventDefault();if(!running){steps=draft;auto.checked=true;resetTime();save()}$('editor').close()}
function applyConfig(c){
 manual=c.Mode;auto.checked=!!c.Cycle?.length
 if(auto.checked)steps=c.Cycle
 resetTime()
}
function save(){
 if(!current)return
 try{saveProfile();localStorage.setItem('studio-v1',JSON.stringify({pendingFor,steps,manual,enabled:auto.checked,ids:[...picked],id:current.id,channel:idx,period:$('period').value,branch:$('branch').value,target:$('target').selectedIndex}))}catch{}
}
function restore(){
 try{saved=JSON.parse(localStorage.getItem('studio-v1'))}catch{}
 if(!saved||!Object.hasOwn(names,saved.manual)||!Array.isArray(saved.steps)||saved.steps.length<2||saved.steps.length>24||!saved.steps.every(x=>x&&Object.hasOwn(names,x.Mode)&&Number.isInteger(x.Seconds)&&x.Seconds>=1&&x.Seconds<=86400)){saved=null;return}
 pendingFor=saved.pendingFor;steps=saved.steps;manual=saved.manual;auto.checked=saved.enabled
 $('period').value=saved.period||100;$('branch').value=saved.branch||$('branch').value;$('target').selectedIndex=saved.target
 picked=new Set(models.filter(m=>direct()?isPair(m):saved.ids.includes(m.id)).map(m=>m.id))
}
let promptEvent
const installed=()=>matchMedia('(display-mode: standalone)').matches||navigator.standalone===true
$('install').hidden=installed()
window.addEventListener('beforeinstallprompt',e=>{e.preventDefault();promptEvent=e})
window.addEventListener('appinstalled',()=>{$('install').hidden=true})
$('install').onclick=async()=>{if(!promptEvent)return $('help').showModal();await promptEvent.prompt();promptEvent=null}
async function setup(){
 if(!('serviceWorker' in navigator))throw Error()
 const reg=await navigator.serviceWorker.register('/sw.js')
 function offer(){if(!reg.waiting||!navigator.serviceWorker.controller||reg.waiting===navigator.serviceWorker.controller)return;$('update').hidden=false;$('update').onclick=()=>{save();navigator.serviceWorker.addEventListener('controllerchange',()=>location.reload(),{once:true});reg.waiting.postMessage('activate')}}
 const watch=()=>{const worker=reg.installing;if(worker)worker.onstatechange=()=>{if(worker.state==='installed'&&reg.active)offer()}}
 offer();watch();reg.onupdatefound=watch
 window.addEventListener('online',()=>reg.update().catch(()=>{}))
 await navigator.serviceWorker.ready
}
async function wasm(){
 const go=new Go()
 const {instance}=await WebAssembly.instantiate(await (await fetch('/preview.wasm')).arrayBuffer(),go.importObject)
 go.run(instance).catch(()=>{$('cacheState').textContent='Модуль предпросмотра остановлен.'})
 if(!window.studioPreview)throw Error();historyData=[]
}
Promise.all([setup(),wasm()]).then(()=>{$('cacheState').textContent='Готово к работе офлайн.'}).catch(()=>{$('cacheState').textContent='Автономный режим недоступен.'})
$('toggle').disabled=true
window.addEventListener('DOMContentLoaded',()=>{
fetch('/catalog').then(r=>r.json()).then(async a=>{
 models=a;restore();setupBroker();drawPins()
 const m=(direct()?a.find(isPair):a.find(m=>m.id===saved?.id))||a.find(m=>m.title.startsWith('P-101A'))||a[0]
 if(!saved)picked.add(m.id);
 resetTime();if(!auto.checked)origin-=20000;select(m);if(saved?.channel>0&&saved.channel<m.signals.length)inspect(saved.channel);$('list').querySelector('.chosen')?.scrollIntoView({block:'nearest'});window.scrollTo(0,0)
 document.addEventListener('change',save);document.addEventListener('click',save);window.addEventListener('pagehide',save)
 setInterval(preview,220)
 if(['catalog','editor','payload'].includes(location.hash.slice(1)))openPanel(location.hash.slice(1))
 async function refresh(){await poll();setTimeout(refresh,connected?700:3000)}
 refresh()
}).catch(()=>{$('warn').textContent='Ошибка загрузки каталога. Откройте приложение с запущенным движком.'})
},{once:true})
