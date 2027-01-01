// Isolated MQTT 3.1.1 fixture for Signal Studio. One publisher OR one
// subscriber per connection. Exact filters, clean sessions, QoS 0 only.
// No external listener, persistence, retained messages, or topic rewriting.
#include <arpa/inet.h>
#include <sys/epoll.h>
#include <sys/un.h>
#include <poll.h>
#include <netinet/tcp.h>
#include <unistd.h>
#include <signal.h>
#include <array>
#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <memory>
#include <mutex>
#include <shared_mutex>
#include <string>
#include <string_view>
#include <thread>
#include <unordered_map>
#include <vector>
using namespace std;
using Bytes=vector<unsigned char>;
static void check(bool ok){if(!ok){perror("lab MQTT");exit(2);}}
struct Stream {
 int fd;
 bool active=false;
 Bytes pending;
 string cachedTopic;unsigned cachedGeneration=0;vector<weak_ptr<Stream>> cachedTargets;
 mutex writing;
 explicit Stream(int socket):fd(socket){pending.reserve(2048);}
 ~Stream(){close(fd);}
 void sendAll(const unsigned char* p,size_t n){
  lock_guard lock(writing);
  while(n){auto w=send(fd,p,n,MSG_NOSIGNAL);check(w>0);p+=w;n-=w;}
 }
};
using Peer=shared_ptr<Stream>;
struct Hash {
 using is_transparent=void;
 size_t operator()(string_view s)const{return hash<string_view>{}(s);}
};
static shared_mutex accessRoutes;
static unordered_map<string,vector<weak_ptr<Stream>>,Hash,equal_to<>> routes;
static atomic<unsigned> connections{},filters{};
static void sendPacket(Stream& s,int kind,Bytes& payload){
 Bytes pkt{(unsigned char)kind};size_t len=payload.size();
 do{unsigned char part=len%128;len/=128;pkt.push_back(part|(len?128:0));}while(len);
 pkt.insert(pkt.end(),payload.begin(),payload.end());
 s.sendAll(pkt.data(),pkt.size());
}
struct Queue {Peer sub;Bytes data;};
struct alignas(64) Worker {
 atomic<unsigned> publications{},deliveries{};
 int ep=epoll_create1(EPOLL_CLOEXEC);
 unordered_map<int,Peer> clients;
 unordered_map<Stream*,Queue> out;
 void attach(int fd){
  epoll_event ev{};ev.events=EPOLLIN;ev.data.fd=fd;
  check(epoll_ctl(ep,EPOLL_CTL_ADD,fd,&ev)==0);
 }
 bool packet(Peer &s,const unsigned char *start,const unsigned char *p,const unsigned char *end){
  if(*start==16){
   check(!s->active && end-p>=12 && !memcmp(p,"\0\4MQTT\4",7) && p[7]==2);
   s->active=true;connections++;
   Bytes ack{0,0};sendPacket(*s,32,ack);return true;
  }
  check(s->active);
  if(*start==224)return false;
  if(*start==192){Bytes empty;sendPacket(*s,208,empty);return true;}
  check(end-p>=2);
  if(*start==130){
   Bytes ack{p[0],p[1]};p+=2;
   unique_lock lock(accessRoutes);
   while(p<end){
    check(end-p>=3);unsigned n=p[0]*256+p[1];p+=2;check(n>0&&end-p>n);
    string key((const char*)p,n);p+=n;
    check(*p++==0 && key.find_first_of("+#")==string::npos);
    routes[key].push_back(s);ack.push_back(0);filters++;
   }
   sendPacket(*s,144,ack);return true;
  }
  check(*start==48);
  unsigned n=p[0]*256+p[1];p+=2;check(n&&end-p>=n);
  string_view topic((const char*)p,n);
  publications.fetch_add(1,memory_order_relaxed);
  // A connection normally publishes a single topic. Invalidate the
  // worker-local lookup whenever an exact subscription is added.
  if(s->cachedTopic!=topic || s->cachedGeneration!=filters.load()){
   shared_lock lock(accessRoutes);
   auto it=routes.find(topic);
   s->cachedTopic=topic;s->cachedGeneration=filters.load();
   s->cachedTargets.clear();
   if(it!=routes.end())s->cachedTargets=it->second;
  }
  for(auto &w:s->cachedTargets) if(auto sub=w.lock()){
   auto &q=out[sub.get()];q.sub=sub;
   q.data.insert(q.data.end(),start,end);
   deliveries.fetch_add(1,memory_order_relaxed);
  }
  return true;
 }
 bool readPeer(Peer &peer){
  unsigned char bytes[65536];
  ssize_t n=recv(peer->fd,bytes,sizeof bytes,MSG_DONTWAIT);
  if(n<=0)return n<0&&(errno==EAGAIN||errno==EINTR);
  auto &buf=peer->pending;
  // A complete single PUBLISH needs no per-peer reassembly.
  if (buf.empty() && n>=4 && bytes[0]==48 && (bytes[1]&128) && !(bytes[2]&128)){
   size_t len=(bytes[1]&127)+size_t(bytes[2])*128;
   if(len+3==size_t(n))return packet(peer,bytes,bytes+3,bytes+n);
  }
  buf.insert(buf.end(),bytes,bytes+n);
  size_t pos=0;
  while(buf.size()-pos>=2){
   size_t j=pos+1,len=0,shift=0;
   for(;;){
    if(j==buf.size())goto partial;
    check(shift<=21);
    auto x=buf[j++];len|=size_t(x&127)<<shift;
    if(!(x&128))break;
    shift+=7;
   }
   check(len<=1048576);
   if(buf.size()-j<len)break;
   if(!packet(peer,buf.data()+pos,buf.data()+j,buf.data()+j+len))return false;
   pos=j+len;
  }
  partial:buf.erase(buf.begin(),buf.begin()+pos);return true;
 }
 void run(){
  epoll_event events[512];
  for(;;){
   int n=epoll_wait(ep,events,512,-1);if(n<0&&errno==EINTR)continue;check(n>0);
   // Coalesce a burst across publishers before dispatch. Keep MQTT packet boundaries.
   if(connections.load()>128 && publications.load() && n<64){
     usleep(80);
     n=epoll_wait(ep,events,512,0);
     if(n<=0)continue;
   }
   for(int i=0;i<n;i++){
    int fd=events[i].data.fd;
    auto &s=clients[fd];if(!s)s=make_shared<Stream>(fd);
    if(!readPeer(s)){epoll_ctl(ep,EPOLL_CTL_DEL,fd,nullptr);clients.erase(fd);}
   }
   for(auto &[_,q]:out)if(q.sub){
    q.sub->sendAll(q.data.data(),q.data.size());q.data.clear();q.sub.reset();
   }
  }
 }
};
int main(){
 alarm(150);
 int fd=socket(AF_INET,SOCK_STREAM,0);
 sockaddr_in a{};a.sin_family=AF_INET;a.sin_addr.s_addr=htonl(INADDR_LOOPBACK);
 check(bind(fd,(sockaddr*)&a,sizeof a)==0 && listen(fd,256)==0);
 socklen_t l=sizeof a;check(getsockname(fd,(sockaddr*)&a,&l)==0);
 int local=-1;
 if(auto path=getenv("SG_FIXTURE_SOCKET")){
  sockaddr_un u{};u.sun_family=AF_UNIX;
  check(strlen(path)<sizeof u.sun_path);
  strcpy(u.sun_path,path);
  local=socket(AF_UNIX,SOCK_STREAM,0);
  check(bind(local,(sockaddr*)&u,sizeof u)==0 && listen(local,256)==0);
 }
 static array<Worker,4> workers;
 for(auto &w:workers)thread(&Worker::run,&w).detach();
 thread([]{getchar();unsigned rx=0,tx=0;for(auto &w:workers){rx+=w.publications.load();tx+=w.deliveries.load();}fprintf(stderr,"connections=%u filters=%u inbound=%u outbound=%u\n",connections.load(),filters.load(),rx,tx);_Exit(0);}).detach();
 printf("%d\n",ntohs(a.sin_port));fflush(stdout);
 size_t i=0;
 for(;;){
  pollfd s[2]={{fd,POLLIN,0},{local,POLLIN,0}};
  check(poll(s,2,-1)>0);
  int listener=s[0].revents&POLLIN ? fd : local;
  int c=accept(listener,nullptr,nullptr);check(c>=0);
  int yes=1;if(listener==fd)setsockopt(c,IPPROTO_TCP,TCP_NODELAY,&yes,sizeof yes);
  workers[i++%workers.size()].attach(c);
 }
}
