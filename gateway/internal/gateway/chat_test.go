package gateway

import("net/http";"net/http/httptest";"testing")
func TestChatRoutes(t *testing.T){
 id:="00112233445566778899aabbccddeeff"
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/conversations/"+id+"/messages"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("invalid forwarding")};w.WriteHeader(200)
 }));defer upstream.Close()
 h,err:=NewWithChat(upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("POST","/api/v1/chat/conversations/"+id+"/messages",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatal(w.Code)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/api/v1/chat/conversations/invalid/messages",nil));if w.Code!=404{t.Fatal(w.Code)}
}
