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
func registerCommunity(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid COMMUNITY_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("communityOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("communityOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"community_unavailable"})}}
 }
 limiter:=ratelimit.New(120,time.Minute,10000)
 for _,pattern:=range []string{"GET /status","POST /communities","GET /communities","GET /communities/me","GET /communities/{id}","PUT /communities/{id}","POST /communities/{id}/join","DELETE /communities/{id}/membership","GET /communities/{id}/members","GET /communities/{id}/requests","GET /communities/{id}/bans","PUT /communities/{id}/media","GET /communities/{id}/media/{kind}","PUT /communities/{id}/owner","PUT /communities/{id}/archive","GET /communities/{id}/counts","GET /communities/{id}/audit","PUT /communities/{id}/members/{member}"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/community"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"community_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   operation:=strings.TrimPrefix(path,"/")
   for _,key:=range []string{"id","member"}{placeholder:="{"+key+"}";if strings.Contains(operation,placeholder){v:=r.PathValue(key);if !safeAccountID.MatchString(v){httpkit.JSON(w,404,map[string]string{"error":"not_found"});return};operation=strings.Replace(operation,placeholder,v,1)}}
   if strings.Contains(operation,"{kind}"){v:=r.PathValue("kind");if v!="avatar"&&v!="cover"{httpkit.JSON(w,404,map[string]string{"error":"not_found"});return};operation=strings.Replace(operation,"{kind}",v,1)}
   r.SetPathValue("communityOperation",operation);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
