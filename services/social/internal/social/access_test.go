package social

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type accessFake struct{Store}
func(accessFake) Check(_ context.Context,_ string,targets []string)(map[string]socialclient.Relation,error){
 out:=map[string]socialclient.Relation{};for _,id:=range targets{out[id]=socialclient.Relation{Blocked:true}};return out,nil
}
func TestAccessEndpoint(t *testing.T){
 key:=strings.Repeat("ab",32)
 keys,err:=serviceauth.Parse(`{"posts":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 h:=NewWithAccess(accessFake{},nil,keys)
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("POST","/internal/v1/access/check",nil));if w.Code!=403{t.Fatal(w.Code)}
 srv:=httptest.NewServer(h);defer srv.Close()
 client,err:=socialclient.New(srv.URL,key);if err!=nil{t.Fatal(err)}
 rel,err:=client.Check(context.Background(),a,[]string{b});if err!=nil||!rel[b].Blocked{t.Fatal(rel,err)}
}
