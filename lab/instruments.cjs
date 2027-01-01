const fs=require('node:fs'),assert=require('node:assert/strict')
const {instrumentKind,instrumentSVG}=new Function("function meterSVG(){return '<svg></svg>'}\n"+fs.readFileSync('web/instruments.js','utf8')+"\nreturn {instrumentKind,instrumentSVG}")()
const models=JSON.parse(fs.readFileSync('catalog.json','utf8')),counts={}
for(const m of models){
 const kinds=m.signals.map((s,i)=>{
 const kind=instrumentKind(s,m),svg=instrumentSVG(kind,i)
 assert.ok(svg.startsWith('<svg')&&!/undefined|NaN/.test(svg),s.path)
 counts[kind]=(counts[kind]||0)+1
 if(s.unit==='h')assert.equal(kind,'hours')
 return kind
 })
 if(m.id==='6ac7f7fa7968b8ef5d20506a')assert.deepEqual(kinds,['pressure','pressure','flow','temp','vibration','pump','hours'])
}
assert.equal(new Set(models.flatMap(m=>m.signals.map(s=>s.path))).size,2117)
console.log(models.length,counts)


