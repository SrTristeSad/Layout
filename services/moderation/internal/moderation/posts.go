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
// bypass post visibility. The evidence snapshot is bounded to text.
func(c *PostClient) Author(ctx context.Context,id,authorization string)(string,error){v,err:=c.fetchPost(ctx,id,authorization);return v.Author,err}
func(c *PostClient) Snapshot(ctx context.Context,id,authorization string)(Snapshot,error){v,err:=c.fetchPost(ctx,id,authorization);if err==nil&&!v.Valid(){return Snapshot{},ErrState};return v,err}
func(c *PostClient) fetchPost(ctx context.Context,id,authorization string)(Snapshot,error){
 if !idPattern.MatchString(id){return Snapshot{},ErrTargetMissing}
 r,err:=http.NewRequestWithContext(ctx,"GET",c.origin+"/internal/v1/posts/"+id,nil);if err!=nil{return Snapshot{},err}
 r.Header.Set("Authorization",authorization)
 resp,err:=c.http.Do(r);if err!=nil{return Snapshot{},err};defer resp.Body.Close()
 if resp.StatusCode==404||resp.StatusCode==403{return Snapshot{},ErrTargetMissing}
 if resp.StatusCode!=200{return Snapshot{},ErrState}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,65537));if err!=nil||len(raw)>65536{return Snapshot{},ErrState}
 var v Snapshot
 if json.Unmarshal(raw,&v)!=nil||v.ID!=id||!idPattern.MatchString(v.Author){return Snapshot{},ErrState}
 return v,nil
}

type EnforcementClient struct{posts *PostClient;key string;identity *PostClient;identityKey string}
func NewEnforcementClient(posts *PostClient,key string)(*EnforcementClient,error){
 if posts==nil||!serviceauth.ValidCredential("moderation",key){return nil,ErrState};return &EnforcementClient{posts:posts,key:key},nil
}
func(c *EnforcementClient) WithIdentity(origin,key string)error{
 if !serviceauth.ValidCredential("moderation",key){return ErrState}
 client,err:=NewPostClient(origin);if err!=nil{return err}
 c.identity=client;c.identityKey=key;return nil
}
func(c *EnforcementClient) Apply(ctx context.Context,cmd Command)(string,error){
 if !idPattern.MatchString(cmd.PostID){return "",ErrState}
 data,err:=json.Marshal(cmd);if err!=nil{return "",err}
 client,key,path:=c.posts,c.key,"/internal/v1/platform-moderation/posts/"
 if cmd.TargetType=="account"{
  if c.identity==nil||cmd.PostID!=cmd.Subject{return "",ErrState}
  client,key,path=c.identity,c.identityKey,"/internal/v1/platform-moderation/accounts/"
 }else if cmd.TargetType!="post"{return "",ErrState}
 r,err:=http.NewRequestWithContext(ctx,"PUT",client.origin+path+cmd.PostID,bytes.NewReader(data));if err!=nil{return "",err}
 r.Header.Set("Content-Type","application/json");r.Header.Set(serviceauth.NameHeader,"moderation");r.Header.Set(serviceauth.KeyHeader,key)
 resp,err:=client.http.Do(r);if err!=nil{return "",err};defer resp.Body.Close()
 switch resp.StatusCode{case 204:return "applied",nil;case 404:return "target_missing",nil;case 409:return "conflict",nil;default:return "",ErrState}
}
