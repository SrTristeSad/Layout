// Package identityclient provides a fail-closed HTTP client for internal
// session introspection. It deliberately does not cache authorization.
package identityclient

import (
 "context"
 "crypto/tls"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)

var ErrInvalidSession=errors.New("invalid user session")
var ErrUnavailable=errors.New("identity service unavailable")
var ErrConfig=errors.New("invalid identity client configuration")

type Principal struct {
 AccountID string `json:"account_id"`
 Roles []string `json:"roles"`
 Permissions []string `json:"permissions"`
}

func(p Principal) HasPermission(permission string)bool{
 for _,v:=range p.Permissions{if v==permission{return true}}
 return false
}
type Client struct{
 endpoint string
 name,key string
 http *http.Client
}
func New(origin,name,key string)(*Client,error){
 if !serviceauth.ValidCredential(name,key){return nil,ErrConfig}
 u,err:=url.Parse(origin)
 if err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||(u.Path!=""&&u.Path!="/")||u.RawPath!=""{return nil,ErrConfig}
 if u.Scheme=="http"{
  addr,err:=netip.ParseAddr(u.Hostname());if err!=nil||!addr.IsLoopback(){return nil,ErrConfig}
 }else if u.Scheme!="https"{return nil,ErrConfig}
 u.Path="/internal/v1/session/introspect"
 transport:=&http.Transport{
  DialContext:(&net.Dialer{Timeout:2*time.Second,KeepAlive:30*time.Second}).DialContext,
  TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},
  TLSHandshakeTimeout:3*time.Second,ResponseHeaderTimeout:4*time.Second,
  IdleConnTimeout:60*time.Second,MaxIdleConns:32,MaxIdleConnsPerHost:16,
  MaxResponseHeaderBytes:16<<10,
 }
 client:=&http.Client{Transport:transport,Timeout:5*time.Second,
  CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 return &Client{endpoint:u.String(),name:name,key:key,http:client},nil
}
func(c *Client) Introspect(ctx context.Context,authorization string)(Principal,error){
 parts:=strings.Fields(authorization)
 if len(parts)!=2||!strings.EqualFold(parts[0],"Bearer")||len(parts[1])!=43{return Principal{},ErrInvalidSession}
 raw,err:=base64.RawURLEncoding.Strict().DecodeString(parts[1])
 if err!=nil||len(raw)!=32{return Principal{},ErrInvalidSession}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,c.endpoint,nil)
 if err!=nil{return Principal{},ErrUnavailable}
 req.Header.Set("Authorization","Bearer "+parts[1])
 req.Header.Set(serviceauth.NameHeader,c.name)
 req.Header.Set(serviceauth.KeyHeader,c.key)
 req.Header.Set("Accept","application/json")
 resp,err:=c.http.Do(req)
 if err!=nil{return Principal{},ErrUnavailable}
 defer resp.Body.Close()
 if resp.StatusCode==http.StatusUnauthorized{return Principal{},ErrInvalidSession}
 if resp.StatusCode!=http.StatusOK{return Principal{},ErrUnavailable}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,(16<<10)+1))
 if err!=nil||len(data)>16<<10{return Principal{},ErrUnavailable}
 var p Principal
 if json.Unmarshal(data,&p)!=nil{return Principal{},ErrUnavailable}
 id,err:=hex.DecodeString(p.AccountID)
 if err!=nil||len(id)!=16||hex.EncodeToString(id)!=p.AccountID||p.Roles==nil||p.Permissions==nil||!p.HasPermission("account.self"){return Principal{},ErrUnavailable}
 return p,nil
}
