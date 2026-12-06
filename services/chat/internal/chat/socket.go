package chat

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "net/http"
 "net/url"
 "strings"
 "sync"
 "time"

 "github.com/gorilla/websocket"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)

const maxSockets=24
const maxAccountSockets=3
type socketPool struct{
 slots chan struct{}
 mu sync.Mutex
 accounts map[string]int
 attempts *ratelimit.Limiter
 origins map[string]bool
}
func newSocketPool(origins []string)*socketPool{
 p:=&socketPool{slots:make(chan struct{},maxSockets),accounts:map[string]int{},attempts:ratelimit.New(10,time.Minute,10000),origins:map[string]bool{}}
 for _,origin:=range origins{p.origins[origin]=true}
 return p
}
// Browsers require an explicit origin allowlist; native clients may omit Origin.
func ParseOrigins(raw string)([]string,error){
 out:=[]string{}
 for _,value:=range strings.Split(raw,","){
  value=strings.TrimSpace(value);if value==""{continue}
  u,err:=url.Parse(value)
  if err!=nil||u==nil||(u.Scheme!="http"&&u.Scheme!="https")||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.Path!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""{return nil,ErrConflict}
  out=append(out,value)
 }
 return out,nil
}
func(p *socketPool) origin(r *http.Request)bool{
 values:=r.Header.Values("Origin")
 return len(values)==0||(len(values)==1&&p.origins[values[0]])
}
func(p *socketPool) claim(id string)bool{
 p.mu.Lock();defer p.mu.Unlock()
 if p.accounts[id]>=maxAccountSockets{return false}
 p.accounts[id]++;return true
}
func(p *socketPool) release(id string){
 p.mu.Lock();defer p.mu.Unlock()
 p.accounts[id]--;if p.accounts[id]==0{delete(p.accounts,id)}
}
type hello struct{
 Authorization string `json:"authorization"`
 After *int64 `json:"after"`
}
type socketEvent struct{
 Type string `json:"type"`
 Page *SyncPage `json:"page,omitempty"`
 Presence *PeerState `json:"presence,omitempty"`
 Error string `json:"error,omitempty"`
}
func writeEvent(c *websocket.Conn,v socketEvent)error{
 if err:=c.SetWriteDeadline(time.Now().Add(5*time.Second));err!=nil{return err}
 return c.WriteJSON(v)
}
func endSocket(c *websocket.Conn,code int,reason string){
 _=c.WriteControl(websocket.CloseMessage,websocket.FormatCloseMessage(code,reason),time.Now().Add(time.Second))
}
func(h *handler) socket(w http.ResponseWriter,r *http.Request){
 id:=r.PathValue("id")
 if !idPattern.MatchString(id){fail(w,404,"conversation_not_found");return}
 if !h.sockets.origin(r){fail(w,403,"origin_forbidden");return}
 if r.URL.RawQuery!=""{fail(w,400,"query_not_allowed");return}
 store,ok:=h.store.(syncStore);if !ok{fail(w,503,"storage_unavailable");return}
 select{case h.sockets.slots<-struct{}{}:defer func(){<-h.sockets.slots}();default:w.Header().Set("Retry-After","1");fail(w,429,"busy");return}
 upgrade:=websocket.Upgrader{HandshakeTimeout:3*time.Second,ReadBufferSize:1024,WriteBufferSize:4096,CheckOrigin:h.sockets.origin}
 c,err:=upgrade.Upgrade(w,r,nil);if err!=nil{return};defer c.Close()
 c.SetReadLimit(4096)
 _=c.SetReadDeadline(time.Now().Add(5*time.Second))
 kind,data,err:=c.ReadMessage()
 if err!=nil{return}
 var first hello
 d:=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields()
 if kind!=websocket.TextMessage||d.Decode(&first)!=nil||d.Decode(new(any))!=io.EOF||first.After==nil||*first.After<0||len(first.Authorization)>128{
  endSocket(c,websocket.ClosePolicyViolation,"invalid authentication");return
 }
 ctx,cancel:=context.WithTimeout(r.Context(),30*time.Minute);defer cancel()
 authenticate:=func()(string,bool){
  check,stop:=context.WithTimeout(ctx,3*time.Second);defer stop()
  a,err:=h.identity.Introspect(check,first.Authorization)
  return a.AccountID,err==nil&&idPattern.MatchString(a.AccountID)&&a.HasPermission("account.self")
 }
 actor,ok:=authenticate()
 if !ok{endSocket(c,websocket.ClosePolicyViolation,"invalid session");return}
 if ok,_:=h.sockets.attempts.Allow(actor,time.Now());!ok{endSocket(c,websocket.CloseTryAgainLater,"rate limited");return}
 if !h.sockets.claim(actor){endSocket(c,websocket.CloseTryAgainLater,"connection limit");return}
 defer h.sockets.release(actor)
 // Each poll revalidates the session, membership and bilateral blocks.
 // The database is the source of truth across processes and reconnects.
 after:=*first.After
 lastRead,lastPeerRead:=int64(-1),int64(-1)
 var sub *subscription
 defer func(){if sub!=nil{h.hub.leave(sub)}}()
 var previous PeerState
 var pending *bool
 poll:=func()bool{
  who,ok:=authenticate();if !ok||who!=actor{endSocket(c,websocket.ClosePolicyViolation,"session unavailable");return false}
  check,stop:=context.WithTimeout(ctx,3*time.Second);defer stop()
  v,err:=h.store.Get(check,id,actor)
  if err!=nil{endSocket(c,websocket.ClosePolicyViolation,"conversation unavailable");return false}
  rel,err:=h.social.Check(check,actor,[]string{v.PeerID});relationship,exists:=rel[v.PeerID]
  if err!=nil||!exists{endSocket(c,websocket.CloseTryAgainLater,"social unavailable");return false}
  if relationship.Blocked{endSocket(c,websocket.ClosePolicyViolation,"conversation unavailable");return false}
  page,err:=store.Sync(check,id,actor,after,50)
  if err!=nil{endSocket(c,websocket.ClosePolicyViolation,"sync unavailable");return false}
  if sub==nil{sub=h.hub.join(id,actor)}
  if pending!=nil{h.hub.typing(sub,*pending,time.Now());pending=nil}
  state:=h.hub.peer(sub,time.Now())
  if len(page.Items)>0||lastRead!=page.Conversation.ReadSeq||lastPeerRead!=page.Conversation.PeerReadSeq||state!=previous{
   if writeEvent(c,socketEvent{Type:"sync",Page:&page,Presence:&state})!=nil{return false}
   previous=state
   after=page.NextSeq;lastRead=page.Conversation.ReadSeq;lastPeerRead=page.Conversation.PeerReadSeq
  }
  return true
 }
 _=c.SetReadDeadline(time.Now().Add(40*time.Second))
 c.SetPongHandler(func(string)error{return c.SetReadDeadline(time.Now().Add(40*time.Second))})
 // Only typing commands are accepted after authentication; durable writes
 // still use REST. The reader coalesces transient input in a bounded channel.
 done:=make(chan struct{})
 commands:=make(chan bool,1)
 go func(){
  defer close(done);defer cancel()
  var last time.Time
  for{
   kind,data,err:=c.ReadMessage();if err!=nil{return}
   var cmd struct{Type string `json:"type"`;Active *bool `json:"active"`}
   d:=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields()
   if kind!=websocket.TextMessage||d.Decode(&cmd)!=nil||d.Decode(new(any))!=io.EOF||cmd.Type!="typing"||cmd.Active==nil{
    endSocket(c,websocket.ClosePolicyViolation,"invalid command");return
   }
   now:=time.Now()
   if !last.IsZero()&&now.Sub(last)<200*time.Millisecond{
    endSocket(c,websocket.ClosePolicyViolation,"typing rate exceeded");return
   }
   last=now
   select{case <-commands:default:}
   select{case commands<-*cmd.Active:case <-ctx.Done():return}
  }
 }()
 defer func(){c.Close();<-done}()
 if !poll(){return}
 // Wake on local committed writes or ephemeral changes, at most once per
 // two seconds per stream. Poll every three seconds even without wakeups
 // to recover remote writes and revalidate permissions.
 timer:=time.NewTimer(3*time.Second);defer timer.Stop()
 ping:=time.NewTicker(15*time.Second);defer ping.Stop()
 lastPoll:=time.Now()
 schedule:=func(){
  delay:=2*time.Second-time.Since(lastPoll)
  if delay<0{delay=0}
  timer.Reset(delay)
 }
 for{
  select{
  case <-ctx.Done():endSocket(c,websocket.CloseNormalClosure,"reconnect");return
  case <-sub.wake:schedule()
  case active:=<-commands:pending=&active;schedule()
  case <-timer.C:
   if !poll(){return}
   lastPoll=time.Now();timer.Reset(3*time.Second)
  case <-ping.C:if c.WriteControl(websocket.PingMessage,nil,time.Now().Add(3*time.Second))!=nil{return}
  }
 }
}
