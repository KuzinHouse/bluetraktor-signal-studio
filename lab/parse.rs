//! Socket-level cross-check with BlueTraktor Historian's USEPI input parser.
//! No writes to the archive or production services.
use bluetraktor_historian::usepi::{valid_topic,discovery_payload};
use std::{collections::{HashMap,HashSet},net::TcpStream,io::{self,BufReader,Read,Write,BufRead},thread,time::{Duration,Instant}};
fn field(b:&mut Vec<u8>,text:&str){b.extend((text.len() as u16).to_be_bytes());b.extend(text.as_bytes())}
fn send(s:&mut TcpStream,kind:u8,b:&[u8]){
 let mut data=vec![kind];let mut n=b.len();
 loop{let v=(n%128) as u8;n/=128;data.push(if n>0 {v|128}else{v});if n==0{break}}
 data.extend(b);s.write_all(&data).unwrap()
}
fn read(s:&mut BufReader<TcpStream>,kind:u8,packet:&mut Vec<u8>){
 let mut b=[0];s.read_exact(&mut b).unwrap();assert_eq!(b[0],kind);
 let mut n=0usize;
 for k in 0..4{s.read_exact(&mut b).unwrap();n|=((b[0]&127)as usize)<<(7*k);if b[0]<128{break}}
 assert!(n<1048576);packet.resize(n,0);s.read_exact(packet).unwrap()
}
fn main(){
 let ticks:usize=if std::env::var("SG_CYCLE_TEST").as_deref()==Ok("1"){1000}else{100};
 // Optional, disjoint CPU ranges for the isolated publisher, broker and parser.
 if let Ok(cpus)=std::env::var("SG_RX_CPUS"){
  let status=std::process::Command::new("taskset").args(["-pc",&cpus,&std::process::id().to_string()]).stdout(std::process::Stdio::null()).status().unwrap();
  assert!(status.success());
 }
 let port:u16=std::env::args().nth(1).unwrap().parse().unwrap();
 let readers=if std::env::var("SG_READERS").as_deref()==Ok("8"){8}else{4};
 let mut partitions:Vec<Vec<String>>=vec![vec![];readers];
 for (i,line) in io::stdin().lock().lines().enumerate(){
  let key=line.unwrap();assert!(key.starts_with("USEPI/SIM/lab")&&valid_topic(&key));partitions[i%readers].push(key)
 }
 // Anchor UTC once. Use monotonic time for every packet and frame.
 let start=Instant::now();
 let utc_us=std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).unwrap().as_micros() as i64;
 let mut handles=vec![];
 for (idx,paths) in partitions.into_iter().enumerate(){
  let c=TcpStream::connect(("127.0.0.1",port)).unwrap();
  c.set_read_timeout(Some(Duration::from_secs(20))).unwrap();
  let mut s=BufReader::with_capacity(262144,c);
  let mut init=b"\0\x04MQTT\x04\x02\0\0".to_vec();
  field(&mut init,&format!("usepi-{idx}"));send(s.get_mut(),16,&init);
  let mut pkt=Vec::with_capacity(2048);
  read(&mut s,32,&mut pkt);assert_eq!(pkt,[0,0]);
  let mut sub=vec![0,1];
  for path in &paths{field(&mut sub,path);sub.push(0)}
  send(s.get_mut(),130,&sub);read(&mut s,144,&mut pkt);assert_eq!(pkt.len(),paths.len()+2);assert_eq!(&pkt[..2],&[0,1]);assert!(pkt[2..].iter().all(|x|*x==0));
  handles.push(thread::spawn(move||{
   let mut audit=std::env::var_os("SG_AUDIT_DIR").map(|dir|{
    let path=std::path::PathBuf::from(dir).join(format!("reader-{idx}.bin"));
    io::BufWriter::with_capacity(262144,std::fs::File::create_new(path).unwrap())
   });
   // Each subscriber retains a shared timeline and an independent cursor per topic.
   let mut timeline=vec![[0u8;24];ticks];
   let mut times:HashMap<_,(usize,Option<Instant>)>=paths.into_iter().map(|s|(s,(0,None))).collect();
   let mut ends=vec![start;ticks];let mut max_gap=Duration::ZERO;let mut probes=vec![];let mut first=None;let mut last=Instant::now();
   for _ in 0..times.len()*ticks{
    read(&mut s,48,&mut pkt);
    let n=2+u16::from_be_bytes([pkt[0],pkt[1]]) as usize;
    let topic=std::str::from_utf8(&pkt[2..n]).unwrap();
    let data=discovery_payload(&pkt[n..]).unwrap().expect("not USEPI");
    let rows=data.as_array().unwrap();
    assert!(rows[0]["@id"].is_string()&&!rows[0]["value"].is_null());
    let ts=rows[0]["sourceTimestamp"].as_str().or_else(||rows.iter().find(|r|r["@id"]=="timestamp")?["value"].as_str()).unwrap();
    let (stamps,arrival)=times.get_mut(topic).unwrap();
    if let Some(w)=audit.as_mut(){
     w.write_all(&(pkt.len() as u32).to_be_bytes()).unwrap();
     w.write_all(&pkt).unwrap();
    }
    if topic.ends_with("/P-101A/measurement/suctionPressure") && *stamps%100==50 {
     probes.push((*stamps,rows[0]["value"].as_f64().unwrap()));
    }
    let sample:&[u8;24]=ts.as_bytes().try_into().unwrap();
    let entry=&mut timeline[*stamps];
    if entry[0]==0 {*entry=*sample;}else{assert_eq!(*entry,*sample);}
    *stamps+=1;
    last=Instant::now();ends[*stamps-1]=last;first.get_or_insert(last);if let Some(prev)=arrival.replace(last){max_gap=max_gap.max(last-prev);}
   }
   if let Some(w)=audit.as_mut(){w.flush().unwrap();}
   (times,first.unwrap(),last,max_gap,probes,ends,timeline)
  }))
 }
 println!("READY");io::stdout().flush().unwrap();
 let mut max_gap=Duration::ZERO;let mut left=None;let mut right=None;
 let mut complete=vec![start;ticks];let mut sequence=vec![];let mut seen=HashSet::new();
 for h in handles{
  let (map,a,z,gap,probes,ends,timeline)=h.join().unwrap();
  for (end,t) in complete.iter_mut().zip(ends){*end=(*end).max(t);}
  for (tick,value) in probes{println!("PROBE {tick} {value}");}max_gap=max_gap.max(gap);
  left=Some(std::cmp::min(left.unwrap_or(a),a));right=Some(std::cmp::max(right.unwrap_or(z),z));
  for (k,(v,_)) in map{
   assert!(seen.insert(k));assert_eq!(v,ticks);
  }
  if sequence.is_empty(){sequence=timeline}else{assert_eq!(timeline,sequence)}
 }
 println!("maxArrivalGapUs={}",max_gap.as_micros());let window=right.unwrap()-left.unwrap();
 let ms=|bytes:&[u8;24]|->i32 {let t=std::str::from_utf8(bytes).unwrap();t[11..13].parse::<i32>().unwrap()*3600000+t[14..16].parse::<i32>().unwrap()*60000+t[17..19].parse::<i32>().unwrap()*1000+t[20..23].parse::<i32>().unwrap()};
 let mut delays=Vec::with_capacity(ticks);
 for (t,stamp) in complete.iter().zip(sequence.iter()){
  let received=utc_us+t.duration_since(start).as_micros() as i64;
  let offset=(received-ms(stamp) as i64*1000+43200000000).rem_euclid(86400000000)-43200000000;
  delays.push(offset);
 }
 let late=delays.iter().filter(|&&d|d>=10000).count();
 delays.sort_unstable();
 println!("RX frames={} lateFrames={} minUs={} medianUs={} p99Us={} maxUs={}",ticks,late,delays[0],delays[ticks/2],delays[ticks*99/100],delays[ticks-1]);
 let gaps=sequence.windows(2).filter(|w|(ms(&w[1])-ms(&w[0])).rem_euclid(86400000)!=10).count();
 println!("BlueTraktor Historian USEPI discovery_payload topics={} messages={} steps={} invalidIntervals={} first={} last={} windowUs={}",seen.len(),seen.len()*ticks,sequence.len(),gaps,std::str::from_utf8(&sequence[0]).unwrap(),std::str::from_utf8(sequence.last().unwrap()).unwrap(),window.as_micros());
 assert_eq!(seen.len(),2117);assert_eq!(gaps,0);assert!(window<=Duration::from_millis(10*ticks as u64))
}
