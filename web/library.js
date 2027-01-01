// Bindings belong to a model and a stable USEPI path, never a list position.
const kinds={pressure:'Манометр',temp:'Термометр',flow:'Расходомер',level:'Уровнемер',speed:'Тахометр',hours:'Моточасы',vibration:'Вибрация',trace:'Осциллограф',position:'Положение',percent:'Проценты',electric:'Электрика',delay:'Задержка',pump:'Насос',motor:'Двигатель',valve:'Клапан',state:'Состояние'}
const discrete=['pump','motor','valve','state']
let bindings={}
try{const v=JSON.parse(localStorage.getItem('studio-bindings'));if(v&&typeof v==='object'&&!Array.isArray(v))bindings=v}catch{}
const bindingKey=(m,s)=>m.id+'|'+s.path
const bound=(m,s)=>bindings[bindingKey(m,s)]
function face(b,s,kind,id,label){
 b.classList.toggle('equip',!['pressure','speed','trace','vibration'].includes(kind))
 b.dataset.kind=kind
 b.innerHTML='<span class="cut"></span>'+instrumentSVG(kind,id)+'<div class="symbol" hidden></div><div class="pair"><div><small>Сигнал</small><b></b><small></small></div><div><small>Номинал</small><b></b><small></small></div></div>'
 if(b.classList.contains('equip'))b.insertAdjacentHTML('beforeend','<div class="readback"><strong><span class="actual"></span><small class="measure"></small></strong><div><span class="referenceValue"></span><span class="difference"></span></div></div>')
 b.firstChild.textContent=label||titleOf(s)
 const unit=b.querySelectorAll('.pair small');unit[1].textContent=unit[3].textContent=s.unit
}
let draftModel,draftIndex,choice,previewTile
let libraryAction,editingPin
function openLibrary(i=idx,action='configure',pin=null){
 libraryAction=action;editingPin=pin
 $('bindSave').textContent=action==='add'?'Выбрать':'Применить'
 draftModel=pin?.m||current;draftIndex=i
 $('bindSearch').value=''
 $('library').showModal()
 populateModels();populateSignals();$('bindSearch').focus()
}
function populateModels(){
 const q=$('bindSearch').value.trim().toLowerCase()
 const list=models.filter(m=>(!direct()||isPair(m))&&(!q||[m.title,m.id,...m.signals.flatMap(s=>[s.key,s.label,s.path,s.unit])].join(' ').toLowerCase().includes(q)))
 $('modelOptions').replaceChildren(...list.map(m=>new Option(m.title,m.id)))
 if(!list.includes(draftModel))draftModel=list[0]
 if(draftModel)$('modelOptions').value=draftModel.id
 $('matchCount').textContent=list.length+' из '+models.length
 $('bindForm').hidden=!list.length;$('bindSave').disabled=!list.length;$('bindReset').hidden=!list.length
 $('emptyBind').hidden=!!list.length
}
function populateSignals(){
 if(!draftModel)return
 const q=$('bindSearch').value.trim().toLowerCase()
 const signals=draftModel.signals
 $('channelOptions').replaceChildren(...signals.map((s,i)=>new Option(titleOf(s)+' · '+s.path.split('/').slice(-3).join('/')+(s.unit?' · '+s.unit:''),i)))
 if(q){const k=signals.findIndex(s=>[s.key,s.label,s.path,s.unit].join(' ').toLowerCase().includes(q));if(k>=0)draftIndex=k}
 if(!signals[draftIndex])draftIndex=0
 $('channelOptions').value=draftIndex
 loadBinding()
}
function loadBinding(){
 const s=draftModel.signals[draftIndex]
 const record=editingPin&&editingPin.m===draftModel&&editingPin.i===draftIndex?editingPin.record:bound(draftModel,s)
 choice=record?.kind||'auto'
 $('aliasName').value=record?.label||'';$('aliasName').placeholder=titleOf(s)
 $('bindReset').hidden=!record
 $('bindPath').textContent=topic(s)
 $('bindInfo').textContent=(s.kind||'number')+'  ·  '+(s.unit||'без единицы')
 $('addModel').checked=picked.has(draftModel.id);$('addModel').disabled=direct()||picked.has(draftModel.id)
 drawLibrary()
}
function drawLibrary(){
 const m=draftModel,s=m.signals[draftIndex],recommended=instrumentKind(s,m)
 const allowed=Object.keys(kinds).filter(k=>discrete.includes(k)===discrete.includes(recommended))
 if(!allowed.includes(choice))choice='auto'
 const kind=choice==='auto'?recommended:choice
 $('autoKind').textContent='Авто · '+kinds[recommended]
 $('autoKind').setAttribute('aria-pressed',choice==='auto')
 $('kindGrid').replaceChildren(...allowed.map(k=>{
 const b=document.createElement('button');b.type='button';b.dataset.kind=k
 b.innerHTML=instrumentSVG(k,'picker'+k);b.append(kinds[k])
 const trace=b.querySelector('.trace')
 if(trace)trace.setAttribute('d',k==='vibration'?'M12 42L22 45L29 39L36 51L42 29L49 62L55 22L61 60L67 17L74 53L82 29L88 58L94 31L101 47L114 40L128 44':'M12 43Q24 18 35 44T58 43T81 43T104 43T128 42')

 b.setAttribute('aria-pressed',choice===k);b.onclick=()=>{choice=k;drawLibrary();$('kindGrid').querySelector('[aria-pressed=true]').focus({preventScroll:true})}
 return b
 }))
 const b=$('facePreview')
 face(b,s,kind,'sample',$('aliasName').value.trim())
 previewTile={s,b,i:draftIndex,kind,series:[]};paintBinding()
}
function paintBinding(){
 if(!$('library').open||!draftModel||!previewTile||$('bindForm').hidden)return
 const a=previewTile,t=clock()/1000
 let v=draftModel===current?values[draftIndex]?.[0]?.value:undefined
 if(v===undefined&&window.studioPreview)v=JSON.parse(studioPreview(draftModel.id,phase(t*1000),t))[draftIndex][0].value
 if(v===undefined)v=a.s.base
 a.series.push(v);if(a.series.length>48)a.series.shift()
 const pair=a.b.querySelectorAll('b');pair[0].textContent=short(v);pair[1].textContent=num(v)?short(a.s.base):'—'
 updateInstrument(a,v,t)
}
$('bindSearch').oninput=()=>{draftIndex=0;populateModels();populateSignals()}
$('modelOptions').onchange=e=>{draftModel=models.find(m=>m.id===e.target.value);draftIndex=0;populateSignals()}
$('channelOptions').onchange=e=>{draftIndex=+e.target.value;loadBinding()}
$('aliasName').oninput=()=>$('facePreview').firstChild.textContent=$('aliasName').value.trim()||titleOf(previewTile.s)
$('autoKind').onclick=()=>{choice='auto';drawLibrary()}
$('bindReset').onclick=()=>{choice='auto';$('aliasName').value='';drawLibrary()}
$('bindSave').onclick=()=>{
 const m=draftModel,s=m.signals[draftIndex],key=bindingKey(m,s),label=$('aliasName').value.trim()
 if(libraryAction!=='edit'){
 if(choice==='auto'&&!label)delete bindings[key];else bindings[key]={kind:choice,label}
 try{localStorage.setItem('studio-bindings',JSON.stringify(bindings))}catch{notifyCopy('Не удалось сохранить привязку');return}
 }
 let added=null
 if(libraryAction!=='configure'){
 added={model:m.id,path:s.path,kind:choice,label}
 if(editingPin)pins[pins.indexOf(editingPin.record)]=added
 else pins.unshift(added)
 savePins();drawPins()
 }
 if($('addModel').checked)picked.add(m.id)
 $('library').close()
 if(libraryAction!=='edit'){view=null;select(m);$('signal').selectedIndex=draftIndex;idx=draftIndex}
 save();preview()
 if(added){
 const card=pinTiles.find(a=>a.record===added)?.b
 if(card){card.focus({preventScroll:true});card.scrollIntoView({block:'center',inline:'nearest'})}
 }
}
$('moreModels').onclick=()=>{$('library').close();openPanel('catalog')}
setInterval(paintBinding,400)

