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
var safeUsername=regexp.MustCompile("^[A-Za-z0-9_]{3,30}$")
func registerUsers(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid USERS_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target)
   p.Out.URL.Path="/internal/v1/"+p.In.PathValue("usersOperation")
   p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("usersOperation")=="status"{p.Out.Header.Del("Authorization")}
   p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"users_unavailable"})}}
 }
 limiter:=ratelimit.New(120,time.Minute,10000)
 for _,pattern:=range []string{"GET /status","POST /profiles","GET /profiles/me","PUT /profiles/me","GET /profiles/by-username/{username}","GET /profiles/search","PUT /profiles/me/media","GET /profiles/by-username/{username}/media/{kind}"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/users"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"users_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{
    w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return
   }
   operation:=strings.TrimPrefix(path,"/")
   if strings.Contains(path,"{username}"){
    v:=r.PathValue("username")
    if !safeUsername.MatchString(v){httpkit.JSON(w,404,map[string]string{"error":"profile_not_found"});return}
    operation=strings.Replace(operation,"{username}",v,1)
    if strings.Contains(path,"{kind}"){kind:=r.PathValue("kind");if kind!="avatar"&&kind!="cover"{httpkit.JSON(w,404,map[string]string{"error":"profile_not_found"});return};operation=strings.Replace(operation,"{kind}",kind,1)}
   }
   r.SetPathValue("usersOperation",operation)
   proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
