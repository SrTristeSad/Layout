package gateway

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestMediaRoutes(t *testing.T){
 id:="00112233445566778899aabbccddeeff"
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/files/"+id+"/content"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("invalid forwarding")}
  w.Header().Set("Content-Type","image/png");w.Write([]byte("image"))
 }));defer upstream.Close()
 h,err:=NewWithMedia(upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("GET","/api/v1/media/files/"+id+"/content",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200||w.Body.String()!="image"{t.Fatal(w.Code)}
 r=httptest.NewRequest("POST","/api/v1/media/files",strings.NewReader("x"));r.ContentLength=(8<<20)+1
 w=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=413{t.Fatal(w.Code)}
}
