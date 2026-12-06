package moderation

import (
 "context"
 "crypto/tls"
 "encoding/json"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "time"
)
type PostClient struct{origin string;http *http.Client}
func NewPostClient(origin string)(*PostClient,error){
 u,err:=url.Parse(origin)
 if err!=nil||u==nil||u.Hostname()==""||u.User!=nil||u.Opaque!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.RawPath!=""||(u.Path!=""&&u.Path!="/"){return nil,ErrTargetMissing}
 if u.Scheme=="http"{ip,e:=netip.ParseAddr(u.Hostname());if e!=nil||!ip.IsLoopback(){return nil,ErrTargetMissing}}else if u.Scheme!="https"{return nil,ErrTargetMissing}
 u.Path=""
 tr:=&http.Transport{DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},ResponseHeaderTimeout:3*time.Second,IdleConnTimeout:30*time.Second,MaxResponseHeaderBytes:16<<10}
 return &PostClient{origin:u.String(),http:&http.Client{Transport:tr,Timeout:4*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
// Forward the reporter's session to the normal Posts read endpoint. Never
// bypass post visibility, and never persist the body in Moderation.
func(c *PostClient) Author(ctx context.Context,id,authorization string)(string,error){
 if !idPattern.MatchString(id){return "",ErrTargetMissing}
 r,err:=http.NewRequestWithContext(ctx,"GET",c.origin+"/internal/v1/posts/"+id,nil);if err!=nil{return "",err}
 r.Header.Set("Authorization",authorization)
 resp,err:=c.http.Do(r);if err!=nil{return "",err};defer resp.Body.Close()
 if resp.StatusCode==404||resp.StatusCode==403{return "",ErrTargetMissing}
 if resp.StatusCode!=200{return "",ErrState}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,65537));if err!=nil||len(raw)>65536{return "",ErrState}
 var v struct{ID string `json:"id"`;Author string `json:"author_id"`}
 if json.Unmarshal(raw,&v)!=nil||v.ID!=id||!idPattern.MatchString(v.Author){return "",ErrState}
 return v.Author,nil
}
