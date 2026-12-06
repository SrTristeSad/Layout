package platformconfig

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
 "time"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
var ErrUnavailable=errors.New("platform settings unavailable")
type Client struct{endpoint,key string;http *http.Client}
func NewClient(origin,key string)(*Client,error){
 u,err:=url.Parse(origin)
 if !serviceauth.ValidCredential("gateway",key)||err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 if u.Scheme=="http"{ip,e:=netip.ParseAddr(u.Hostname());if e!=nil||!ip.IsLoopback(){return nil,ErrUnavailable}}else if u.Scheme!="https"{return nil,ErrUnavailable}
 u.Path="/internal/v1/runtime-config"
 tr:=&http.Transport{DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},ResponseHeaderTimeout:time.Second,IdleConnTimeout:30*time.Second,MaxIdleConnsPerHost:4,MaxResponseHeaderBytes:16<<10}
 return &Client{endpoint:u.String(),key:key,http:&http.Client{Transport:tr,Timeout:time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) Get(ctx context.Context)(Config,error){
 r,err:=http.NewRequestWithContext(ctx,"GET",c.endpoint,nil);if err!=nil{return Config{},ErrUnavailable}
 r.Header.Set(serviceauth.NameHeader,"gateway");r.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(r);if err!=nil{return Config{},ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode!=200{return Config{},ErrUnavailable}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,4097));if err!=nil||len(data)>4096{return Config{},ErrUnavailable}
 var v struct{Name *string `json:"name"`;Registration *bool `json:"registration_enabled"`;Maintenance *bool `json:"maintenance"`;Chat *bool `json:"chat_enabled"`;Community *bool `json:"community_enabled"`;Revision int64 `json:"revision"`}
 if json.Unmarshal(data,&v)!=nil||v.Name==nil||v.Registration==nil||v.Maintenance==nil||v.Chat==nil||v.Community==nil{return Config{},ErrUnavailable}
 out:=Config{Name:*v.Name,Registration:*v.Registration,Maintenance:*v.Maintenance,Chat:*v.Chat,Community:*v.Community,Revision:v.Revision}
 if !out.Valid(){return Config{},ErrUnavailable};return out,nil
}
