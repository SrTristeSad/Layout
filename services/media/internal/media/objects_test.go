package media

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func TestInternalObjects(t *testing.T){
 local,err:=NewLocal(t.TempDir());if err!=nil{t.Fatal(err)}
 f,data,err:=sanitize(sample(t),"image/png");if err!=nil{t.Fatal(err)}
 f.ID=id;f.OwnerID=a
 if err=local.Put(context.Background(),id,data);err!=nil{t.Fatal(err)}
 s:=&storeFake{f:f}
 key:=strings.Repeat("ab",32)
 keys,err:=serviceauth.Parse(`{"posts":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 h:=NewWithServices(s,local,nil,keys)
 r:=httptest.NewRequest("GET","/internal/v1/objects/"+a+"/"+id,nil)
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=403{t.Fatal(w.Code)}
 srv:=httptest.NewServer(h);defer srv.Close()
 client,err:=mediaclient.New(srv.URL,"posts",key);if err!=nil{t.Fatal(err)}
 if err=client.Exists(context.Background(),a,id);err!=nil{t.Fatal(err)}
 if err=client.Exists(context.Background(),b,id);err!=mediaclient.ErrMissing{t.Fatal("wrong owner",err)}
 obj,err:=client.Open(context.Background(),a,id);if err!=nil{t.Fatal(err)}
 defer obj.Body.Close()
 if obj.Type!="image/png"||obj.Size!=int64(len(data)){t.Fatal("bad object")}
}
