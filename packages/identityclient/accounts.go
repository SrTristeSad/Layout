package identityclient

import (
 "context"
 "encoding/hex"
 "net/http"
 "net/url"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func(c *Client) AccountExists(ctx context.Context,id string)(bool,error){
 raw,err:=hex.DecodeString(id)
 if err!=nil||len(raw)!=16||hex.EncodeToString(raw)!=id{return false,ErrConfig}
 u,err:=url.Parse(c.endpoint);if err!=nil{return false,ErrUnavailable}
 u.Path="/internal/v1/accounts/"+id+"/exists"
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,u.String(),nil);if err!=nil{return false,ErrUnavailable}
 req.Header.Set(serviceauth.NameHeader,c.name);req.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(req);if err!=nil{return false,ErrUnavailable};defer resp.Body.Close()
 switch resp.StatusCode{case 204:return true,nil;case 404:return false,nil;default:return false,ErrUnavailable}
}
