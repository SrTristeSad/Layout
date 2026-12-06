package gateway

import (
 "net/http"
 "net/http/httptest"
 "testing"
)
func TestUsersRoutes(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/profiles/by-username/alex"||r.Header.Get("Authorization")!="Bearer token"||r.Header.Get("X-User-ID")!=""||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("unsafe or incorrect proxy request")}
  w.WriteHeader(200)
 }));defer upstream.Close()
 h,err:=NewWithUsers(upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("GET","/api/v1/users/profiles/by-username/alex",nil)
 r.Header.Set("Authorization","Bearer token");r.Header.Set("X-User-ID","spoof");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatal(w.Code)}
 for _,path:=range []string{"/api/v1/users/internal/v1/session/introspect","/api/v1/users/profiles/by-username/a%2Fb"}{
  w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",path,nil));if w.Code!=404{t.Fatalf("%s: %d",path,w.Code)}
 }
}
