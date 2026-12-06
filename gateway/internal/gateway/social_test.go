package gateway

import (
 "net/http"
 "net/http/httptest"
 "testing"
)
func TestSocialRoutes(t *testing.T){
 id:="00112233445566778899aabbccddeeff"
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/relationships/"+id+"/follow"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""||r.Header.Get("X-User-ID")!=""{t.Error("incorrect proxy")}
  w.WriteHeader(204)
 }));defer upstream.Close()
 h,err:=NewWithSocial(upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("POST","/api/v1/social/relationships/"+id+"/follow",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof");r.Header.Set("X-User-ID","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=204{t.Fatal(w.Code)}
 for _,path:=range []string{"/api/v1/social/accounts/"+id+"/exists","/api/v1/identity/accounts/"+id+"/exists"}{
  w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",path,nil));if w.Code!=404{t.Fatalf("internal route exposed: %d",w.Code)}
 }
}
