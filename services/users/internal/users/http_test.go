package users

import (
 "context"
 "errors"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
)
const owner="00112233445566778899aabbccddeeff"
const other="11112233445566778899aabbccddeeff"
type fakeAuth struct{ id string; err error }
func(a *fakeAuth) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:a.id,Permissions:[]string{"account.self"}},a.err}
type fakeStore struct{p Profile}
func(s *fakeStore) Ping(context.Context)error{return nil}
func(s *fakeStore) Create(_ context.Context,p Profile)(Profile,error){if s.p.AccountID!=""{return Profile{},ErrConflict};s.p=p;return p,nil}
func(s *fakeStore) Update(_ context.Context,p Profile)(Profile,error){if s.p.AccountID!=p.AccountID{return Profile{},ErrMissing};s.p=p;return p,nil}
func(s *fakeStore) Own(_ context.Context,id string)(Profile,error){if s.p.AccountID!=id{return Profile{},ErrMissing};return s.p,nil}
func(s *fakeStore) Visible(_ context.Context,id,name string)(Profile,error){if s.p.Username!=name||(s.p.Visibility=="private"&&s.p.AccountID!=id){return Profile{},ErrMissing};return s.p,nil}
func(s *fakeStore) Search(context.Context,string,string,int)([]Profile,error){if s.p.Visibility=="public"{return []Profile{s.p},nil};return []Profile{},nil}
func TestProfileAPI(t *testing.T){
 s:=&fakeStore{};a:=&fakeAuth{id:owner};h:=New(s,a)
 send:=func(method,path,body string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/"+path,strings.NewReader(body))
  r.Header.Set("Content-Type","application/json");r.Header.Set("Authorization","Bearer test");r.Header.Set("X-User-ID",other)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s %s: %d %s",method,path,w.Code,w.Body.String())};return w.Body.String()
 }
 body:=`{"username":"Alex_27","display_name":"Alex","bio":"hello"}`
 a.err=identityclient.ErrInvalidSession;send("POST","profiles",body,401)
 a.err=errors.New("unavailable");send("POST","profiles",body,503);a.err=nil
 send("POST","profiles",`{"username":"admin","display_name":"Alex"}`,400)
 send("POST","profiles",`{"username":"alex","display_name":"Alex","account_id":"fake"}`,400)
 send("POST","profiles",body,201)
 if s.p.AccountID!=owner||s.p.Username!="alex_27"||s.p.Visibility!="private"{t.Fatal("invalid defaults")}
 send("POST","profiles",body,409)
 send("GET","profiles/me","",200)
 a.id=other
 send("GET","profiles/by-username/alex_27","",404)
 if strings.Contains(send("GET","profiles/search?q=alex","",200),"alex_27"){t.Fatal("private profile leaked")}
 send("PUT","profiles/me",`{"username":"alex_27","display_name":"Other","visibility":"public"}`,404)
 a.id=owner
 send("PUT","profiles/me",`{"username":"alex_27","display_name":"Alex","visibility":"public"}`,200)
 a.id=other;send("GET","profiles/by-username/alex_27","",200)
 if !strings.Contains(send("GET","profiles/search?q=alex","",200),"alex_27"){t.Fatal("public profile missing")}
 send("GET","profiles/search?q=a","",400)
}