let pins=[],pinTiles=[]
try{
 const savedPins=JSON.parse(localStorage.getItem('studio-pins-v1'))
 if(Array.isArray(savedPins))pins=savedPins.filter(p=>p&&typeof p.model==='string'&&typeof p.path==='string')
}catch{}
function savePins(){
 try{localStorage.setItem('studio-pins-v1',JSON.stringify(pins))}
 catch{notifyCopy('Не удалось сохранить панель в этом браузере')}
}
$('pinAdd').onclick=()=>openLibrary(idx,'add')
function drawPins(){
 const deck=$('pinDeck')
 pinTiles=[];deck.replaceChildren()
 for(const record of pins){
 const m=models.find(m=>m.id===record.model)
 const i=m?.signals.findIndex(s=>s.path===record.path)??-1
 if(i<0)continue
 const s=m.signals[i],kind=Object.hasOwn(kinds,record.kind)?record.kind:instrumentKind(s,m)
 const wrap=document.createElement('article')
 wrap.className='panel pinned'
 wrap.innerHTML='<div class="pinTools"><span class="cut"></span><button title="Настроить виджет" aria-label="Настроить виджет">✎</button><button title="Убрать с панели" aria-label="Убрать с панели">×</button></div><button class="meter pinFace"></button>'
 const name=wrap.querySelector('span'),[edit,remove,b]=wrap.querySelectorAll('button')
 name.textContent=name.title=m.title
 b.title=s.path
 face(b,s,kind,'pin'+pinTiles.length,record.label)
 const tile={record,m,s,i,b,kind,series:[]}
 pinTiles.push(tile);deck.append(wrap)
 edit.onclick=()=>openLibrary(i,'edit',tile)
 b.oncontextmenu=e=>{e.preventDefault();edit.click()}
 remove.onclick=()=>{pins=pins.filter(p=>p!==record);savePins();drawPins();if(!pinTiles.length)document.querySelector('.catalogTile')?.focus()}
 b.onclick=()=>{
 if(direct()&&!isPair(m)){edit.click();return}
 if(current!==m)select(m)
 inspect(i);save();$('chart').scrollIntoView({block:'center'})
 }
 }
 $('pinBoard').hidden=!pinTiles.length
 $('pinCount').textContent=pinTiles.length
 if(current)paintPins(current,clock()/1000,values,phase(clock()))
}
function paintPins(m,t,data,mode){
 if(!pinTiles.length)return
 const cache=new Map([[m,data]])
 for(const a of pinTiles){
 if(!cache.has(a.m)&&window.studioPreview){
 try{cache.set(a.m,JSON.parse(studioPreview(a.m.id,mode,t)))}catch{cache.set(a.m,null)}
 }
 const v=cache.get(a.m)?.[a.i]?.[0]?.value
 const pair=a.b.querySelectorAll('b')
 pair[0].textContent=short(v)
 pair[1].textContent=num(v)?short(a.s.base):'—'
 if(v===undefined||v===null)continue
 a.series.push(v);if(a.series.length>48)a.series.shift()
 updateInstrument(a,v,t)
 }
}

