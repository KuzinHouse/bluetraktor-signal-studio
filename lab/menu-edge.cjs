const fs=require('node:fs'),assert=require('node:assert/strict')
const js=fs.readFileSync('web/actions.js','utf8')
const fit=new Function(js.slice(js.indexOf('function fitMenu'),js.indexOf('function positionMenu'))+';return fitMenu')()
let checks=0
for(const start of [0,10.5,101])for(const span of [170,280,320,375,624,685,982,1920]){
 for(const length of [145,249,342,440]){
  const size=Math.min(span-16,length)
  for(let pt=-30;pt<span+50;pt++){
   const pos=fit(pt+start,start,span,size)
   assert(pos>=start+8&&pos+size<=start+span-8)
   checks++
  }
 }
}
console.log(checks,'menu bounds passed')
