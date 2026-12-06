package notificationkit

import (
 "bytes"
 "context"
 "crypto/tls"
 "encoding/json"
 "errors"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "time"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
var ErrUnavailable=errors.New("notification delivery unavailable")
type Client struct{endpoint,source,key string;http *http.Client}
func New(origin,source,key string)(*Client,error){
 u,err:=url.Parse(origin)
 if !serviceauth.ValidCredential(source,key)||err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 if u.Scheme=="http"{ip,e:=netip.ParseAddr(u.Hostname());if e!=nil||!ip.IsLoopback(){return nil,ErrUnavailable}}else if u.Scheme!="https"{return nil,ErrUnavailable}
 u.Path="/internal/v1/events"
 tr:=&http.Transport{DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},TLSHandshakeTimeout:2*time.Second,ResponseHeaderTimeout:3*time.Second,IdleConnTimeout:60*time.Second,MaxIdleConnsPerHost:4}
 return &Client{endpoint:u.String(),source:source,key:key,http:&http.Client{Transport:tr,Timeout:4*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) Publish(ctx context.Context,e Event)error{
 if !e.Valid(c.source){return ErrUnavailable}
 data,err:=json.Marshal(e);if err!=nil{return ErrUnavailable}
 r,err:=http.NewRequestWithContext(ctx,"POST",c.endpoint,bytes.NewReader(data));if err!=nil{return ErrUnavailable}
 r.Header.Set("Content-Type","application/json");r.Header.Set(serviceauth.NameHeader,c.source);r.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(r);if err!=nil{return ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode!=204{return ErrUnavailable};return nil
}
