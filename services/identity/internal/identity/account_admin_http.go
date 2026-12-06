package identity

import (
 "net/http"
 "context"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
var adminID=regexp.MustCompile("^[0-9a-f]{32}$")
func registerAccountAdmin(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limiter:=ratelimit.New(600,time.Minute,1)
 protect:=func(fn func(http.ResponseWriter,*http.Request,AccountAdminStore,[]byte))http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="admin"{fail(w,403,"service_forbidden");return}
  if ok,_:=limiter.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  if len(r.Header.Values("Authorization"))!=1{unauthorized(w);return}
  hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
  s,ok:=store.(AccountAdminStore);if !ok{fail(w,503,"storage_unavailable");return}
  fn(w,r,s,hash)
 }}
 mux.HandleFunc("GET /internal/v1/admin/stats/accounts",protect(func(w http.ResponseWriter,r *http.Request,s AccountAdminStore,hash []byte){
  stats,ok:=s.(interface{AdminAccountStats(context.Context,[]byte)(AccountStats,error)});if !ok{fail(w,503,"storage_unavailable");return}
  v,err:=stats.AdminAccountStats(r.Context(),hash);if err!=nil{roleError(w,err);return};httpkit.JSON(w,200,v)
 }))
 mux.HandleFunc("GET /internal/v1/admin/accounts",protect(func(w http.ResponseWriter,r *http.Request,s AccountAdminStore,hash []byte){
  q,limit,ok:=adminPage(w,r,"after");if !ok{return}
  after:=q.Get("after");if after!=""&&!adminID.MatchString(after){fail(w,400,"invalid_cursor");return}
  items,err:=s.AdminAccounts(r.Context(),hash,after,limit+1);if err!=nil{roleError(w,err);return}
  next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].ID}
  if items==nil{items=[]AdminAccount{}}
  httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
 }))
 mux.HandleFunc("PUT /internal/v1/admin/accounts/{id}/status",protect(func(w http.ResponseWriter,r *http.Request,s AccountAdminStore,hash []byte){
  id:=r.PathValue("id");if !adminID.MatchString(id){fail(w,400,"invalid_account");return}
  var in struct{Suspended *bool `json:"suspended"`;Reason string `json:"reason"`}
  if !readAction(w,r,&in){return}
  in.Reason=strings.TrimSpace(in.Reason)
  if in.Suspended==nil||in.Reason==""||!utf8.ValidString(in.Reason)||utf8.RuneCountInString(in.Reason)>500{fail(w,400,"invalid_status");return}
  for _,v:=range in.Reason{if unicode.IsControl(v){fail(w,400,"invalid_status");return}}
  if err:=s.AdminSetStatus(r.Context(),hash,id,*in.Suspended,in.Reason);err!=nil{roleError(w,err);return}
  w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
 }))
 mux.HandleFunc("GET /internal/v1/admin/audit/accounts",protect(func(w http.ResponseWriter,r *http.Request,s AccountAdminStore,hash []byte){
  q,limit,ok:=adminPage(w,r,"before");if !ok{return}
  var before int64;var err error
  if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return}}
  items,err:=s.AdminStatusAudit(r.Context(),hash,before,limit+1);if err!=nil{roleError(w,err);return}
  next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
  if items==nil{items=[]StatusEntry{}}
  httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
 }))
}
func adminPage(w http.ResponseWriter,r *http.Request,cursor string)(url.Values,int,bool){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["limit"])>1||len(q[cursor])>1{fail(w,400,"invalid_query");return nil,0,false}
 limit:=20;if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return nil,0,false}}
 return q,limit,true
}
