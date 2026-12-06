package gateway

import (
 "fmt"
 "net"
 "net/http"
 "net/http/httputil"
 "net/url"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
)

func New(identityURL string) (http.Handler,error) {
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
   p.Out.URL.Path="/internal/v1/status"
   p.Out.URL.RawPath=""
   p.Out.Header.Del("X-User-ID")
   p.Out.Header.Del("X-User-Role")
   p.Out.Header.Del("Authorization")
   p.Out.Header.Del("Cookie")
   p.SetXForwarded()
  },
  ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){
   httpkit.JSON(w,http.StatusBadGateway,map[string]string{"error":"identity_unavailable"})
  },
 }
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]string{"status":"ok","service":"gateway"})
 })
 mux.HandleFunc("GET /api/v1",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]string{"name":"Layout","version":"v1"})
 })
 mux.Handle("GET /api/v1/identity/status",proxy)
 return mux,nil
}
