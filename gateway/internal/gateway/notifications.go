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
func registerNotifications(mux *http.ServeMux,origin string,transport http.RoundTripper)error{
 var proxy *httputil.ReverseProxy
 if origin!=""{
  target,err:=url.Parse(origin)
  if err!=nil||target==nil||target.Hostname()==""||(target.Scheme!="http"&&target.Scheme!="https")||target.User!=nil||target.Opaque!=""||(target.Path!=""&&target.Path!="/")||target.RawPath!=""||target.RawQuery!=""||target.ForceQuery||target.Fragment!=""{return fmt.Errorf("invalid NOTIFICATIONS_URL: expected HTTP(S) origin")}
  proxy=&httputil.ReverseProxy{Transport:transport,Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target);p.Out.URL.Path="/internal/v1/"+p.In.PathValue("notificationsOperation");p.Out.URL.RawPath=""
   for _,name:=range []string{"X-User-ID","X-User-Role","X-Layout-Service","X-Layout-Service-Key","Cookie"}{p.Out.Header.Del(name)}
   if p.In.PathValue("notificationsOperation")=="status"{p.Out.Header.Del("Authorization")};p.SetXForwarded()
  },ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){httpkit.JSON(w,502,map[string]string{"error":"notifications_unavailable"})}}
 }
 limiter:=ratelimit.New(120,time.Minute,10000)
 for _,pattern:=range []string{"GET /status","GET /items","GET /unread-count","PUT /items/{seq}/read","PUT /read-all","GET /preferences","PUT /preferences/{kind}"}{
  method,path,_:=strings.Cut(pattern," ")
  mux.HandleFunc(method+" /api/v1/notifications"+path,func(w http.ResponseWriter,r *http.Request){
   if proxy==nil{httpkit.JSON(w,503,map[string]string{"error":"notifications_unavailable"});return}
   if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return}
   operation:=strings.TrimPrefix(path,"/")
   if strings.Contains(operation,"{seq}"){v:=r.PathValue("seq");n,err:=strconv.ParseInt(v,10,64);if err!=nil||n<1{httpkit.JSON(w,404,map[string]string{"error":"not_found"});return};operation=strings.Replace(operation,"{seq}",strconv.FormatInt(n,10),1)}
   if strings.Contains(operation,"{kind}"){v:=r.PathValue("kind");switch v{case "message","comment","reaction","follow","friend_request","friend_accept","moderation_warning","moderation_report_resolved","moderation_appeal_accepted","moderation_appeal_rejected":default:httpkit.JSON(w,404,map[string]string{"error":"unknown_kind"});return};operation=strings.Replace(operation,"{kind}",v,1)}
   r.SetPathValue("notificationsOperation",operation);proxy.ServeHTTP(w,r)
  })
 }
 return nil
}
