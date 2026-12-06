package gateway

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestRouting(t *testing.T) {
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/status" || r.Header.Get("X-User-ID")!="" || r.Header.Get("Authorization")!="" {
   http.Error(w,"bad request",400); return
  }
  w.Write([]byte("identity"))
 }))
 h,err:=New(upstream.URL)
 if err!=nil { t.Fatal(err) }
 for _,tc:=range []struct{method,path string; code int; body string}{
  {"GET","/healthz",200,"gateway"},
  {"GET","/api/v1",200,"Layout"},
  {"GET","/api/v1/identity/status",200,"identity"},
  {"POST","/api/v1/identity/status",405,""},
  {"GET","/missing",404,""},
 }{
  w:=httptest.NewRecorder()
  r:=httptest.NewRequest(tc.method,tc.path,nil)
  r.Header.Set("X-User-ID","spoofed")
  r.Header.Set("Authorization","Bearer fake")
  h.ServeHTTP(w,r)
  if w.Code!=tc.code || !strings.Contains(w.Body.String(),tc.body) { t.Errorf("%s %s: %d %s",tc.method,tc.path,w.Code,w.Body.String()) }
 }
 upstream.Close()
 w:=httptest.NewRecorder()
 h.ServeHTTP(w,httptest.NewRequest("GET","/api/v1/identity/status",nil))
 if w.Code!=502 { t.Fatalf("expected 502, got %d",w.Code) }
}
func TestInvalidUpstream(t *testing.T){
 for _,u:=range []string{"","ftp://localhost","http://","http://user:pass@localhost","http://localhost/path"}{
  if _,err:=New(u);err==nil{t.Errorf("accepted %q",u)}
 }
}
