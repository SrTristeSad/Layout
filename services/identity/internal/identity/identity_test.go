package identity

import (
 "encoding/json"
 "net/http/httptest"
 "testing"
)
func TestStatus(t *testing.T){
 w:=httptest.NewRecorder()
 New().ServeHTTP(w,httptest.NewRequest("GET","/internal/v1/status",nil))
 var body struct{ Service string; AuthenticationEnabled bool `json:"authentication_enabled"` }
 if w.Code!=200 || json.Unmarshal(w.Body.Bytes(),&body)!=nil || body.Service!="identity" || body.AuthenticationEnabled { t.Fatalf("unexpected response: %d %s",w.Code,w.Body.String()) }
}
