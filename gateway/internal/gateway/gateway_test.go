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

func TestRateLimitIgnoresForwardedHeader(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(200)}))
 defer upstream.Close()
 h,err:=New(upstream.URL);if err!=nil{t.Fatal(err)}
 for i:=0;i<21;i++{
  r:=httptest.NewRequest("POST","/api/v1/identity/login",nil)
  r.RemoteAddr="192.0.2.1:12345"
  r.Header.Set("X-Forwarded-For",strings.Repeat("1",i+1))
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  want:=200;if i==20{want=429}
  if w.Code!=want{t.Fatalf("attempt %d: %d",i,w.Code)}
  if want==429 && w.Header().Get("Retry-After")==""{t.Fatal("missing Retry-After")}
 }
 r:=httptest.NewRequest("POST","/api/v1/identity/login",nil);r.RemoteAddr="192.0.2.2:12345"
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatal("unrelated client blocked")}
}
func TestLogoutAllForwardsBearer(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/logout-all"||r.Header.Get("Authorization")!="Bearer token"{http.Error(w,"bad forwarding",400);return};w.WriteHeader(204)
 }))
 defer upstream.Close()
 h,err:=New(upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("POST","/api/v1/identity/logout-all",nil);r.Header.Set("Authorization","Bearer token")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=204{t.Fatalf("got %d",w.Code)}
}

func TestInternalCredentialsNotForwarded(t *testing.T){
 calls:=0
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls++
  if r.Header.Get("X-Layout-Service")!=""||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("internal credentials forwarded")}
  w.WriteHeader(200)
 }))
 defer upstream.Close()
 h,err:=New(upstream.URL);if err!=nil{t.Fatal(err)}
 for _,path:=range []string{"/api/v1/identity/session/introspect","/internal/v1/session/introspect","/api/v1/identity/login"}{
  r:=httptest.NewRequest("POST",path,nil)
  r.Header.Set("X-Layout-Service","users");r.Header.Set("X-Layout-Service-Key","untrusted")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  want:=404;if path=="/api/v1/identity/login"{want=200}
  if w.Code!=want{t.Fatalf("%s: %d",path,w.Code)}
 }
 if calls!=1{t.Fatalf("unexpected upstream calls: %d",calls)}
}
