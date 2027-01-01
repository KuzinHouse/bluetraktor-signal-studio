// Context actions refer to the signal under the pointer, independent of the selected chart.
const actions=document.createElement('div'),notice=document.createElement('div')
actions.id='actions';actions.hidden=true;actions.role='menu'
notice.id='actionNotice';notice.role='status';notice.hidden=true
document.body.append(actions,notice)
let actionSource,noticeTimer,largeTile
function dismissMenu(restore=false){
 if(actions.hidden)return
 actions.hidden=true
 if(restore)actionSource?.focus({preventScroll:true})
 actionSource=null
}
function notifyCopy(text){
 clearTimeout(noticeTimer);(document.querySelector('dialog[open]')||document.body).append(notice);notice.hidden=false;notice.textContent=text
 noticeTimer=setTimeout(()=>notice.hidden=true,2100)
}
async function copySignal(text){
 try{await navigator.clipboard.writeText(text);notifyCopy('Скопировано')}
 catch{notifyCopy('Браузер не разрешил копирование')}
}
function enlarge(tile){
 const box=$('largeMeter'),b=$('largeFace')
 b.className=tile.b.className.replace(' selected','')
 b.dataset.kind=tile.kind
 b.innerHTML=tile.b.innerHTML
 const svg=b.querySelector('svg')
 svg.insertAdjacentHTML('afterend',instrumentSVG(tile.kind,'large'));svg.remove()
 largeTile={...tile,b}
 if(values[tile.i])refreshLarge(values[tile.i][0].value,clock()/1000)
 box.showModal()
}
function refreshLarge(value,t){
 const {b,s,i}=largeTile
 const pair=b.querySelectorAll('b')
 pair[0].textContent=short(value);pair[1].textContent=num(value)?short(s.base):'—'
 updateInstrument(largeTile,value,t)
 $('largeTopic').textContent=topic(s)
}
document.getElementById('largeMeter').onclose=()=>{largeTile=null;$('largeFace').replaceChildren()}
document.getElementById('largeChart').onclick=()=>{const i=largeTile.i;$('largeMeter').close();inspect(i)}
document.getElementById('largeCopy').onclick=()=>copySignal($('largeTopic').textContent)
function openActions(source,x,y){
 const tile=tiles.find(a=>a.b===source)
 const signal=tile||minis.find(a=>a.b===source)
 const i=signal?.i??idx
 const s=current.signals[i]
 const isSignal=!!signal||source.matches('.hero,.bars')
 const sample=values[i],name=isSignal?titleOf(s):source.matches('.cycle')?'Режимы':source.matches('.session')?'Сеанс':'Модели УСЕПИ'
 actions.replaceChildren()
 const heading=document.createElement('div');heading.className='menuTitle';heading.textContent=name
 actions.append(heading);actions.setAttribute('aria-label',name)
 const item=(icon,text,run)=>{
 const b=document.createElement('button');b.role='menuitem';b.type='button'
 b.innerHTML='<svg viewBox="0 0 24 24" aria-hidden="true"><path d="'+icon+'"/></svg>'
 b.append(text);b.onclick=()=>{dismissMenu(true);run()};actions.append(b)
 }
 const divide=()=>actions.append(document.createElement('hr'))
 if(isSignal){
 if(tile)item('M3 5H21M3 12H21M3 19H21M7 2V8M15 9V15M9 16V22','Настроить виджет',()=>openLibrary(i))
 if(tile)item('M3 9V3H9M15 3H21V9M21 15V21H15M9 21H3V15','Увеличить прибор',()=>enlarge(tile))
 item('M3 3V21H21M6 15L11 9L15 13L21 5','На главный график',()=>inspect(i))
 item('M8 4H5V10L3 12L5 14V20H8M16 4H19V10L21 12L19 14V20H16','Открыть JSON',()=>{idx=i;$('signal').selectedIndex=i;preview();openPanel('payload')})
 divide()
 if(sample)item('M9 8H21V21H9ZM15 5V3H3V15H6','Копировать значение',()=>copySignal(typeof sample[0].value==='object'?JSON.stringify(sample[0].value):String(sample[0].value)))
 item('M10 14L14 10M8 10L5 13A4 4 0 0 0 11 19L14 16M10 8L13 5A4 4 0 0 1 19 11L16 14','Копировать MQTT-топик',()=>copySignal(topic(s)))
 if(sample)item('M7 5H3V19H7M17 5H21V19H17M10 12H14','Копировать JSON',()=>copySignal(JSON.stringify(sample,null,2)))
 divide()
 }else if(source.matches('.session')){
 item('M9 8H21V21H9ZM15 5V3H3V15H6','Копировать статистику',()=>copySignal(source.innerText))
 }else if(source.matches('.cycle')&&!running){
 item('M3 12A9 9 0 1 0 12 3H5M8 0L5 3L8 6M12 7V12L15 14','Настроить цикл',()=>openPanel('editor'))
 }
 item('M2 7L12 2L22 7L12 12ZM2 12L12 17L22 12M2 17L12 22L22 17','Выбрать модели',()=>openPanel('catalog'))
 item('M3 6H8M12 6H21M3 18H12M16 18H21M8 3V9H12V3ZM12 15V21H16V15Z','Настройки генератора',()=>openPanel('settings'))
 actionSource=source;actions.hidden=false
 actions.scrollTop=0
 positionMenu(x,y)
 actions.querySelector('button').focus({preventScroll:true})
}
function fitMenu(anchor,start,span,size){
 const min=start+8,max=start+span-size-8
 // Prefer the side with room, then clamp when neither side fits.
 const origin=anchor+4+size<=start+span-8?anchor+4:anchor-size-4
 return Math.max(min,Math.min(origin,max))
}
function positionMenu(x,y){
 const viewport=window.visualViewport,doc=document.documentElement
 const left=viewport?.offsetLeft||0,top=viewport?.offsetTop||0
 const width=Math.floor(Math.min(doc.clientWidth-left,viewport?.width??doc.clientWidth))
 const height=Math.floor(Math.min(doc.clientHeight-top,viewport?.height??doc.clientHeight))
 Object.assign(actions.style,{left:'0px',top:'0px',maxWidth:Math.max(1,width-16)+'px',maxHeight:Math.max(1,height-16)+'px'})
 const box=actions.getBoundingClientRect()
 actions.style.left=fitMenu(x,left,width,Math.ceil(box.width))+'px'
 actions.style.top=fitMenu(y,top,height,Math.ceil(box.height))+'px'
}
function contextSource(e){
 if(!current||e.target.closest('input,select,textarea,a,dialog,[contenteditable]'))return
 return e.target.closest('main .panel,main')
}
document.addEventListener('contextmenu',e=>{
 if(actions.contains(e.target)){e.preventDefault();return}
 const source=contextSource(e)
 if(!source)return
 e.preventDefault()
 if(touch){cancelHold();held=source}
 if(actions.hidden||actionSource!==source||held!==source)openActions(source,e.clientX,e.clientY)
})
document.addEventListener('keydown',e=>{
 if(!actions.hidden){
 const items=[...actions.querySelectorAll('button')],i=items.indexOf(document.activeElement)
 if(e.key==='Escape'||e.key==='Tab'){dismissMenu(true);if(e.key==='Escape')e.preventDefault();return}
 const next={Home:0,End:items.length-1,ArrowDown:(i+1)%items.length,ArrowUp:(i+items.length-1)%items.length}[e.key]
 if(next!==undefined){e.preventDefault();items[next].focus({preventScroll:true});items[next].scrollIntoView({block:'nearest'})}
 }else if(e.key==='ContextMenu'||e.shiftKey&&e.key==='F10'){
 const source=contextSource(e);if(!source)return
 const r=source.getBoundingClientRect();e.preventDefault();openActions(source,r.left+12,r.top+18)
 }
})
document.addEventListener('pointerdown',e=>{if(!actions.contains(e.target))dismissMenu()},true)
window.addEventListener('resize',()=>dismissMenu())
window.visualViewport?.addEventListener('resize',()=>dismissMenu())
window.visualViewport?.addEventListener('scroll',()=>dismissMenu())
window.addEventListener('blur',()=>dismissMenu())
document.addEventListener('scroll',e=>{if(e.target!==actions)dismissMenu()},true)


// Long press on a touch screen opens the same menu without selecting the chart.
let touch=null,holdTimer,held
function cancelHold(){clearTimeout(holdTimer);touch=null}
document.addEventListener('pointerdown',e=>{
 cancelHold();held=null
 if(e.pointerType!=='touch'||!e.isPrimary)return
 const source=contextSource(e)
 if(!source||e.target.closest('button:not(.meter,.trend)'))return
 const {clientX:x,clientY:y}=e
 touch={x,y}
 holdTimer=setTimeout(()=>{
 if(!source.isConnected)return
 held=source
 openActions(source,x,y)
 cancelHold()
 },550)
},{passive:true})
document.addEventListener('pointermove',e=>{
 if(touch&&Math.hypot(e.clientX-touch.x,e.clientY-touch.y)>9)cancelHold()
},{passive:true})
for(const event of ['pointercancel','pointerup','scroll'])document.addEventListener(event,cancelHold,true)
document.addEventListener('click',e=>{
 if(held?.contains(e.target)){e.preventDefault();e.stopPropagation()}
 held=null
},true)

