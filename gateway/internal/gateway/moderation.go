package gateway

import (
 "fmt"
 "net/http"
 "net/http/httputil"
 "net/url"
 "strconv"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)
func registerModeration(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid MODERATION_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("moderationOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("moderationOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"moderation_unavailable"})}}
 }
 limiter:=ratelimit.New(60,time.Minute,10000)
 for _,pattern:=range []string{"GET /status","POST /reports","GET /reports/me","GET /warnings/me","GET /appeals/warnings","POST /appeals/warnings/{id}","POST /warnings/{id}/appeal","GET /cases","GET /cases/{id}","PUT /cases/{id}/action","GET /cases/{id}/audit","GET /cases/{id}/evidence","GET /cases/{id}/enforcement","PUT /cases/{id}/enforcement","POST /cases/{id}/requeue"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/moderation"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"moderation_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   operation:=strings.TrimPrefix(path,"/")
   for _,key:=range []string{"id"}{placeholder:="{"+key+"}";if strings.Contains(operation,placeholder){v:=r.PathValue(key);if !safeAccountID.MatchString(v){httpkit.JSON(w,404,map[string]string{"error":"not_found"});return};operation=strings.Replace(operation,placeholder,v,1)}}
   r.SetPathValue("moderationOperation",operation);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
