package socialclient

import (
 "bytes"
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

var ErrUnavailable=errors.New("social service unavailable")
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
type Relation struct {
 Blocked bool `json:"blocked"`
 Friends bool `json:"friends"`
}
type Request struct {
 Viewer string `json:"viewer"`
 Targets []string `json:"targets"`
}
type Client struct{endpoint,name,key string; http *http.Client}
func New(origin,key string)(*Client,error){return NewForService(origin,"posts",key)}
func NewForService(origin,name,key string)(*Client,error){
 u,err:=url.Parse(origin)
 if (name!="posts"&&name!="users"&&name!="chat"&&name!="notifications")||!serviceauth.ValidCredential(name,key)||err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 if u.Scheme=="http"{ip,err:=netip.ParseAddr(u.Hostname());if err!=nil||!ip.IsLoopback(){return nil,ErrUnavailable}}else if u.Scheme!="https"{return nil,ErrUnavailable}
 u.Path="/internal/v1/access/check"
 transport:=&http.Transport{DialContext:(&net.Dialer{Timeout:2*time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},TLSHandshakeTimeout:3*time.Second,ResponseHeaderTimeout:3*time.Second,IdleConnTimeout:60*time.Second,MaxIdleConns:32,MaxIdleConnsPerHost:16,MaxResponseHeaderBytes:16<<10}
 return &Client{endpoint:u.String(),name:name,key:key,http:&http.Client{Transport:transport,Timeout:4*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) Check(ctx context.Context,viewer string,targets []string)(map[string]Relation,error){
 if !idPattern.MatchString(viewer)||len(targets)>51{return nil,ErrUnavailable}
 for _,id:=range targets{if !idPattern.MatchString(id){return nil,ErrUnavailable}}
 if len(targets)==0{return map[string]Relation{},nil}
 body,err:=json.Marshal(Request{Viewer:viewer,Targets:targets});if err!=nil{return nil,ErrUnavailable}
 req,err:=http.NewRequestWithContext(ctx,"POST",c.endpoint,bytes.NewReader(body));if err!=nil{return nil,ErrUnavailable}
 req.Header.Set("Content-Type","application/json")
 req.Header.Set(serviceauth.NameHeader,c.name);req.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(req);if err!=nil{return nil,ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode!=200{return nil,ErrUnavailable}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,16385));if err!=nil||len(raw)>16384{return nil,ErrUnavailable}
 // Require both fields, even when false; incomplete responses fail closed.
 var data map[string]struct{Blocked *bool `json:"blocked"`;Friends *bool `json:"friends"`}
 if json.Unmarshal(raw,&data)!=nil{return nil,ErrUnavailable}
 out:=make(map[string]Relation,len(targets))
 for _,id:=range targets{r,ok:=data[id];if !ok||r.Blocked==nil||r.Friends==nil{return nil,ErrUnavailable};out[id]=Relation{Blocked:*r.Blocked,Friends:*r.Friends}}
 return out,nil
}
