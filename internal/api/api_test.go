package api

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestRoutes(t *testing.T) {
 for _, tc := range []struct{ method, path string; status int }{
  {"GET","/healthz",200}, {"GET","/api/v1",200},
  {"POST","/healthz",405}, {"GET","/missing",404},
 } {
  t.Run(tc.method+tc.path,func(t *testing.T){
   w := httptest.NewRecorder()
   New().ServeHTTP(w,httptest.NewRequest(tc.method,tc.path,nil))
   if w.Code != tc.status { t.Fatalf("got %d, want %d",w.Code,tc.status) }
   if tc.status == http.StatusOK && !json.Valid(w.Body.Bytes()) { t.Fatal("invalid JSON") }
  })
 }
}
