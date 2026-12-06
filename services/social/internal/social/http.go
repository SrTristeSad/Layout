package social

import (
 "context"
 "encoding/hex"
 "errors"
 "net/http"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type Identity interface{
 Introspect(context.Context,string)(identityclient.Principal,error)
 AccountExists(context.Context,string)(bool,error)
}
type handler struct{store Store; identity Identity; limit *ratelimit.Limiter}
func validID(id string)bool{raw,err:=hex.DecodeString(id);return err==nil&&len(raw)==16&&hex.EncodeToString(raw)==id}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
type action func(http.ResponseWriter,*http.Request,string)
func(h *handler) protected(next action)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
  a,err:=h.identity.Introspect(r.Context(),r.Header.Get("Authorization"))
  if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
  if err!=nil{fail(w,503,"identity_unavailable");return}
  if !validID(a.AccountID)||!a.HasPermission("account.self"){fail(w,403,"forbidden");return}
  if ok,retry:=h.limit.Allow(a.AccountID,time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return}
  next(w,r,a.AccountID)
 }
}
func New(store Store,id Identity)http.Handler{return NewWithAccess(store,id,nil)}
func NewWithAccess(store Store,id Identity,keys *serviceauth.Keyring)http.Handler{
 h:=&handler{store:store,identity:id,limit:ratelimit.New(60,time.Minute,10000)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"social","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"social","status":"ok"})})
 for _,op:=range []string{"follow","unfollow","friend-request","friend-accept","friend-decline","friend-remove","block","unblock"}{
  mux.HandleFunc("POST /internal/v1/relationships/{id}/"+op,h.protected(func(w http.ResponseWriter,r *http.Request,actor string){h.change(w,r,actor,op)}))
 }
 mux.HandleFunc("GET /internal/v1/relationships/{id}",h.protected(h.state))
 mux.HandleFunc("GET /internal/v1/connections/{kind}",h.protected(h.list))
 mux.HandleFunc("GET /internal/v1/counts",h.protected(func(w http.ResponseWriter,r *http.Request,actor string){
  c,err:=store.Counts(r.Context(),actor);if err!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,c)
 }))
 registerAccess(mux,store,keys)
 registerFeed(mux,store,keys)
 return mux
}
func targetID(w http.ResponseWriter,r *http.Request,actor string)(string,bool){
 id:=r.PathValue("id");if !validID(id)||id==actor{fail(w,400,"invalid_target");return "",false};return id,true
}
func(h *handler) change(w http.ResponseWriter,r *http.Request,actor,op string){
 id,ok:=targetID(w,r,actor);if !ok{return}
 // Only operations that establish new relationships require a current target.
 // Removal remains possible for stale references after account deletion.
 if op=="follow"||op=="friend-request"||op=="block"{
  exists,err:=h.identity.AccountExists(r.Context(),id);if err!=nil{fail(w,503,"identity_unavailable");return}
  if !exists{fail(w,404,"account_not_found");return}
 }
 err:=h.store.Change(r.Context(),actor,id,op)
 if errors.Is(err,ErrBlocked){fail(w,409,"relationship_unavailable");return}
 if errors.Is(err,ErrState){fail(w,409,"invalid_relationship_state");return}
 if err!=nil{fail(w,503,"storage_unavailable");return}
 w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
}
func(h *handler) state(w http.ResponseWriter,r *http.Request,actor string){
 id,ok:=targetID(w,r,actor);if !ok{return}
 v,err:=h.store.State(r.Context(),actor,id);if err!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,v)
}
func(h *handler) list(w http.ResponseWriter,r *http.Request,actor string){
 kind:=r.PathValue("kind")
 switch kind{case "followers","following","friends","incoming","outgoing","blocks":default:fail(w,404,"unknown_connection_type");return}
 q:=r.URL.Query();after:=q.Get("after");limit:=20
 if after!=""&&!validID(after){fail(w,400,"invalid_cursor");return}
 if raw:=q.Get("limit");raw!=""{n,err:=strconv.Atoi(raw);if err!=nil||n<1||n>50{fail(w,400,"invalid_limit");return};limit=n}
 items,err:=h.store.List(r.Context(),actor,kind,after,limit+1);if err!=nil{fail(w,503,"storage_unavailable");return}
 cursor:="";if len(items)>limit{items=items[:limit];cursor=items[len(items)-1]};if items==nil{items=[]string{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":cursor})
}
