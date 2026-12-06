package communityclient

import (
 "context"
 "crypto/tls"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "regexp"
 "time"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
var ErrUnavailable=errors.New("community unavailable")
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
type Access struct{
 Read bool `json:"read"`
 Interact bool `json:"interact"`
 Publish bool `json:"publish"`
 Moderate bool `json:"moderate"`
 Kind string `json:"kind"`
}
type Client struct{origin,key string;http *http.Client}
func New(origin,key string)(*Client,error){
 u,err:=url.Parse(origin)
 if !serviceauth.ValidCredential("posts",key)||err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 if u.Scheme=="http"{ip,e:=netip.ParseAddr(u.Hostname());if e!=nil||!ip.IsLoopback(){return nil,ErrUnavailable}}else if u.Scheme!="https"{return nil,ErrUnavailable}
 u.Path=""
 tr:=&http.Transport{DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},TLSHandshakeTimeout:2*time.Second,ResponseHeaderTimeout:3*time.Second,IdleConnTimeout:60*time.Second,MaxIdleConnsPerHost:8,MaxResponseHeaderBytes:16<<10}
 return &Client{origin:u.String(),key:key,http:&http.Client{Transport:tr,Timeout:4*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) Check(ctx context.Context,id,actor string)(Access,error){
 if !idPattern.MatchString(id)||!idPattern.MatchString(actor){return Access{},ErrUnavailable}
 r,err:=http.NewRequestWithContext(ctx,"GET",c.origin+"/internal/v1/access/"+id+"/"+actor,nil);if err!=nil{return Access{},ErrUnavailable}
 r.Header.Set(serviceauth.NameHeader,"posts");r.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(r);if err!=nil{return Access{},ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode==404{return Access{},nil};if resp.StatusCode!=200{return Access{},ErrUnavailable}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,4097));if err!=nil||len(raw)>4096{return Access{},ErrUnavailable}
 var v struct{Read *bool;Interact *bool;Publish *bool;Moderate *bool;Kind string}
 if json.Unmarshal(raw,&v)!=nil||v.Read==nil||v.Interact==nil||v.Publish==nil||(v.Kind!="group"&&v.Kind!="page")||(*v.Publish&&!*v.Interact)||(*v.Interact&&!*v.Read){return Access{},ErrUnavailable}
 return Access{Read:*v.Read,Interact:*v.Interact,Publish:*v.Publish,Moderate:v.Moderate!=nil&&*v.Moderate&&*v.Interact,Kind:v.Kind},nil
}
