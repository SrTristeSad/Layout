package gateway

import ("net/http";"net/http/httptest";"testing")
func TestNotificationRoutes(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/items/42/read"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("incorrect proxy")};w.WriteHeader(204)
 }));defer upstream.Close()
 h,err:=NewWithNotifications(upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("PUT","/api/v1/notifications/items/42/read",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=204{t.Fatal(w.Code)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("POST","/api/v1/notifications/events",nil));if w.Code!=404{t.Fatal("internal event route exposed",w.Code)}
}
