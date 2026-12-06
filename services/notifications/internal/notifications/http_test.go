package notifications

import (
 "context"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type authFake struct{}
func(authFake) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:a,Permissions:[]string{"account.self"}},nil}
type storeFake struct{Store;events int;owner string}
func(s *storeFake) Ingest(context.Context,string,notificationkit.Event)error{s.events++;return nil}
func(s *storeFake) Count(_ context.Context,owner string)(int64,error){s.owner=owner;return 1,nil}
func TestNotificationAPI(t *testing.T){
 key:=strings.Repeat("ab",32);keys,err:=serviceauth.Parse(`{"chat":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 s:=&storeFake{};h:=New(s,authFake{},keys)
 event:=notificationkit.MessageEvent(c,b,a,c);data,_:=json.Marshal(event)
 send:=func(method,path,body string,internal,auth bool,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  r.Header.Set("X-User-ID",b)
  if internal{r.Header.Set(serviceauth.NameHeader,"chat");r.Header.Set(serviceauth.KeyHeader,key)}
  if auth{r.Header.Set("Authorization","Bearer test")}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 send("POST","events",string(data),false,true,403)
 send("POST","events",string(data),true,false,204)
 event.Kind="reaction";data,_=json.Marshal(event);send("POST","events",string(data),true,false,400)
 send("GET","unread-count","",false,false,401)
 send("GET","unread-count","",false,true,200)
 if s.events!=1||s.owner!=a{t.Fatal("incorrect scope")}
}
