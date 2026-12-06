package admin

import (
 "context"
 "io"
 "net/http/httptest"
 "strings"
 "testing"
)
type fakeIdentity struct{calls int;path,auth string}
func(f *fakeIdentity) AdminRequest(_ context.Context,method,path,query,auth string,body io.Reader)(int,[]byte,error){
 f.calls++;f.path=path;f.auth=auth
 if method=="PUT"{return 204,nil,nil};return 200,[]byte(`{"items":[],"next_cursor":""}`),nil
}
func TestAdminRoutes(t *testing.T){
 f:=&fakeIdentity{};h:=New(f)
 send:=func(method,path,body string,auth bool,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("X-User-Role","admin")
  if auth{r.Header.Set("Authorization","Bearer token")};w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(path,w.Code,w.Body.String())}
 }
 send("GET","/accounts","",false,401)
 send("GET","/accounts","",true,200)
 send("PUT","/accounts/invalid/status","{}",true,404)
 send("PUT","/accounts/00112233445566778899aabbccddeeff/status",`{"suspended":true,"reason":"test"}`,true,204)
 send("POST","/events","{}",true,404)
 if f.calls!=2||f.path!="accounts/00112233445566778899aabbccddeeff/status"||f.auth!="Bearer token"{t.Fatal(f)}
}
