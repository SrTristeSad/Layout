package identityclient

import (
 "context"
 "errors"
 "fmt"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func TestIntrospection(t *testing.T){
 key:=strings.Repeat("ab",32)
 bearer:="Bearer "+strings.Repeat("A",43)
 status:=200
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="POST"||r.URL.Path!="/internal/v1/session/introspect"||r.Header.Get("Authorization")!=bearer||r.Header.Get(serviceauth.NameHeader)!="users"||r.Header.Get(serviceauth.KeyHeader)!=key{t.Error("invalid internal request")}
  w.WriteHeader(status)
  if status==200{fmt.Fprint(w,`{"account_id":"00112233445566778899aabbccddeeff","roles":["user"],"permissions":["account.self"]}`)}
 }))
 defer srv.Close()
 c,err:=New(srv.URL,"users",key);if err!=nil{t.Fatal(err)}
 p,err:=c.Introspect(context.Background(),bearer)
 if err!=nil||!p.HasPermission("account.self")||p.HasPermission("administration.access"){t.Fatalf("unexpected principal: %+v %v",p,err)}
 status=401
 if _,err=c.Introspect(context.Background(),bearer);!errors.Is(err,ErrInvalidSession){t.Fatal(err)}
 status=403
 if _,err=c.Introspect(context.Background(),bearer);!errors.Is(err,ErrUnavailable){t.Fatal(err)}
 if _,err=c.Introspect(context.Background(),"bad");!errors.Is(err,ErrInvalidSession){t.Fatal(err)}
}
func TestOriginAndRedirect(t *testing.T){
 key:=strings.Repeat("ab",32)
 for _,origin:=range []string{"http://example.com","http://localhost:8081","https://name:pass@example.com","https://example.com/path","https://example.com?x=1"}{
  if _,err:=New(origin,"users",key);err==nil{t.Errorf("accepted %s",origin)}
 }
 target:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){t.Error("redirect followed")}))
 defer target.Close()
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Redirect(w,r,target.URL,307)}))
 defer srv.Close()
 c,err:=New(srv.URL,"users",key);if err!=nil{t.Fatal(err)}
 if _,err=c.Introspect(context.Background(),"Bearer "+strings.Repeat("A",43));!errors.Is(err,ErrUnavailable){t.Fatal(err)}
}
