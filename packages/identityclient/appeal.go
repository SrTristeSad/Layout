package identityclient

import(
 "context"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "io"
 "net/http"
 "net/url"
 "strings"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
// Restricted tokens intentionally return only a subject, never a Principal.
func(c *Client) AppealSubject(ctx context.Context,authorization string)(string,error){
 if c.name!="moderation"{return "",ErrUnavailable}
 parts:=strings.Fields(authorization)
 if len(parts)!=2||!strings.EqualFold(parts[0],"Bearer")||len(parts[1])!=43{return "",ErrInvalidSession}
 raw,err:=base64.RawURLEncoding.Strict().DecodeString(parts[1]);if err!=nil||len(raw)!=32{return "",ErrInvalidSession}
 u,err:=url.Parse(c.endpoint);if err!=nil{return "",ErrUnavailable};u.Path="/internal/v1/appeals/introspect"
 r,err:=http.NewRequestWithContext(ctx,"POST",u.String(),nil);if err!=nil{return "",ErrUnavailable}
 r.Header.Set("Authorization","Bearer "+parts[1]);r.Header.Set(serviceauth.NameHeader,c.name);r.Header.Set(serviceauth.KeyHeader,c.key)
 resp,err:=c.http.Do(r);if err!=nil{return "",ErrUnavailable};defer resp.Body.Close()
 if resp.StatusCode==401{return "",ErrInvalidSession};if resp.StatusCode!=200{return "",ErrUnavailable}
 data,err:=io.ReadAll(io.LimitReader(resp.Body,4097));if err!=nil||len(data)>4096{return "",ErrUnavailable}
 var v struct{ID string `json:"account_id"`;Scope string `json:"scope"`}
 if json.Unmarshal(data,&v)!=nil||v.Scope!="moderation.appeal"{return "",ErrUnavailable}
 id,err:=hex.DecodeString(v.ID);if err!=nil||len(id)!=16||hex.EncodeToString(id)!=v.ID{return "",ErrUnavailable}
 return v.ID,nil
}
