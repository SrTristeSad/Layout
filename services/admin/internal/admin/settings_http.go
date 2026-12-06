package admin

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type Auth interface{Introspect(context.Context,string)(identityclient.Principal,error)}
func registerSettings(mux *http.ServeMux,store SettingsStore,auth Auth,keys *serviceauth.Keyring){
 limit:=ratelimit.New(30,time.Minute,10000)
 slots:=make(chan struct{},8)
 protect:=func(fn func(http.ResponseWriter,*http.Request,string))http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
  if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
  select{case slots<-struct{}{}:defer func(){<-slots}();default:fail(w,429,"busy");return}
  ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel();r=r.WithContext(ctx)
  p,err:=auth.Introspect(ctx,r.Header.Get("Authorization"))
  if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
  if err!=nil{fail(w,503,"identity_unavailable");return}
  if !idPattern.MatchString(p.AccountID)||!p.HasPermission("administration.access"){fail(w,403,"forbidden");return}
  if ok,_:=limit.Allow(p.AccountID,time.Now());!ok{fail(w,429,"rate_limited");return}
  fn(w,r,p.AccountID)
 }}
 get:=func(w http.ResponseWriter,r *http.Request){
  v,err:=store.Get(r.Context());if err!=nil||!v.Valid(){fail(w,503,"settings_unavailable");return};httpkit.JSON(w,200,v)
 }
 mux.HandleFunc("GET /internal/v1/settings",protect(func(w http.ResponseWriter,r *http.Request,_ string){get(w,r)}))
 mux.HandleFunc("GET /internal/v1/runtime-config",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="gateway"{fail(w,403,"service_forbidden");return}
  ctx,cancel:=context.WithTimeout(r.Context(),time.Second);defer cancel();get(w,r.WithContext(ctx))
 })
 mux.HandleFunc("PUT /internal/v1/settings",protect(func(w http.ResponseWriter,r *http.Request,actor string){
  ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return}
  var in struct{Name *string `json:"name"`;Registration *bool `json:"registration_enabled"`;Maintenance *bool `json:"maintenance"`;Chat *bool `json:"chat_enabled"`;Community *bool `json:"community_enabled"`;Revision int64 `json:"revision"`}
  d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));d.DisallowUnknownFields()
  if d.Decode(&in)!=nil||d.Decode(new(any))!=io.EOF||in.Name==nil||in.Registration==nil||in.Maintenance==nil||in.Chat==nil||in.Community==nil{fail(w,400,"invalid_settings");return}
  v:=platformconfig.Config{Name:*in.Name,Registration:*in.Registration,Maintenance:*in.Maintenance,Chat:*in.Chat,Community:*in.Community,Revision:in.Revision}
  if !v.Valid(){fail(w,400,"invalid_settings");return}
  v,err=store.Set(r.Context(),actor,v);if errors.Is(err,ErrConflict){fail(w,409,"settings_changed");return}
  if err!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,v)
 }))
 mux.HandleFunc("GET /internal/v1/audit/settings",protect(func(w http.ResponseWriter,r *http.Request,_ string){
  q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["before"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return}
  var before int64;limit:=20
  if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return}}
  if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return}}
  items,err:=store.Audit(r.Context(),before,limit+1);if err!=nil{fail(w,503,"storage_unavailable");return}
  next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
  if items==nil{items=[]SettingsAudit{}}
  httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
 }))
}
