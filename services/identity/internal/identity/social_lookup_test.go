package identity

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type lookupMemory struct{memory}
func(*lookupMemory) AccountExists(_ context.Context,id string)(bool,error){return id=="00112233445566778899aabbccddeeff",nil}
func TestSocialLookup(t *testing.T){
 key:=strings.Repeat("ab",32);other:=strings.Repeat("cd",32)
 keys,err:=serviceauth.Parse(`{"social":"`+key+`","users":"`+other+`"}`);if err!=nil{t.Fatal(err)}
 srv:=httptest.NewServer(NewWithServices(&lookupMemory{},nil,nil,keys));defer srv.Close()
 c,err:=identityclient.New(srv.URL,"social",key);if err!=nil{t.Fatal(err)}
 if ok,err:=c.AccountExists(context.Background(),"00112233445566778899aabbccddeeff");err!=nil||!ok{t.Fatal(ok,err)}
 if ok,err:=c.AccountExists(context.Background(),"11112233445566778899aabbccddeeff");err!=nil||ok{t.Fatal(ok,err)}
 c,err=identityclient.New(srv.URL,"users",other);if err!=nil{t.Fatal(err)}
 if _,err=c.AccountExists(context.Background(),"00112233445566778899aabbccddeeff");err!=identityclient.ErrUnavailable{t.Fatal("unauthorized lookup",err)}
}
