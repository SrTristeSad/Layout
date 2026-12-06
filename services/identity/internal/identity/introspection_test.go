package identity

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)

func TestInternalIntrospection(t *testing.T){
 key:=strings.Repeat("ab",32)
 keys,err:=serviceauth.Parse(`{"users":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 m:=&roleMemory{access:Access{AccountID:"00112233445566778899aabbccddeeff",Roles:[]string{"user"},Permissions:[]string{"account.self"}}}
 h:=NewWithServices(m,nil,nil,keys)
 token:="Bearer "+strings.Repeat("A",43)
 r:=httptest.NewRequest("POST","/internal/v1/session/introspect",nil)
 r.Header.Set("Authorization",token);r.Header.Set("X-User-Role","admin")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=403{t.Fatal("public caller accepted")}
 srv:=httptest.NewServer(h);defer srv.Close()
 client,err:=identityclient.New(srv.URL,"users",key);if err!=nil{t.Fatal(err)}
 p,err:=client.Introspect(context.Background(),token)
 if err!=nil||p.AccountID!=m.access.AccountID||p.HasPermission("administration.access"){t.Fatalf("invalid principal %+v %v",p,err)}
 // A new server represents a revoked session, avoiding shared mutable
 // test state between live HTTP handlers.
 revoked:=&roleMemory{err:ErrMissing}
 revokedSrv:=httptest.NewServer(NewWithServices(revoked,nil,nil,keys));defer revokedSrv.Close()
 client,err=identityclient.New(revokedSrv.URL,"users",key);if err!=nil{t.Fatal(err)}
 if _,err=client.Introspect(context.Background(),token);err!=identityclient.ErrInvalidSession{t.Fatal("revoked session accepted",err)}
 disabled:=httptest.NewRecorder()
 r=httptest.NewRequest(http.MethodPost,"/internal/v1/session/introspect",nil)
 r.Header.Set(serviceauth.NameHeader,"users");r.Header.Set(serviceauth.KeyHeader,key);r.Header.Set("Authorization",token)
 New(m).ServeHTTP(disabled,r);if disabled.Code!=403{t.Fatal("unconfigured internal auth accepted")}
}
