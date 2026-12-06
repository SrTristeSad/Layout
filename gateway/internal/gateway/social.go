package gateway

import (
 "fmt"
 "net/http"
 "net/http/httputil"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)
var safeAccountID=regexp.MustCompile("^[0-9a-f]{32}$")
var safeConnection=regexp.MustCompile("^(followers|following|friends|incoming|outgoing|blocks)$")
func registerSocial(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid SOCIAL_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("socialOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("socialOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"social_unavailable"})}}
 }
 limiter:=ratelimit.New(120,time.Minute,10000)
 patterns:=[]string{"GET /status","GET /counts","GET /connections/{kind}","GET /relationships/{id}"}
 for _,op:=range []string{"follow","unfollow","friend-request","friend-accept","friend-decline","friend-remove","block","unblock"}{patterns=append(patterns,"POST /relationships/{id}/"+op)}
 for _,pattern:=range patterns{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/social"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"social_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   operation:=strings.TrimPrefix(path,"/")
   if strings.Contains(path,"{id}"){id:=r.PathValue("id");if !safeAccountID.MatchString(id){httpkit.JSON(w,400,map[string]string{"error":"invalid_target"});return};operation=strings.Replace(operation,"{id}",id,1)}
   if strings.Contains(path,"{kind}"){kind:=r.PathValue("kind");if !safeConnection.MatchString(kind){httpkit.JSON(w,404,map[string]string{"error":"unknown_connection_type"});return};operation=strings.Replace(operation,"{kind}",kind,1)}
   r.SetPathValue("socialOperation",operation);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
