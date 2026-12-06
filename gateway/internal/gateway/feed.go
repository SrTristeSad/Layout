package gateway

import (
 "fmt"
 "net/http"
 "net/http/httputil"
 "net/url"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)
func registerFeed(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid FEED_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("feedOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("feedOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"feed_unavailable"})}}
 }
 limiter:=ratelimit.New(60,time.Minute,10000)
 for _,op:=range []string{"status","timeline"}{
  mux.HandleFunc("GET /api/v1/feed/"+op,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"feed_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   r.SetPathValue("feedOperation",op);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
