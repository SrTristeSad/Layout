package moderation

import (
 "context"
 "bytes"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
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

type EnforcementClient struct{posts *PostClient;key string}
func NewEnforcementClient(posts *PostClient,key string)(*EnforcementClient,error){
 if posts==nil||!serviceauth.ValidCredential("moderation",key){return nil,ErrState};return &EnforcementClient{posts,key},nil
}
func(c *EnforcementClient) Apply(ctx context.Context,cmd Command)(string,error){
 if !idPattern.MatchString(cmd.PostID){return "",ErrState}
 data,err:=json.Marshal(cmd);if err!=nil{return "",err}
 r,err:=http.NewRequestWithContext(ctx,"PUT",c.posts.origin+"/internal/v1/platform-moderation/posts/"+cmd.PostID,bytes.NewReader(data));if err!=nil{return "",err}
 r.Header.Set("Content-Type","application/json");r.Header.Set(serviceauth.NameHeader,"moderation");r.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.posts.http.Do(r);if err!=nil{return "",err};defer resp.Body.Close()
 switch resp.StatusCode{case 204:return "applied",nil;case 404:return "target_missing",nil;case 409:return "conflict",nil;default:return "",ErrState}
}
