package admin

import (
 "bytes"
 "context"
 "encoding/json"
 "io"
 "mime"
 "net/http"
 "regexp"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type Identity interface{AdminRequest(context.Context,string,string,string,string,io.Reader)(int,[]byte,error)}
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func New(identity Identity)http.Handler{return NewWithSettings(identity,nil,nil,nil)}
func NewWithSettings(identity Identity,store SettingsStore,auth Auth,keys *serviceauth.Keyring)http.Handler{
 mux:=http.NewServeMux();slots:=make(chan struct{},8)
 limit:=ratelimit.New(30,time.Minute,10000)
 health:=func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"admin","status":"ok"})}
 mux.HandleFunc("GET /healthz",health);mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store!=nil&&store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};health(w,r)})
 for _,pattern:=range []string{"GET /accounts","PUT /accounts/{id}/status","GET /audit/accounts","GET /stats/accounts"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /internal/v1"+path,func(w http.ResponseWriter,r *http.Request){
   if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
   // Global capacity plus per-peer gateway protection; no bearer values in
   // limiter keys or logs. Identity rechecks live staff authority.
   if ok,_:=limit.Allow("admin",time.Now());!ok{fail(w,429,"rate_limited");return}
   select{case slots<-struct{}{}:defer func(){<-slots}();default:fail(w,429,"busy");return}
   op:=strings.TrimPrefix(path,"/")
   if strings.Contains(op,"{id}"){id:=r.PathValue("id");if !idPattern.MatchString(id){fail(w,404,"account_not_found");return};op=strings.Replace(op,"{id}",id,1)}
   if len(r.URL.RawQuery)>1024{fail(w,400,"invalid_query");return}
   var body io.Reader
   if method=="PUT"{
    ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return}
    data,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,4096));if err!=nil{fail(w,400,"invalid_json");return};body=bytes.NewReader(data)
   }
   ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel()
   status,data,err:=identity.AdminRequest(ctx,method,op,r.URL.RawQuery,r.Header.Get("Authorization"),body)
   if err!=nil{fail(w,503,"identity_unavailable");return}
   w.Header().Set("Cache-Control","no-store");w.Header().Set("X-Content-Type-Options","nosniff")
   if status==204{w.WriteHeader(204);return}
   if !json.Valid(data){fail(w,503,"identity_unavailable");return}
   w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_,_=w.Write(data)
  })
 }
 if store!=nil&&auth!=nil{registerSettings(mux,store,auth,keys)}
 return mux
}
