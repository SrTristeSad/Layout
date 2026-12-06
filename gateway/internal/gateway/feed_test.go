package gateway
import ("net/http";"net/http/httptest";"testing")
func TestFeedRoutes(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/timeline"||r.URL.Query().Get("limit")!="2"||r.Header.Get("Authorization")!="Bearer test"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("invalid proxy")}
  w.WriteHeader(200)
 }));defer upstream.Close()
 h,err:=NewWithFeed(upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("GET","/api/v1/feed/timeline?limit=2",nil);r.Header.Set("Authorization","Bearer test");r.Header.Set("X-Layout-Service-Key","spoof")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{t.Fatal(w.Code)}
 for _,path:=range []string{"/api/v1/social/feed/authors/00112233445566778899aabbccddeeff","/api/v1/content/feed/posts"}{
  w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",path,nil));if w.Code!=404{t.Fatal(path,w.Code)}
 }
}
