package moderation

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func TestAccountEnforcementClient(t *testing.T){
 key:=strings.Repeat("ab",32)
 expiry:=time.Now().UTC().Truncate(time.Microsecond).Add(time.Hour)
 calls:=0
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls++
  if r.Method!="PUT"||r.URL.Path!="/internal/v1/platform-moderation/accounts/"+b||r.Header.Get(serviceauth.NameHeader)!="moderation"||r.Header.Get(serviceauth.KeyHeader)!=key||r.Header.Get("Authorization")!=""{t.Error("incorrect command routing")}
  var v Command
  if err:=json.NewDecoder(r.Body).Decode(&v);err!=nil||v.CaseID!=c||v.Subject!=b||v.Actor!=d||v.Version!=1||!v.Active||v.ExpiresAt==nil||!v.ExpiresAt.Equal(expiry){t.Error(v,err)}
  w.WriteHeader(204)
 }));defer srv.Close()
 post,err:=NewPostClient(srv.URL);if err!=nil{t.Fatal(err)}
 client,err:=NewEnforcementClient(post,key);if err!=nil{t.Fatal(err)}
 if err=client.WithIdentity(srv.URL,key);err!=nil{t.Fatal(err)}
 cmd:=Command{CaseID:c,Subject:b,Actor:d,Version:1,Active:true,PostID:b,TargetType:"account",ExpiresAt:&expiry}
 out,err:=client.Apply(context.Background(),cmd);if err!=nil||out!="applied"||calls!=1{t.Fatal(out,err,calls)}
 cmd.PostID=a
 if _,err=client.Apply(context.Background(),cmd);err==nil||calls!=1{t.Fatal("mismatched account accepted",err)}
}
