package socialclient

import (
 "context"
 "encoding/json"
 "io"
 "net/http"
 "net/url"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
// BlockedPeers is scoped to Notifications. The complete bounded bilateral
// set enables SQL filtering before inbox pagination and unread counting.
func(c *Client) BlockedPeers(ctx context.Context,viewer string)([]string,error){
 if c.name!="notifications"||!idPattern.MatchString(viewer){return nil,ErrUnavailable}
 u,err:=url.Parse(c.endpoint);if err!=nil{return nil,ErrUnavailable}
 u.Path="/internal/v1/blocked-peers/"+viewer
 req,err:=http.NewRequestWithContext(ctx,"GET",u.String(),nil);if err!=nil{return nil,ErrUnavailable}
 req.Header.Set(serviceauth.NameHeader,c.name);req.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(req);if err!=nil{return nil,ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode!=200{return nil,ErrUnavailable}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,256<<10+1));if err!=nil||len(raw)>256<<10{return nil,ErrUnavailable}
 var peers []string
 if json.Unmarshal(raw,&peers)!=nil||peers==nil||len(peers)>5000{return nil,ErrUnavailable}
 for _,id:=range peers{if !idPattern.MatchString(id)||id==viewer{return nil,ErrUnavailable}}
 return peers,nil
}
