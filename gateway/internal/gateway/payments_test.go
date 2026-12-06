package gateway

import("net/http";"net/http/httptest";"testing")
func TestPaymentGatewayRoutes(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/admin/grants"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""||r.Header.Get("X-User-Role")!=""{t.Error("incorrect forwarding")}
  w.WriteHeader(200)
 }));defer upstream.Close()
 u:=upstream.URL
 h,err:=NewWithPayments(u,u,u,u,u,u,u,u,u,u,u,u);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("POST","/api/v1/payments/admin/grants",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof");r.Header.Set("X-User-Role","admin")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatal(w.Code)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("POST","/api/v1/payments/webhook",nil));if w.Code!=404{t.Fatal(w.Code)}
}
