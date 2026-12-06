// Package mediaclient supports scoped attachment access by trusted services.
package mediaclient

import (
 "context"
 "crypto/tls"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "regexp"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)

var ErrMissing=errors.New("media not found")
var ErrUnavailable=errors.New("media unavailable")
var IDPattern=regexp.MustCompile("^[0-9a-f]{32}$")
const MaxBytes=24<<20
type Client struct{ origin,name,key string; http *http.Client }
type Object struct{Body io.ReadCloser; Type string; Size int64}
type Media interface{
 Exists(context.Context,string,string)error
 Open(context.Context,string,string)(Object,error)
}
func New(origin,name,key string)(*Client,error){
 u,err:=url.Parse(origin)
 if (name!="posts"&&name!="users"&&name!="community")||!serviceauth.ValidCredential(name,key)||err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 if u.Scheme=="http"{ip,err:=netip.ParseAddr(u.Hostname());if err!=nil||!ip.IsLoopback(){return nil,ErrUnavailable}}else if u.Scheme!="https"{return nil,ErrUnavailable}
 u.Path=""
 transport:=&http.Transport{DialContext:(&net.Dialer{Timeout:2*time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},TLSHandshakeTimeout:3*time.Second,ResponseHeaderTimeout:4*time.Second,IdleConnTimeout:60*time.Second,MaxIdleConns:32,MaxIdleConnsPerHost:16,MaxResponseHeaderBytes:16<<10,DisableCompression:true}
 return &Client{origin:u.String(),name:name,key:key,http:&http.Client{Transport:transport,Timeout:12*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) request(ctx context.Context,method,owner,id,variant string)(*http.Response,error){
 if !IDPattern.MatchString(owner)||!IDPattern.MatchString(id){return nil,ErrMissing}
 req,err:=http.NewRequestWithContext(ctx,method,c.origin+"/internal/v1/objects/"+owner+"/"+id+"?variant="+url.QueryEscape(variant),nil);if err!=nil{return nil,ErrUnavailable}
 req.Header.Set(serviceauth.NameHeader,c.name);req.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(req);if err!=nil{return nil,ErrUnavailable}
 if resp.StatusCode==404{resp.Body.Close();return nil,ErrMissing}
 if resp.StatusCode!=200{resp.Body.Close();return nil,ErrUnavailable}
 return resp,nil
}
func(c *Client) Exists(ctx context.Context,owner,id string)error{
 resp,err:=c.request(ctx,"HEAD",owner,id,"original");if err!=nil{return err};return resp.Body.Close()
}
func(c *Client) Open(ctx context.Context,owner,id string)(Object,error){
 return c.OpenVariant(ctx,owner,id,"original")
}
func(c *Client) OpenVariant(ctx context.Context,owner,id,variant string)(Object,error){
 if !validVariant(variant){return Object{},ErrVariant}
 resp,err:=c.request(ctx,"GET",owner,id,variant);if err!=nil{return Object{},err}
 ct:=resp.Header.Get("Content-Type");size:=resp.ContentLength
 if (ct!="image/png"&&ct!="image/jpeg")||size<1||size>MaxBytes||resp.Header.Get("Content-Encoding")!=""{resp.Body.Close();return Object{},ErrUnavailable}
 return Object{Body:resp.Body,Type:ct,Size:size},nil
}
// Serve writes only known safe image headers; callers must authorize the
// resource context before calling. No upstream cookies or redirects survive.
func Serve(w http.ResponseWriter,r *http.Request,obj Object){
 defer obj.Body.Close()
 w.Header().Set("Content-Type",obj.Type)
 w.Header().Set("Content-Length",strconv.FormatInt(obj.Size,10))
 w.Header().Set("Cache-Control","private, no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Content-Security-Policy","default-src 'none'; sandbox")
 w.Header().Set("Cross-Origin-Resource-Policy","same-origin")
 w.Header().Set("Content-Disposition","inline")
 if r.Method!="HEAD"{_,_=io.CopyN(w,obj.Body,obj.Size)}
}
