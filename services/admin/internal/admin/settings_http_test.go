package admin

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type settingsFake struct{SettingsStore;v platformconfig.Config}
func(s *settingsFake) Get(context.Context)(platformconfig.Config,error){return s.v,nil}
func(s *settingsFake) Set(_ context.Context,_ string,v platformconfig.Config)(platformconfig.Config,error){if v.Revision!=s.v.Revision{return platformconfig.Config{},ErrConflict};v.Revision++;s.v=v;return v,nil}
type authFake struct{admin bool}
func(a *authFake) Introspect(context.Context,string)(identityclient.Principal,error){
 p:=identityclient.Principal{AccountID:"00112233445566778899aabbccddeeff",Permissions:[]string{"account.self"}}
 if a.admin{p.Permissions=append(p.Permissions,"administration.access")};return p,nil
}
func TestSettingsRoutes(t *testing.T){
 key:=strings.Repeat("ab",32);keys,err:=serviceauth.Parse(`{"gateway":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 s:=&settingsFake{v:platformconfig.Config{Name:"Layout",Registration:true,Chat:true,Community:true,Revision:1}}
 auth:=&authFake{};h:=NewWithSettings(&fakeIdentity{},s,auth,keys)
 send:=func(method,path,body string,internal,session bool,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  if session{r.Header.Set("Authorization","Bearer test")}
  if internal{r.Header.Set(serviceauth.NameHeader,"gateway");r.Header.Set(serviceauth.KeyHeader,key)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(path,w.Code,w.Body.String())}
 }
 send("GET","runtime-config","",false,true,403)
 send("GET","runtime-config","",true,false,200)
 send("GET","settings","",false,false,401)
 send("GET","settings","",false,true,403)
 auth.admin=true
 send("GET","settings","",false,true,200)
 send("PUT","settings",`{"name":"New","revision":1}`,false,true,400)
 body:=`{"name":"New","registration_enabled":false,"maintenance":true,"chat_enabled":false,"community_enabled":true,"revision":1}`
 send("PUT","settings",body,false,true,200)
 send("PUT","settings",body,false,true,409)
 if s.v.Name!="New"||!s.v.Maintenance||s.v.Revision!=2{t.Fatal(s.v)}
}
