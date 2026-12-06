package identityclient

import (
 "context"
 "io"
 "net/http"
 "net/url"
)

// AdminRequest uses the existing TLS-restricted client and service key.
// Only fixed admin routes are selected by the Administration Service.
func(c *Client) AdminRequest(ctx context.Context,method,path,query,authorization string,body io.Reader)(int,[]byte,error){
 if c.name!="admin"{return 0,nil,ErrUnavailable}
 u,err:=url.Parse(c.endpoint);if err!=nil{return 0,nil,ErrUnavailable}
 u.Path="/internal/v1/admin/"+path;u.RawQuery=query
 r,err:=http.NewRequestWithContext(ctx,method,u.String(),body);if err!=nil{return 0,nil,ErrUnavailable}
 r.Header.Set("Authorization",authorization)
 r.Header.Set("Content-Type","application/json")
 r.Header.Set("X-Layout-Service",c.name);r.Header.Set("X-Layout-Service-Key",c.key)
 resp,err:=c.http.Do(r);if err!=nil{return 0,nil,ErrUnavailable};defer resp.Body.Close()
 switch resp.StatusCode{case 200,204,400,401,403,404,409,415,429,503:default:return 0,nil,ErrUnavailable}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,(256<<10)+1));if err!=nil||len(data)>256<<10{return 0,nil,ErrUnavailable}
 return resp.StatusCode,data,nil
}
