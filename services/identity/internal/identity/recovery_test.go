package identity

import (
 "context"
 "crypto/sha256"
 "encoding/base64"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

type actionMemory struct{ hash []byte; purpose string; used bool }
func(a *actionMemory) IssueAction(_ context.Context,_ string,purpose string,hash []byte,_ time.Time)error{a.hash=hash;a.purpose=purpose;a.used=false;return nil}
func(a *actionMemory) ConsumeAction(_ context.Context,purpose string,hash []byte,_ Credential)error{
 if a.used||a.purpose!=purpose||string(a.hash)!=string(hash){return ErrMissing};a.used=true;return nil
}
type captureMail struct{ body string }
func(m *captureMail) Send(_ context.Context,_,_,body string)error{m.body=body;return nil}
func TestRecoveryActions(t *testing.T){
 a:=&actionMemory{};m:=&captureMail{};s:=NewRecovery(a,m);h:=New(&memory{},s)
 r:=httptest.NewRequest("POST","/internal/v1/password/reset/request",strings.NewReader(`{"email":"a@example.com"}`));r.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=202{t.Fatal(w.Code)}
 select{case job:=<-s.queue:if err:=s.deliver(context.Background(),job);err!=nil{t.Fatal(err)}
 default:t.Fatal("no job")}
 fields:=strings.Fields(m.body);token:=fields[4]
 hash:=sha256.Sum256([]byte(token));if string(hash[:])!=string(a.hash){t.Fatal("token digest mismatch")}
 send:=func(path,body string,want int){
  t.Helper();r:=httptest.NewRequest("POST","/internal/v1/"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 send("email/verification/confirm",`{"token":"`+token+`"}`,400)
 send("password/reset/confirm",`{"token":"`+token+`","password":"new long password"}`,204)
 send("password/reset/confirm",`{"token":"`+token+`","password":"new long password"}`,400)
 if err:=s.deliver(context.Background(),mailJob{"a@example.com","verify"});err!=nil{t.Fatal(err)}
 token=strings.Fields(m.body)[4]
 if raw,err:=base64.RawURLEncoding.DecodeString(token);err!=nil||len(raw)!=32{t.Fatal("invalid generated token")}
 send("email/verification/confirm",`{"token":"`+token+`"}`,204)
}
