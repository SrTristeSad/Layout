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
func registerMedia(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid MEDIA_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("mediaOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("mediaOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"media_unavailable"})}}
 }
 limiter:=ratelimit.New(120,time.Minute,10000)
 for _,pattern:=range []string{"GET /status","POST /files","GET /files/me","GET /files/{id}","GET /files/{id}/content","DELETE /files/{id}"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/media"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"media_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   operation:=strings.TrimPrefix(path,"/")
   for _,key:=range []string{"id"}{placeholder:="{"+key+"}";if strings.Contains(operation,placeholder){v:=r.PathValue(key);if !safeAccountID.MatchString(v){httpkit.JSON(w,404,map[string]string{"error":"not_found"});return};operation=strings.Replace(operation,placeholder,v,1)}}
   if r.Method=="POST"{if r.ContentLength>8<<20{httpkit.JSON(w,413,map[string]string{"error":"image_too_large"});return};r.Body=http.MaxBytesReader(w,r.Body,8<<20)}
   r.SetPathValue("mediaOperation",operation);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
