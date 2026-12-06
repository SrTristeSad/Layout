package gateway

import (
 "fmt"
 "net"
 "net/http"
 "net/http/httputil"
 "net/url"
 "net/netip"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)

func New(identityURL string) (http.Handler,error) {return NewWithUsers(identityURL,"")}
func NewWithUsers(identityURL,usersURL string) (http.Handler,error) {return NewWithSocial(identityURL,usersURL,"")}
func NewWithSocial(identityURL,usersURL,socialURL string) (http.Handler,error) {return NewWithPosts(identityURL,usersURL,socialURL,"")}
func NewWithPosts(identityURL,usersURL,socialURL,postsURL string) (http.Handler,error) {return NewWithMedia(identityURL,usersURL,socialURL,postsURL,"")}
func NewWithMedia(identityURL,usersURL,socialURL,postsURL,mediaURL string) (http.Handler,error) {return NewWithFeed(identityURL,usersURL,socialURL,postsURL,mediaURL,"")}
func NewWithFeed(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL string) (http.Handler,error) {return NewWithChat(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,"")}
func NewWithChat(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL string) (http.Handler,error) {return NewWithNotifications(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,"")}
func NewWithNotifications(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL string) (http.Handler,error) {return NewWithCommunity(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,"")}
func NewWithCommunity(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL string) (http.Handler,error) {return NewWithAdmin(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL,"")}
func NewWithAdmin(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL,adminURL string) (http.Handler,error) {return NewWithModeration(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL,adminURL,"")}
func NewWithModeration(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL,adminURL,moderationURL string) (http.Handler,error) {return NewWithPayments(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL,adminURL,moderationURL,"")}
func NewWithPayments(identityURL,usersURL,socialURL,postsURL,mediaURL,feedURL,chatURL,notificationsURL,communityURL,adminURL,moderationURL,paymentsURL string) (http.Handler,error) {
 target,err := url.Parse(identityURL)
 if err != nil || target == nil || target.Hostname()=="" || (target.Scheme!="http" && target.Scheme!="https") || target.User!=nil || (target.Path!="" && target.Path!="/") || target.RawQuery!="" || target.Fragment!="" {
  return nil,fmt.Errorf("invalid IDENTITY_URL: expected HTTP(S) origin")
 }
 transport := &http.Transport{
  DialContext: (&net.Dialer{Timeout:3*time.Second,KeepAlive:30*time.Second}).DialContext,
  TLSHandshakeTimeout:3*time.Second, ResponseHeaderTimeout:5*time.Second,
  IdleConnTimeout:60*time.Second, MaxIdleConns:32, MaxIdleConnsPerHost:16,
 }
 proxy := &httputil.ReverseProxy{
  Transport:transport,
  Rewrite:func(p *httputil.ProxyRequest){
   p.SetURL(target)
   p.Out.URL.Path="/internal/v1/"+p.In.PathValue("operation")
   p.Out.URL.RawPath=""
   p.Out.Header.Del("X-User-ID")
   p.Out.Header.Del("X-User-Role")
   p.Out.Header.Del("X-Layout-Service")
   p.Out.Header.Del("X-Layout-Service-Key")
   if p.In.PathValue("operation") != "me" && p.In.PathValue("operation") != "logout" && p.In.PathValue("operation") != "logout-all" && p.In.PathValue("operation") != "email/verification/request" && p.In.PathValue("operation") != "permissions" && p.In.PathValue("operation") != "roles/grant" && p.In.PathValue("operation") != "roles/revoke" && p.In.PathValue("operation") != "mfa/setup" && p.In.PathValue("operation") != "mfa/confirm" && p.In.PathValue("operation") != "mfa/disable" && p.In.PathValue("operation") != "appeals/logout" { p.Out.Header.Del("Authorization") }
   p.Out.Header.Del("Cookie")
   p.SetXForwarded()
  },
  ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){
   httpkit.JSON(w,http.StatusBadGateway,map[string]string{"error":"identity_unavailable"})
  },
 }
 loginLimit:=ratelimit.New(20,time.Minute,10000)
 registerLimit:=ratelimit.New(5,time.Minute,10000)
 actionLimit:=ratelimit.New(15,time.Minute,10000)
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]string{"status":"ok","service":"gateway"})
 })
 mux.HandleFunc("GET /api/v1",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]string{"name":"Layout","version":"v1"})
 })
 for _, route := range []struct{method, operation string}{{"GET","status"},{"POST","register"},{"POST","login"},{"POST","appeals/login"},{"POST","appeals/logout"},{"GET","me"},{"POST","logout"},{"POST","logout-all"},{"POST","email/verification/request"},{"POST","email/verification/confirm"},{"POST","password/reset/request"},{"POST","password/reset/confirm"},{"GET","permissions"},{"POST","roles/grant"},{"POST","roles/revoke"},{"POST","mfa/setup"},{"POST","mfa/confirm"},{"POST","mfa/disable"}} {
  operation:=route.operation
  mux.HandleFunc(route.method+" /api/v1/identity/"+operation,func(w http.ResponseWriter,r *http.Request){
   var limiter *ratelimit.Limiter
   switch operation {case "login","appeals/login":limiter=loginLimit;case "register":limiter=registerLimit;case "email/verification/request","email/verification/confirm","password/reset/request","password/reset/confirm","mfa/setup","mfa/confirm","mfa/disable":limiter=actionLimit}
   if limiter!=nil {
    if ok,retry:=limiter.Allow(clientKey(r.RemoteAddr),time.Now());!ok{
     w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10))
     httpkit.JSON(w,429,map[string]string{"error":"rate_limited"});return
    }
   }
   r.SetPathValue("operation",operation); proxy.ServeHTTP(w,r)
  })
 }
 if err:=registerUsers(mux,usersURL,transport);err!=nil{return nil,err}
 if err:=registerSocial(mux,socialURL,transport);err!=nil{return nil,err}
 if err:=registerPosts(mux,postsURL,transport);err!=nil{return nil,err}
 if err:=registerMedia(mux,mediaURL,transport);err!=nil{return nil,err}
 if err:=registerFeed(mux,feedURL,transport);err!=nil{return nil,err}
 if err:=registerChat(mux,chatURL,transport);err!=nil{return nil,err}
 if err:=registerNotifications(mux,notificationsURL,transport);err!=nil{return nil,err}
 if err:=registerCommunity(mux,communityURL,transport);err!=nil{return nil,err}
 if err:=registerAdmin(mux,adminURL,transport);err!=nil{return nil,err}
 if err:=registerModeration(mux,moderationURL,transport);err!=nil{return nil,err}
 if err:=registerPayments(mux,paymentsURL,transport);err!=nil{return nil,err}
 return mux,nil
}

 // clientKey deliberately ignores client-supplied forwarding headers.
 // Group IPv6 addresses by /64 to limit address rotation within a subnet.
 func clientKey(remote string) string {
  host,_,err:=net.SplitHostPort(remote)
  if err!=nil{return "unknown"}
  addr,err:=netip.ParseAddr(host)
  if err!=nil{return "unknown"}
  addr=addr.Unmap().WithZone("")
  if addr.Is6(){return netip.PrefixFrom(addr,64).Masked().String()}
  return addr.String()
 }
