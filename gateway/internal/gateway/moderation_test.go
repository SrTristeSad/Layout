package gateway

import("net/http";"net/http/httptest";"testing")
func TestModerationRoutes(t *testing.T){
 id:="00112233445566778899aabbccddeeff"
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/cases/"+id+"/action"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("incorrect forwarding")}
  w.WriteHeader(204)
 }));defer upstream.Close()
 h,err:=NewWithModeration(upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("PUT","/api/v1/moderation/cases/"+id+"/action",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=204{t.Fatal(w.Code)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/api/v1/moderation/cases/invalid",nil));if w.Code!=404{t.Fatal(w.Code)}
}
