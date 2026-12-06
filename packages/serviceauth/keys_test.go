package serviceauth

import (
 "net/http/httptest"
 "strings"
 "testing"
)
func TestKeyring(t *testing.T){
 key:=strings.Repeat("ab",32)
 k,err:=Parse(`{"users":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("POST","/",nil)
 if _,ok:=k.Authenticate(r);ok{t.Fatal("anonymous caller accepted")}
 r.Header.Set(NameHeader,"users");r.Header.Set(KeyHeader,key)
 if name,ok:=k.Authenticate(r);!ok||name!="users"{t.Fatal("valid caller rejected")}
 r.Header.Set(NameHeader,"posts")
 if _,ok:=k.Authenticate(r);ok{t.Fatal("wrong service accepted")}
 r.Header.Set(NameHeader,"users");r.Header.Set(KeyHeader,strings.Repeat("cd",32))
 if _,ok:=k.Authenticate(r);ok{t.Fatal("wrong key accepted")}
 r.Header.Set(KeyHeader,key);r.Header.Add(KeyHeader,key)
 if _,ok:=k.Authenticate(r);ok{t.Fatal("ambiguous key accepted")}
 for _,v:=range []string{"null",`{"Users":"`+key+`"}`,`{"users":"short"}`,`{"users":"`+key+`","posts":"`+key+`"}`}{
  if _,err:=Parse(v);err==nil{t.Fatal("invalid config accepted")}
 }
 empty,err:=Parse("");if err!=nil{t.Fatal(err)}
 r.Header.Set(KeyHeader,key)
 if _,ok:=empty.Authenticate(r);ok{t.Fatal("disabled keyring accepted caller")}
}
