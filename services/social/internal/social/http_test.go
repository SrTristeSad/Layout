package social

import (
 "context"
 "net/http/httptest"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type testIdentity struct{exists bool;err error}
func(i *testIdentity) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:a,Permissions:[]string{"account.self"}},i.err}
func(i *testIdentity) AccountExists(context.Context,string)(bool,error){return i.exists,nil}
type testStore struct{actor,target,op string}
func(s *testStore) Ping(context.Context)error{return nil}
func(s *testStore) Change(_ context.Context,actor,target,op string)error{s.actor=actor;s.target=target;s.op=op;return nil}
func(s *testStore) State(context.Context,string,string)(State,error){return State{Friendship:"none"},nil}
func(s *testStore) List(context.Context,string,string,string,int)([]string,error){return []string{},nil}
func(s *testStore) Counts(context.Context,string)(Counts,error){return Counts{},nil}
func TestRelationshipAPI(t *testing.T){
 s:=&testStore{};i:=&testIdentity{exists:true};h:=New(s,i)
 send:=func(method,path string,auth bool,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/"+path,nil);r.Header.Set("X-User-ID",b)
  if auth{r.Header.Set("Authorization","Bearer test")}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 send("POST","relationships/"+b+"/follow",false,401)
 i.err=identityclient.ErrUnavailable;send("POST","relationships/"+b+"/follow",true,503);i.err=nil
 send("POST","relationships/"+a+"/follow",true,400)
 i.exists=false;send("POST","relationships/"+b+"/follow",true,404)
 if s.op!=""{t.Fatal("invalid operation reached store")}
 i.exists=true;send("POST","relationships/"+b+"/follow",true,204)
 if s.actor!=a||s.target!=b||s.op!="follow"{t.Fatal("wrong authenticated actor")}
 send("GET","connections/followers?limit=51",true,400)
 send("GET","connections/followers",true,200)
 send("GET","counts",true,200)
}
