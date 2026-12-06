package identity

import (
 "context"
 "crypto/sha256"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

type memory struct{ c Credential; token []byte; expires time.Time }
func(m *memory) Ping(context.Context)error{return nil}
func(m *memory) Create(_ context.Context,c Credential)error{if m.c.ID!=""{return ErrConflict};m.c=c;return nil}
func(m *memory) Credential(_ context.Context,email string)(Credential,error){if m.c.Email==email{return m.c,nil};return Credential{},ErrMissing}
func(m *memory) CreateSession(_ context.Context,hash []byte,_ string,_ int64,expires time.Time)error{m.token=hash;m.expires=expires;return nil}
func(m *memory) Session(_ context.Context,hash []byte)(Account,error){if string(hash)==string(m.token)&&time.Now().Before(m.expires){return m.c.Account,nil};return Account{},ErrMissing}
func(m *memory) Revoke(_ context.Context,hash []byte)error{if string(hash)==string(m.token){m.token=nil};return nil}
func(m *memory) RevokeAll(_ context.Context,hash []byte)error{if string(hash)!=string(m.token)||!time.Now().Before(m.expires){return ErrMissing};m.token=nil;return nil}
func TestLifecycle(t *testing.T){
 m:=&memory{};h:=New(m)
 send:=func(method,path,body,token string,code int)*httptest.ResponseRecorder{
  t.Helper()
  r:=httptest.NewRequest(method,"/internal/v1/"+path,strings.NewReader(body))
  r.Header.Set("Content-Type","application/json")
  if token!=""{r.Header.Set("Authorization","Bearer "+token)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=code{t.Fatalf("%s: got %d want %d: %s",path,w.Code,code,w.Body.String())}
  return w
 }
 good:=`{"email":"TEST@example.com","password":"long password 123"}`
 send("GET","status","","",200)
 send("POST","register",`{"email":"test@example.com","password":"short"}`,"",400)
 send("POST","register",good,"",201)
 if m.c.Email!="test@example.com"||len(m.c.Salt)!=16||len(m.c.Hash)!=32{t.Fatal("invalid stored credential")}
 send("POST","register",good,"",409)
 send("POST","login",`{"email":"test@example.com","password":"wrong password"}`,"",401)
 send("POST","login",`{"email":"other@example.com","password":"wrong password"}`,"",401)
 w:=send("POST","login",good,"",200)
 var result struct{Token string `json:"access_token"`}
 if json.Unmarshal(w.Body.Bytes(),&result)!=nil||len(result.Token)!=43{t.Fatal("missing token")}
 digest:=sha256.Sum256([]byte(result.Token))
 if string(m.token)!=string(digest[:]){t.Fatal("token not hashed")}
 send("GET","me","","",401)
 send("GET","me","",result.Token,200)
 m.expires=time.Now().Add(-time.Hour)
 send("GET","me","",result.Token,401)
 m.expires=time.Now().Add(time.Hour)
 send("POST","logout","",result.Token,204)
 send("GET","me","",result.Token,401)
 send("POST","logout-all","",result.Token,401)
 w=send("POST","login",good,"",200)
 if json.Unmarshal(w.Body.Bytes(),&result)!=nil{t.Fatal("invalid login")}
 send("POST","logout-all","",result.Token,204)
 send("GET","me","",result.Token,401)
}
