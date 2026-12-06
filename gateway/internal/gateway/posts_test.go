package gateway

import (
 "net/http"
 "net/http/httptest"
 "testing"
)
func TestPostsRoutes(t *testing.T){
 id:="00112233445566778899aabbccddeeff"
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/posts/"+id+"/reaction"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("incorrect proxy")}
  w.WriteHeader(204)
 }));defer upstream.Close()
 h,err:=NewWithPosts(upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("PUT","/api/v1/content/posts/"+id+"/reaction",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=204{t.Fatal(w.Code)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("POST","/api/v1/social/access/check",nil));if w.Code!=404{t.Fatal("internal access route exposed",w.Code)}
}
