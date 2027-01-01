const fieldIDs=['transport','host','port','wsPath','rootTopic','clientId','qos','username','keep','timeout']
let engineBroker='',activeCount=0,activeSet=[],pendingFor=null
const custom=()=>$('connection').selectedIndex===1&&!direct()
const root=()=>direct()?'USEPI':custom()?$('rootTopic').value.trim():'USEPI/SIM/'+$('branch').value
const secure=()=>['ssl','wss'].includes($('transport').value)
const socketWS=()=>$('transport').value.startsWith('ws')
function brokerURL(){
 let host=$('host').value.trim()
 if(host.includes(':')&&!host.startsWith('['))host='['+host+']'
 return $('transport').value+'://'+host+':'+$('port').value+(socketWS()?$('wsPath').value:'')
}
function profile(){
 return {URL:brokerURL(),ClientID:$('clientId').value,Username:$('username').value,QoS:+$('qos').value,Retain:$('retain').checked,KeepAlive:+$('keep').value,Timeout:+$('timeout').value}
}
function loadProfile(p,prefix){
 const u=new URL(p.URL)
 $('connection').selectedIndex=1
 for(const [k,v] of Object.entries({transport:u.protocol.slice(0,-1),host:u.hostname,port:u.port||(u.protocol==='ws:'?80:443),wsPath:u.pathname||'/mqtt',rootTopic:prefix,clientId:p.ClientID,username:p.Username,qos:p.QoS,keep:p.KeepAlive,timeout:p.Timeout}))$(k).value=v
 $('retain').checked=p.Retain
}
function brokerView(){
 const enabled=custom(),locked=running&&!!$("target").selectedIndex
 $('connection').disabled=direct()||locked
 $('customBroker').hidden=!enabled
 $('endpoint').textContent=enabled?'':direct()?'Демо УСЕПИ · только TE-101 и TE-102':engineBroker||'Брокер из настроек движка'
 $('wsPath').parentElement.hidden=!socketWS()
 $('certs').hidden=!secure()
 $('probe').disabled=locked
 for(const e of $('customBroker').querySelectorAll('input,select'))e.disabled=locked
 $('branch').parentElement.hidden=direct()||enabled
 const raw=$('transport').value==='tcp'&&+$('keep').value===0&&+$('qos').value===0&&!$('retain').checked
 $('transportHint').textContent=(secure()?'Сертификат сервера проверяется. ':'Соединение без шифрования. ')+(raw?'Ускоренная отправка. ':'')+'Пароль и файлы действуют до перезагрузки. Для каждого соединения к Client ID добавляется номер.'
 $('brokerHint').textContent=locked?'Остановите сеанс для смены брокера.':enabled&&!$('target').selectedIndex?'Для публикации выберите MQTT в поле «Назначение».':''
}
async function brokerRequest(){
 if(!$('host').value.trim()||/[\s/@?#\\]/.test($('host').value)||socketWS()&&!/^\/[^?#\s]*$/.test($('wsPath').value))throw Error('Проверьте имя сервера и путь WebSocket')
 if(!root()||/[+#\0\r\n]|\/$|^\$/.test(root()))throw Error('Проверьте префикс топиков')
 for(const id of fieldIDs)if(!$(id).checkValidity())throw Error('Проверьте поле «'+$(id).parentElement.firstChild.textContent+'»')
 const Secrets={Password:$('password').value}
 if(secure())for(const id of ['CA','Cert','Key']){
 const file=$(id.toLowerCase()).files[0]
 if(file){if(file.size>200000)throw Error('Файл PEM больше 200 КБ');Secrets[id]=await file.text()}
 }
 return {MQTT:profile(),Secrets}
}
function setupBroker(){
 $('clientId').value=$('branch').value
 $('rootTopic').value='USEPI/SIM/'+$('branch').value
 try{const s=JSON.parse(localStorage.getItem('studio-broker'));if(s){for(const k of fieldIDs)if(typeof s[k]==='string')$(k).value=s[k];$('connection').selectedIndex=s.enabled?1:0;$('retain').checked=!!s.retain}}catch{}
 $('transport').onchange=()=>{$('port').value=({tcp:1883,ssl:8883,ws:8083,wss:8084})[$('transport').value];brokerView()}
 for(const id of ['connection','customBroker'])$(id).addEventListener('change',e=>{
 if(['host','port','transport','wsPath','username'].includes(e.target.id)){$('password').value='';for(const k of ['key','cert','ca'])$(k).value=''}
 $('probeResult').textContent=''
 brokerView();stats()
 })
 $('probe').onclick=async()=>{
 $('probe').disabled=true
 try{
 const data=await brokerRequest()
 $('probeResult').textContent='Подключение…'
 const r=await fetch('/check-broker',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)})
 if(!r.ok)throw Error(await r.text())
 $('probeResult').textContent='Подключено · без публикации'
 $('probeResult').className='good'
 }catch(e){$('probeResult').textContent=e.message;$('probeResult').className='amber'}
 finally{$('probe').disabled=false}
 }
 brokerView()
}
function saveProfile(){
 const p={enabled:$('connection').selectedIndex===1,retain:$('retain').checked}
 for(const id of fieldIDs)p[id]=$(id).value
 localStorage.setItem('studio-broker',JSON.stringify(p))
}

