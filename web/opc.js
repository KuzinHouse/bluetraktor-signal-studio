// OPC UA profiles contain non-secret settings only.
;(()=>{
const ui=id=>$('ua'+id),dlg=ui('Dialog')
const fields={Name:'Name',Host:'Host',Port:'Port',Path:'EndpointPath',Scope:'Scope',Scenario:'Scenario',Period:'Period',Mode:'Mode',Policy:'Policy',Auth:'Auth',Username:'User',SessionsLimit:'Sessions',SubscriptionsLimit:'Subscriptions',SampleMs:'Sample',HelloSec:'Hello',Protection:'Protection'}
const limits={SessionsLimit:32,SubscriptionsLimit:128,SampleMs:10,HelloSec:10}
const defaults={Name:'Signal Studio',Host:'127.0.0.1',Port:4840,Path:'SignalStudio',Scope:'all',Scenario:'panel',Period:100,Mode:'normal',Policy:'auto',Auth:'anonymous',Username:'',Protection:'local',...limits}
let state={},nodes=[],count=50,working=false,connectedUA=false,loaded=false,hosts=['127.0.0.1'],activeTab='connect',initialized=false
function getStored(key,fallback){try{return JSON.parse(localStorage.getItem(key))??fallback}catch{return fallback}}
const profiles=new Map(Object.entries(getStored('opc-profiles',{})))
const fail=msg=>{ui('Error').textContent=msg}
function persist(k,v){try{localStorage.setItem(k,JSON.stringify(v));return true}catch{fail('Хранилище браузера недоступно');return false}}
function tab(id){
 activeTab=id
 for(const b of ui('Tabs').children){const on=b.dataset.ua===id;$('ua-'+b.dataset.ua).hidden=!on;b.setAttribute('aria-current',String(on))}
 ui('Scroll').scrollTop=0
 if(id==='nodes')renderNodes()
}
for(const b of ui('Tabs').children)b.onclick=()=>tab(b.dataset.ua)
function modeList(el){el.replaceChildren(...Object.entries(names).map(([key,label])=>new Option(label,key)))}
modeList(ui('Mode'))
function stage(v){
 const row=document.createElement('div'),m=document.createElement('select'),s=document.createElement('input'),del=document.createElement('button')
 row.className='uaRow';modeList(m);m.value=v.Mode;s.type='number';s.min=1;s.max=86400;s.required=true;s.value=v.Seconds;m.ariaLabel='Режим этапа';s.ariaLabel='Длительность этапа в секундах'
 del.textContent='✕';del.ariaLabel='Удалить этап';del.onclick=()=>{row.remove();sync()}
 row.append(m,s,'с',del);ui('Stages').append(row)
}
function stages(){return Array.from(ui('Stages').children,row=>({Mode:row.children[0].value,Seconds:+row.children[1].value}))}
function assign(settings){
 for(const [k,id] of Object.entries(fields))ui(id).value=settings[k]??defaults[k]
 ui('Stages').replaceChildren()
 const cycle=settings.Cycle?.length?settings.Cycle:steps
 cycle.forEach(stage)
 ui('Password').value='';ui('Client').value=''
 sync()
}
function settings(){
 const v={}
 for(const [k,id] of Object.entries(fields)){const el=ui(id);v[k]=el.type==='number'?+el.value:el.value}
 v.Cycle=stages()
 return v
}
function profilesList(selected=''){
 ui('Profile').replaceChildren(new Option('Текущие настройки',''),new Option('Стандартный','default'),...[...profiles.keys()].map(n=>new Option(n,'profile:'+n)))
 ui('Profile').value=selected
 ui('Delete').disabled=!selected.startsWith('profile:')
}
ui('Profile').onchange=()=>{
 const k=ui('Profile').value
 assign(k==='default'?defaults:k?profiles.get(k.slice(8)):lastConfig())
 ui('Delete').disabled=!k.startsWith('profile:');fail('')
}
ui('Save').onclick=()=>{ui('SaveBox').hidden=false;ui('ProfileName').value='';ui('ProfileName').focus()}
ui('CancelSave').onclick=()=>ui('SaveBox').hidden=true
ui('ConfirmSave').onclick=()=>{
 const n=ui('ProfileName').value.trim()
 if(!n)return fail('Введите название профиля')
 if(profiles.has(n))return fail('Профиль уже существует. Укажите другое имя.')
 if(!valid(false))return
 profiles.set(n,settings())
 if(!persist('opc-profiles',Object.fromEntries(profiles))){profiles.delete(n);return}
 profilesList('profile:'+n);ui('SaveBox').hidden=true;notifyCopy('Профиль сохранён без пароля и сертификата')
}
ui('Delete').onclick=()=>{
 const n=ui('Profile').value.slice(8)
 if(n&&confirm('Удалить профиль «'+n+'»?')){profiles.delete(n);persist('opc-profiles',Object.fromEntries(profiles));profilesList()}
}
ui('AddStage').onclick=()=>{stage({Mode:'normal',Seconds:Math.max(1,Math.ceil(+ui('Period').value/1000))});sync()}
ui('Defaults').onclick=()=>{for(const [k,v] of Object.entries(limits))ui(fields[k]).value=v;sync()}
ui('ClearClient').onclick=()=>{ui('Client').value='';sync()}
function sync(){
 const on=!!state.Running,follow=ui('Scope').value==='follow',panel=ui('Scenario').value==='panel'
 const cycle=ui('Scenario').value==='cycle',remote=ui('Host').value!=='127.0.0.1',login=ui('Auth').value==='password'
 const strict=remote||login
 if(strict)ui('Protection').value='encrypt'
 ui('Network').hidden=!remote
 ui('Protection').disabled=strict
 dlg.querySelectorAll('.uaLogin').forEach(l=>l.hidden=!login)
 ui('Scenario').disabled=follow
 ui('Mode').disabled=ui('Period').disabled=panel||follow
 if(!on&&panel&&!follow){ui('Mode').value=manual;ui('Period').value=$('period').value}
 ui('ModeLabel').hidden=cycle||follow
 ui('CycleEditor').hidden=!cycle||follow
 const len=ui('Stages').children.length
 ui('AddStage').disabled=len>=24
 for(const b of ui('Stages').querySelectorAll('button'))b.disabled=len<=2
 const n=ui('Scope').value==='all'?models.length:picked.size
 ui('Summary').textContent=on?state.Count+' переменных · '+state.Period+' мс'+(state.Cycle?.length?' · '+state.Cycle.length+' этапов':''):follow?'Используются каналы и время активного генератора. Сервер остановится вместе с ним.':'Моделей в источнике — '+n+' · '+(cycle?len+' этапов':panel&&auto.checked?'Цикл с панели':'Один режим')
 const path=ui('EndpointPath').value.trim().replace(/^\/+|\/+$/g,'')||'SignalStudio'
 ui('URL').textContent=on?state.Endpoint:'opc.tcp://'+ui('Host').value+':'+ui('Port').value+'/'+path
 ui('Cert').href='/opcua?cert=1&host='+encodeURIComponent(ui('Host').value)
 ui('ClearClient').hidden=!ui('Client').files.length
 ui('Hint').textContent=on?'Чтобы изменить настройки, остановите сервер.':connectedUA?'Настройки применяются при запуске.':'Для запуска нужен локальный движок.'
}
dlg.addEventListener('input',e=>{if(e.target.closest('fieldset')){fail('');sync()}})
function valid(start){
 fail('')
 const v=settings()
 const bad=(where,text)=>{tab(where);fail(text);return false}
 if(!hosts.includes(v.Host))return bad('connect','Сетевой интерфейс недоступен')
 if(!v.Name.trim()||!/^([\w-]+\/)*[\w-]+$/.test(v.Path.trim().replace(/^\/+|\/+$/g,'')))return bad('connect','Укажите имя и путь, например Plant/Line1')
 for(const k of ['Port',...Object.keys(limits)]){
 const el=ui(fields[k])
 if(!el.value||!el.checkValidity())return bad(k==='Port'?'connect':'limits',el.parentElement.firstChild.textContent+' · от '+el.min+' до '+el.max)
 }
 if(v.Scope!=='follow'&&(!v.Period||!ui('Period').checkValidity()))return bad('connect','Период от 10 до 86 400 000 мс')
 if(v.Scope!=='follow'&&v.Scenario==='cycle'&&v.Cycle.some(s=>!s.Mode||!Number.isInteger(s.Seconds)||s.Seconds<1||s.Seconds>86400||s.Seconds*1000<v.Period))return bad('connect','Длительность этапа от 1 до 86 400 с и не короче периода')
 if(start&&v.Scope==='picked'&&!picked.size)return bad('connect','Сначала выберите модели в каталоге')
 if(start&&v.Auth==='password'&&(!v.Username.trim()||ui('Password').value.length<12))return bad('security','Укажите имя пользователя и пароль от 12 символов')
 return true
}
async function payload(){
 const v=settings(),panel=v.Scenario==='panel'
 const body={...v,Follow:v.Scope==='follow',IDs:v.Scope==='all'?models.map(m=>m.id):[...picked],Mode:panel?manual:v.Mode,Cycle:panel?(auto.checked?steps:[]):v.Scenario==='cycle'?v.Cycle:[],Secure:v.Protection!=='local',EncryptOnly:v.Protection==='encrypt',Password:v.Auth==='password'?ui('Password').value:''}
 const file=ui('Client').files[0]
 if(file){
 if(!file.size||file.size>65536)throw Error('Сертификат клиента должен быть не более 64 КБ')
 const bytes=new Uint8Array(await file.arrayBuffer())
 if(new TextDecoder().decode(bytes).includes('PRIVATE KEY'))throw Error('Закрытый ключ недопустим. Выберите открытый сертификат.')
 body.ClientCert=btoa(Array.from(bytes,x=>String.fromCharCode(x)).join(''))
 }
 return body
}
function lastConfig(){
 const prev=getStored('studio-ua',{})
 return getStored('opc-last',{...defaults,Scope:prev.scope||'all',Port:prev.port||4840,Protection:prev.secure?'sign':'local'})
}
function renderNodes(){
 const q=ui('Search').value.trim().toLowerCase(),list=nodes.filter(n=>!q||[n.Path,n.NodeID,n.Unit,n.Label].join(' ').toLowerCase().includes(q))
 ui('Found').textContent=state.Running?'Найдено '+list.length+' из '+nodes.length:'Запустите сервер, чтобы получить список переменных.'
 ui('Download').hidden=!state.Running
 ui('Next').hidden=count>=list.length
 ui('Results').replaceChildren(...list.slice(0,count).map(n=>{
 const row=document.createElement('div'),wrap=document.createElement('span'),label=document.createElement('strong'),code=document.createElement('code'),b=document.createElement('button')
 label.textContent=(n.Label||n.Path.split('/').at(-1))+(n.Unit?' · '+n.Unit:'');code.textContent=n.NodeID
 b.textContent='Копировать';b.onclick=()=>copySignal(n.NodeID)
 wrap.append(label,code);row.append(wrap,b);return row
 }))
}
ui('Next').onclick=()=>{count+=50;renderNodes()}
ui('Search').oninput=()=>{count=50;renderNodes()}
function show(st){
 const change=!loaded||st.Running!==state.Running||st.Since!==state.Since
 state=st;loaded=true
 const on=st.Running
 ui('State').textContent=on?'● Работает':'○ Остановлен'
 ui('State').className=on?'good':''
 ui('Action').textContent=on?'Остановить сервер':'Запустить сервер'
 ui('Action').classList.toggle('stop',on)
 if(change){
 if(on){
 assign({...st.Settings,Port:st.Port,Protection:st.Settings.EncryptOnly?'encrypt':st.Secure?'sign':'local',Period:st.Period,Mode:st.InitialMode,Scenario:st.Cycle?.length?'cycle':'own',Cycle:st.Cycle})
 profilesList()
 }
 dlg.querySelectorAll('.uaLock').forEach(x=>x.disabled=on)
 ui('Profile').disabled=ui('Client').disabled=on
 if(on)ui('Delete').disabled=true
 ui('Identity').textContent=on?'SHA-256 · '+st.Certificate.Fingerprint+' · До '+new Date(st.Certificate.Expires).toLocaleDateString('ru-RU'):''
 ui('Live').hidden=!on
 renderNodes()
 if(st.Error)fail(st.Error)
 sync()
 }
 const measures=[['Переменные',st.Count],['Сессии',st.Sessions],['Подписки',st.Subscriptions],['Такты',st.Frames],['Пропуски',st.Skipped],['Опоздания',st.Follow?'—':st.Overruns],['Макс. задержка сервера, мкс',st.Follow?'—':st.MaxDelayUs??'—']]
 ui('Metrics').replaceChildren(...measures.map(([title,v],i)=>{const d=document.createElement('div'),t=document.createElement('small'),b=document.createElement('b');t.textContent=title;b.textContent=fmt(v??0);if(i>=4&&v>0)b.className='amber';d.append(t,b);return d}))
 ui('Stats').textContent=on?fmt(st.Count)+' переменных · '+st.Period+' мс · '+(names[st.Mode]||'Запуск'):'Нет активного сервера'
 ui('Frames').textContent=on?fmt(st.Frames)+' тактов · пропущено '+fmt(st.Skipped):''
 ui('Since').textContent=on?'Запущен '+new Date(st.Since).toLocaleString('ru-RU')+' · ns='+st.Namespace:''
 ui('Trust').textContent=on&&st.Client?'Сертификат клиента · '+st.Client.Subject+' · '+st.Client.Fingerprint:''
 if(on&&current){
 const n=nodes.find(n=>n.Path===current.signals[idx].path)
 ui('Path').textContent=n?.NodeID||'Сигнал вне выбранного набора';ui('NodeCopy').hidden=!n
 }
}
async function request(url,init={}){
 const r=await fetch('/opcua'+url,{signal:AbortSignal.timeout(15000),...init})
 if(!r.ok)throw Error((await r.text()).trim())
 return r.json()
}
async function refresh(action=''){
 if(working)return
 working=true
 ui('Action').disabled=true
 try{
 let init={}
 if(action){
 fail('')
 const body=action==='start'?await payload():{}
 init={method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({Action:action,...body})}
 }
 const st=await request('',init)
 if(action==='start'){persist('opc-last',settings());ui('Password').value=''}
 if(st.Running&&(!loaded||state.Since!==st.Since||!nodes.length))nodes=await request('?nodes=1')
 if(!st.Running)nodes=[]
 connectedUA=true;show(st)
 }catch(e){
 if(!action){connectedUA=false;ui('State').textContent='Нет связи';ui('State').className='';sync()}
 fail(action?e.message:'Движок OPC UA недоступен')
 }finally{working=false;ui('Action').disabled=!connectedUA}
}
ui('Action').onclick=()=>{if(state.Running)refresh('stop');else if(valid(true))refresh('start')}
ui('Copy').onclick=()=>copySignal(ui('URL').textContent)
ui('NodeCopy').onclick=()=>copySignal(ui('Path').textContent)
ui('Open').onclick=async()=>{
 dlg.showModal();tab('connect');fail('');loaded=false;ui('Action').disabled=true
 if(!initialized){
 try{hosts=await request('?hosts=1')}catch{}
 ui('Host').replaceChildren(...hosts.map(h=>new Option(h+(h==='127.0.0.1'?' · этот компьютер':' · сеть'),h)))
 profilesList();assign(lastConfig());initialized=true
 }
 await refresh()
}
dlg.addEventListener('close',()=>{ui('Password').value='';ui('Client').value='';ui('SaveBox').hidden=true})
setInterval(()=>{if(dlg.open&&initialized)refresh()},1800)
})()

