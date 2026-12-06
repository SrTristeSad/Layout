package feedkit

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
 "time"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
var ErrUnavailable=errors.New("feed dependency unavailable")
var ErrGraphLimit=errors.New("feed graph limit exceeded")
type Client struct{
 origin,key string
 http *http.Client
}
func NewClient(origin,key string)(*Client,error){
 u,err:=url.Parse(origin)
 if !serviceauth.ValidCredential("feed",key)||err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 if u.Scheme=="http"{ip,e:=netip.ParseAddr(u.Hostname());if e!=nil||!ip.IsLoopback(){return nil,ErrUnavailable}}else if u.Scheme!="https"{return nil,ErrUnavailable}
 u.Path=""
 tr:=&http.Transport{DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},TLSHandshakeTimeout:2*time.Second,ResponseHeaderTimeout:3*time.Second,IdleConnTimeout:60*time.Second,MaxIdleConns:32,MaxIdleConnsPerHost:16,MaxResponseHeaderBytes:16<<10}
 return &Client{origin:u.String(),key:key,http:&http.Client{Transport:tr,Timeout:4*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) request(ctx context.Context,method,path string,in,out any,max int64)error{
 var body io.Reader
 if in!=nil{data,err:=json.Marshal(in);if err!=nil{return ErrUnavailable};body=bytes.NewReader(data)}
 req,err:=http.NewRequestWithContext(ctx,method,c.origin+path,body);if err!=nil{return ErrUnavailable}
 req.Header.Set(serviceauth.NameHeader,"feed");req.Header.Set(serviceauth.KeyHeader,c.key)
 if in!=nil{req.Header.Set("Content-Type","application/json")}
 resp,err:=c.http.Do(req);if err!=nil{return ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode==409&&method=="GET"{return ErrGraphLimit}
 if resp.StatusCode!=200{return ErrUnavailable}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,max+1));if err!=nil||int64(len(data))>max||json.Unmarshal(data,out)!=nil{return ErrUnavailable}
 return nil
}
func(c *Client) Authors(ctx context.Context,viewer string)([]Author,error){
 if !ID.MatchString(viewer){return nil,ErrUnavailable}
 var items []Author
 if err:=c.request(ctx,"GET","/internal/v1/feed/authors/"+viewer,nil,&items,128<<10);err!=nil{return nil,err}
 if items==nil||!(Query{Viewer:viewer,Authors:items,Limit:1}).Valid(){return nil,ErrUnavailable}
 return items,nil
}
func(c *Client) Posts(ctx context.Context,q Query)([]Post,error){
 if !q.Valid(){return nil,ErrUnavailable}
 var items []Post
 if err:=c.request(ctx,"POST","/internal/v1/feed/posts",q,&items,4<<20);err!=nil{return nil,err}
 if items==nil||len(items)>q.Limit{return nil,ErrUnavailable}
 allowed:=map[string]bool{};for _,a:=range q.Authors{allowed[a.ID]=a.Friend}
 prev,_:=Decode(q.Before)
 for _,p:=range items{
  if !ID.MatchString(p.ID)||!ID.MatchString(p.AuthorID)||p.CreatedAt.IsZero()||!Allowed(q.Viewer,allowed,p){return nil,ErrUnavailable}
  if !prev.Time.IsZero()&&(p.CreatedAt.After(prev.Time)||(p.CreatedAt.Equal(prev.Time)&&p.ID>=prev.ID)){return nil,ErrUnavailable}
  prev=Cursor{Time:p.CreatedAt,ID:p.ID}
 }
 return items,nil
}
