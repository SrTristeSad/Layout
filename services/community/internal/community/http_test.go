package community

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type authFake struct{}
func(authFake) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:a,Permissions:[]string{"account.self"}},nil}
type storeFake struct{Store;created Community}
func(s *storeFake) Create(_ context.Context,v Community)(Community,error){s.created=v;v.Role="owner";return v,nil}
func TestCommunityAPI(t *testing.T){
 s:=&storeFake{};h:=New(s,authFake{})
 send:=func(method,path,body string,auth bool,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/communities"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("X-User-ID",b)
  if auth{r.Header.Set("Authorization","Bearer test")};w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 send("POST","",`{"kind":"group","name":"group"}`,false,401)
 send("POST","",`{"kind":"group","name":"group","owner_id":"fake"}`,true,400)
 send("POST","",`{"kind":"page","name":"page"}`,true,201)
 if s.created.OwnerID!=a||s.created.Visibility!="private"||s.created.Kind!="page"{t.Fatal(s.created)}
 send("GET","/invalid","",true,404)
 send("GET","?limit=51","",true,400)
 send("PUT","/"+c+"/members/"+b,`{"action":"owner"}`,true,400)
}
