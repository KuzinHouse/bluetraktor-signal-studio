const key='studio-__VERSION__'
const files=['/','/catalog','/manifest.webmanifest','/app.js','/opc.js','/opc.css','/library.js','/library.css','/actions.js','/broker.js','/instruments.js','/studio.css','/wasm_exec.js','/preview.wasm','/192.png','/512.png','/180.png','/mask.png']
self.oninstall=e=>e.waitUntil(caches.open(key).then(c=>c.addAll(files.map(f=>new Request(f,{cache:'reload'})))))
self.onmessage=e=>{if(e.data==='activate')e.waitUntil(self.skipWaiting())}
self.onactivate=e=>e.waitUntil((async()=>{
 for(const k of await caches.keys())if(k.startsWith('studio-')&&k!==key)await caches.delete(k)
 await self.clients.claim()
})())
self.onfetch=e=>{
 const r=e.request,u=new URL(r.url)
 if(r.method!=='GET'||u.origin!==location.origin||!files.includes(u.pathname))return
 e.respondWith(caches.open(key).then(async c=>await c.match(u.pathname)||fetch(r)))
}
