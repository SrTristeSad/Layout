package notifications

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "slices"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type Auth interface{Introspect(context.Context,string)(identityclient.Principal,error)}
type Social interface{Check(context.Context,string,[]string)(map[string]socialclient.Relation,error);BlockedPeers(context.Context,string)([]string,error)}
type filteredStore interface{IngestFiltered(context.Context,string,notificationkit.Event,bool)error;ListVisible(context.Context,string,int64,int,bool,[]string)([]Item,error);CountVisible(context.Context,string,[]string)(int64,error)}
type handler struct{store Store;social Social;auth Auth;keys *serviceauth.Keyring;limit,ingest *ratelimit.Limiter}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func errResponse(w http.ResponseWriter,err error){if errors.Is(err,ErrMissing){fail(w,404,"not_found")}else if errors.Is(err,ErrConflict){fail(w,409,"event_conflict")}else{fail(w,503,"storage_unavailable")}}
type action func(http.ResponseWriter,*http.Request,string)
func(h *handler) protected(fn action)http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel();r=r.WithContext(ctx)
 p,err:=h.auth.Introspect(ctx,r.Header.Get("Authorization"))
 if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
 if err!=nil{fail(w,503,"identity_unavailable");return}
 if !notificationkit.ID.MatchString(p.AccountID)||!p.HasPermission("account.self"){fail(w,403,"forbidden");return}
 if ok,_:=h.limit.Allow(p.AccountID,time.Now());!ok{fail(w,429,"rate_limited");return}
 fn(w,r,p.AccountID)
}}
func New(store Store,auth Auth,keys *serviceauth.Keyring)http.Handler{return NewWithSocial(store,auth,keys,nil)}
func NewWithSocial(store Store,auth Auth,keys *serviceauth.Keyring,social Social)http.Handler{
 h:=&handler{store:store,social:social,auth:auth,keys:keys,limit:ratelimit.New(60,time.Minute,10000),ingest:ratelimit.New(2400,time.Minute,4)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"notifications","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"notifications","status":"ok"})})
 mux.HandleFunc("POST /internal/v1/events",h.event)
 mux.HandleFunc("GET /internal/v1/items",h.protected(h.list))
 mux.HandleFunc("GET /internal/v1/unread-count",h.protected(h.count))
 mux.HandleFunc("PUT /internal/v1/items/{seq}/read",h.protected(h.read))
 mux.HandleFunc("PUT /internal/v1/read-all",h.protected(h.readAll))
 mux.HandleFunc("GET /internal/v1/preferences",h.protected(h.preferences))
 mux.HandleFunc("PUT /internal/v1/preferences/{kind}",h.protected(h.setPreference))
 return mux
}
func decode(w http.ResponseWriter,r *http.Request,out any)bool{
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return false}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));d.DisallowUnknownFields()
 if d.Decode(out)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false};return true
}
func(h *handler) event(w http.ResponseWriter,r *http.Request){
 source,ok:=h.keys.Authenticate(r)
 if !ok||(source!="chat"&&source!="posts"&&source!="social"&&source!="moderation"){fail(w,403,"service_forbidden");return}
 if ok,_:=h.ingest.Allow(source,time.Now());!ok{fail(w,429,"rate_limited");return}
 var e notificationkit.Event;if !decode(w,r,&e){return}
 if !e.Valid(source){fail(w,400,"invalid_event");return}
 var err error
 if h.social!=nil&&source!="moderation"{
  ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second);defer cancel()
  rel,e2:=h.social.Check(ctx,e.Recipient,[]string{e.Actor});v,ok:=rel[e.Actor]
  if e2!=nil||!ok{fail(w,503,"social_unavailable");return}
  s,ok:=h.store.(filteredStore);if !ok{fail(w,503,"storage_unavailable");return}
  err=s.IngestFiltered(ctx,source,e,v.Blocked)
 }else{err=h.store.Ingest(r.Context(),source,e)}
 if err!=nil{errResponse(w,err);return}
 w.WriteHeader(204)
}
func(h *handler) list(w http.ResponseWriter,r *http.Request,owner string){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["before"])>1||len(q["limit"])>1||len(q["unread"])>1{fail(w,400,"invalid_query");return}
 var before int64;limit:=20;unread:=false
 if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return}}
 if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return}}
 if raw:=q.Get("unread");raw!=""{if raw!="true"&&raw!="false"{fail(w,400,"invalid_filter");return};unread=raw=="true"}
 var items []Item
 if h.social!=nil{
  peers,e:=h.social.BlockedPeers(r.Context(),owner);if e!=nil{fail(w,503,"social_unavailable");return}
  s,ok:=h.store.(filteredStore);if !ok{fail(w,503,"storage_unavailable");return}
  items,err=s.ListVisible(r.Context(),owner,before,limit+1,unread,peers)
 }else{items,err=h.store.List(r.Context(),owner,before,limit+1,unread)}
 if err!=nil{errResponse(w,err);return}
 cursor:="";if len(items)>limit{items=items[:limit];cursor=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if items==nil{items=[]Item{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":cursor})
}
func(h *handler) count(w http.ResponseWriter,r *http.Request,owner string){
 var n int64;var err error
 if h.social!=nil{
  peers,e:=h.social.BlockedPeers(r.Context(),owner);if e!=nil{fail(w,503,"social_unavailable");return}
  s,ok:=h.store.(filteredStore);if !ok{fail(w,503,"storage_unavailable");return}
  n,err=s.CountVisible(r.Context(),owner,peers)
 }else{n,err=h.store.Count(r.Context(),owner)}
 if err!=nil{errResponse(w,err);return};httpkit.JSON(w,200,map[string]int64{"unread":n})
}
func(h *handler) read(w http.ResponseWriter,r *http.Request,owner string){
 seq,err:=strconv.ParseInt(r.PathValue("seq"),10,64);if err!=nil||seq<1{fail(w,404,"not_found");return}
 if err=h.store.Read(r.Context(),owner,seq);err!=nil{errResponse(w,err);return};w.WriteHeader(204)
}
func(h *handler) readAll(w http.ResponseWriter,r *http.Request,owner string){
 var in struct{Through int64 `json:"through"`};if !decode(w,r,&in){return}
 if in.Through<1{fail(w,400,"invalid_cursor");return}
 if err:=h.store.ReadAll(r.Context(),owner,in.Through);err!=nil{errResponse(w,err);return};w.WriteHeader(204)
}
func(h *handler) preferences(w http.ResponseWriter,r *http.Request,owner string){
 v,err:=h.store.Preferences(r.Context(),owner);if err!=nil{errResponse(w,err);return};httpkit.JSON(w,200,v)
}
func(h *handler) setPreference(w http.ResponseWriter,r *http.Request,owner string){
 kind:=r.PathValue("kind");if !slices.Contains(kinds,kind){fail(w,404,"unknown_kind");return}
 var in struct{Enabled *bool `json:"enabled"`};if !decode(w,r,&in){return}
 if in.Enabled==nil{fail(w,400,"invalid_preference");return}
 if err:=h.store.SetPreference(r.Context(),owner,kind,*in.Enabled);err!=nil{errResponse(w,err);return};w.WriteHeader(204)
}
