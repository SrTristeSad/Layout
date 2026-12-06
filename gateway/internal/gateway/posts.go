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
func registerPosts(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid POSTS_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("postsOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("postsOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"posts_unavailable"})}}
 }
 limiter:=ratelimit.New(120,time.Minute,10000)
 for _,pattern:=range []string{"GET /status","POST /posts","GET /posts/me","POST /communities/{community}/posts","GET /communities/{community}/posts","PUT /communities/{community}/posts/{id}","PUT /communities/{community}/posts/{id}/moderation","GET /communities/{community}/moderation/audit","GET /posts/{id}","PUT /posts/{id}","DELETE /posts/{id}","POST /posts/{id}/comments","GET /posts/{id}/comments","DELETE /posts/{id}/comments/{comment}","PUT /posts/{id}/media","GET /posts/{id}/media/{media}","PUT /posts/{id}/reaction","DELETE /posts/{id}/reaction"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/content"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"posts_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   operation:=strings.TrimPrefix(path,"/")
   for _,key:=range []string{"id","comment","media","community"}{placeholder:="{"+key+"}";if strings.Contains(operation,placeholder){v:=r.PathValue(key);if !safeAccountID.MatchString(v){httpkit.JSON(w,404,map[string]string{"error":"not_found"});return};operation=strings.Replace(operation,placeholder,v,1)}}
   r.SetPathValue("postsOperation",operation);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
