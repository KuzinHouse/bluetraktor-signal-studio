const fs=require('fs'),assert=require('assert/strict')
require('./web/wasm_exec.js')
const root='http://127.0.0.1:8712'
async function get(path,body){
 const res=await fetch(root+path,body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{})
 assert(res.ok,path+' '+res.status);return res
}
async function test(){
 const go=new Go()
 const {instance}=await WebAssembly.instantiateStreaming(get('/preview.wasm'),go.importObject)
 go.run(instance)
 const matches=(await (await get('/catalog')).json()).filter(m=>m.title.startsWith('P-101A')||m.title.startsWith('HTS-001 · TE-10'))
 const modes=['eco','load','normal','pulse','thermal','drift','surge','vibration','unstable']
 for(const m of matches)for(const mode of modes){
 const data=JSON.parse(studioPreview(m.id,mode,3.21))
 const ref=await (await get('/preview?id='+encodeURIComponent(m.id)+'&mode='+mode+'&t=3.21')).json()
 assert.deepEqual(data.map(a=>a[0].value),ref.map(a=>a[0].value))
 }
 console.log('WASM + native',matches.length*modes.length)
 const manifest=await (await get('/manifest.webmanifest')).json()
 for(const icon of manifest.icons){const b=Buffer.from(await (await get(icon.src)).arrayBuffer());assert.equal(b.readUInt32BE(16)+'x'+b.readUInt32BE(20),icon.sizes)}
 const status=async()=>(await (await get('/status')).json()).run
 if(!process.argv.includes('--cycle'))return
 assert([undefined,'stopped'].includes((await status())?.state))
 await get('/start',{IDs:[matches.find(m=>m.title.startsWith('P-101A')).id],Live:false,Period:Number(process.argv.find(x=>x.startsWith('--period='))?.split('=')[1]||10),Mode:'normal',Cycle:[{Mode:'eco',Seconds:1},{Mode:'pulse',Seconds:1}],Prefix:'USEPI/SIM/check'})
 try{
 const seen=[]
 for(let i=0;i<25;i++){
 await new Promise(done=>setTimeout(done,105))
 const r=await status()
 if(seen.at(-1)!==r.activeMode){seen.push(r.activeMode);console.log(r.elapsedMs,r.activeMode,r.sent,r.missed)}
 }
 assert.deepEqual(seen.slice(0,3),['eco','pulse','eco'])
 }finally{await get('/stop',{})}
 await new Promise(done=>setTimeout(done,200));const r=await status();console.log(r.state,r.ticks,r.sent,r.missed,r.late);assert.equal(r.state,'stopped');assert.equal(r.missed,0)
}
test().then(()=>process.exit(0)).catch(e=>{console.error(e);process.exit(1)})

