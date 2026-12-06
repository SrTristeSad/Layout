package chat

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type Identity interface{
 Introspect(context.Context,string)(identityclient.Principal,error)
 AccountExists(context.Context,string)(bool,error)
}
type Social interface{Check(context.Context,string,[]string)(map[string]socialclient.Relation,error)}
type handler struct{store Store;identity Identity;social Social;limit,sends *ratelimit.Limiter;slots chan struct{};sockets *socketPool;hub *presenceHub}
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
func newID()(string,error){var b [16]byte;_,err:=rand.Read(b[:]);return hex.EncodeToString(b[:]),err}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func storeError(w http.ResponseWriter,err error){
 switch{
 case errors.Is(err,ErrMissing):fail(w,404,"conversation_not_found")
 case errors.Is(err,ErrConflict):fail(w,409,"client_id_conflict")
 case errors.Is(err,ErrRead):fail(w,400,"invalid_read_position")
 default:fail(w,503,"storage_unavailable")
 }
}
func limited(w http.ResponseWriter,retry time.Duration){w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited")}
type action func(http.ResponseWriter,*http.Request,string)
func(h *handler) protected(next action)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
  ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel()
  select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.Header().Set("Retry-After","1");fail(w,429,"busy");return}
  r=r.WithContext(ctx)
  a,err:=h.identity.Introspect(ctx,r.Header.Get("Authorization"))
  if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
  if err!=nil{fail(w,503,"identity_unavailable");return}
  if !idPattern.MatchString(a.AccountID)||!a.HasPermission("account.self"){fail(w,403,"forbidden");return}
  if ok,retry:=h.limit.Allow(a.AccountID,time.Now());!ok{limited(w,retry);return}
  if id:=r.PathValue("id");id!=""&&!idPattern.MatchString(id){fail(w,404,"conversation_not_found");return}
  next(w,r,a.AccountID)
 }
}
func New(store Store,identity Identity,social Social)http.Handler{return NewWithOrigins(store,identity,social,nil)}
func NewWithOrigins(store Store,identity Identity,social Social,origins []string)http.Handler{
 h:=&handler{store:store,identity:identity,social:social,limit:ratelimit.New(120,time.Minute,10000),sends:ratelimit.New(30,time.Minute,10000),slots:make(chan struct{},32),sockets:newSocketPool(origins),hub:newPresenceHub()}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"chat","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"chat","status":"ok"})})
 for pattern,fn:=range map[string]action{
  "POST /conversations":h.create,"GET /conversations":h.list,
  "GET /conversations/{id}":h.get,
  "POST /conversations/{id}/messages":h.send,
  "GET /conversations/{id}/messages":h.history,
  "PUT /conversations/{id}/read":h.readPosition,"GET /conversations/{id}/sync":h.syncMessages,
 }{method,path,_:=strings.Cut(pattern," ");mux.HandleFunc(method+" /internal/v1"+path,h.protected(fn))}
 mux.HandleFunc("GET /internal/v1/conversations/{id}/stream",h.socket)
 return mux
}
func decode(w http.ResponseWriter,r *http.Request,out any)bool{
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return false}
 r.Body=http.MaxBytesReader(w,r.Body,32768)
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(out)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false};return true
}
func validBody(s string)bool{
 if strings.TrimSpace(s)==""||!utf8.ValidString(s)||utf8.RuneCountInString(s)>4000{return false}
 for _,r:=range s{if unicode.IsControl(r)&&r!='\n'&&r!='\t'{return false}}
 return true
}
// Check both directions of blocks for any new interaction. Historical
// messages remain accessible to their original participants.
func(h *handler) canInteract(w http.ResponseWriter,r *http.Request,actor,peer string,checkAccount bool)bool{
 if checkAccount{
  exists,err:=h.identity.AccountExists(r.Context(),peer);if err!=nil{fail(w,503,"identity_unavailable");return false}
  if !exists{fail(w,404,"account_not_found");return false}
 }
 rel,err:=h.social.Check(r.Context(),actor,[]string{peer});v,ok:=rel[peer]
 if err!=nil||!ok{fail(w,503,"social_unavailable");return false}
 if v.Blocked{fail(w,409,"conversation_unavailable");return false}
 return true
}
func(h *handler) create(w http.ResponseWriter,r *http.Request,actor string){
 var in struct{PeerID string `json:"peer_id"`}
 if !decode(w,r,&in){return}
 if !idPattern.MatchString(in.PeerID)||in.PeerID==actor{fail(w,400,"invalid_peer");return}
 if ok,retry:=h.sends.Allow(actor,time.Now());!ok{limited(w,retry);return}
 if !h.canInteract(w,r,actor,in.PeerID,true){return}
 id,err:=newID();if err!=nil{fail(w,500,"internal_error");return}
 v,err:=h.store.Create(r.Context(),id,actor,in.PeerID);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func(h *handler) get(w http.ResponseWriter,r *http.Request,actor string){
 v,err:=h.store.Get(r.Context(),r.PathValue("id"),actor);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func query(w http.ResponseWriter,r *http.Request,cursor string)(url.Values,int,bool){
 q,err:=url.ParseQuery(r.URL.RawQuery)
 if err!=nil||len(q["limit"])>1||len(q[cursor])>1{fail(w,400,"invalid_query");return nil,0,false}
 n:=20
 if raw:=q.Get("limit");raw!=""{v,e:=strconv.Atoi(raw);if e!=nil||v<1||v>50{fail(w,400,"invalid_limit");return nil,0,false};n=v}
 return q,n,true
}
func(h *handler) list(w http.ResponseWriter,r *http.Request,actor string){
 q,limit,ok:=query(w,r,"after");if !ok{return};after:=q.Get("after")
 if after!=""&&!idPattern.MatchString(after){fail(w,400,"invalid_cursor");return}
 items,err:=h.store.List(r.Context(),actor,after,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].ID}
 if items==nil{items=[]Conversation{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
func(h *handler) send(w http.ResponseWriter,r *http.Request,actor string){
 id:=r.PathValue("id");v,err:=h.store.Get(r.Context(),id,actor);if err!=nil{storeError(w,err);return}
 var in struct{ClientID string `json:"client_id"`;Body string `json:"body"`}
 if !decode(w,r,&in){return}
 if !idPattern.MatchString(in.ClientID)||!validBody(in.Body){fail(w,400,"invalid_message");return}
 if ok,retry:=h.sends.Allow(actor,time.Now());!ok{limited(w,retry);return}
 if !h.canInteract(w,r,actor,v.PeerID,true){return}
 msg,err:=h.store.Send(r.Context(),id,actor,in.ClientID,in.Body);if err!=nil{storeError(w,err);return}
 h.hub.notify(id)
 httpkit.JSON(w,200,msg)
}
func(h *handler) history(w http.ResponseWriter,r *http.Request,actor string){
 q,limit,ok:=query(w,r,"before");if !ok{return}
 var before int64
 if raw:=q.Get("before");raw!=""{v,e:=strconv.ParseInt(raw,10,64);if e!=nil||v<1{fail(w,400,"invalid_cursor");return};before=v}
 items,err:=h.store.History(r.Context(),r.PathValue("id"),actor,before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if items==nil{items=[]Message{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
func(h *handler) readPosition(w http.ResponseWriter,r *http.Request,actor string){
 id:=r.PathValue("id");v,err:=h.store.Get(r.Context(),id,actor);if err!=nil{storeError(w,err);return}
 var in struct{Seq *int64 `json:"seq"`}
 if !decode(w,r,&in){return}
 if in.Seq==nil||*in.Seq<0||*in.Seq>v.LastSeq{fail(w,400,"invalid_read_position");return}
 if !h.canInteract(w,r,actor,v.PeerID,false){return}
 v,err=h.store.Read(r.Context(),id,actor,*in.Seq);if err!=nil{storeError(w,err);return}
 h.hub.notify(id)
 httpkit.JSON(w,200,v)
}
