package gateway

import (
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
)
type configFake struct{v platformconfig.Config;err error;calls int}
func(c *configFake) Get(context.Context)(platformconfig.Config,error){c.calls++;return c.v,c.err}
func TestPlatformPolicy(t *testing.T){
 mux:=http.NewServeMux()
 for _,pattern:=range []string{"GET /api/v1","GET /healthz","POST /api/v1/identity/register","POST /api/v1/identity/login","POST /api/v1/identity/appeals/login","POST /api/v1/identity/appeals/logout","GET /api/v1/moderation/appeals/warnings","POST /api/v1/moderation/appeals/warnings/{id}","PUT /api/v1/admin/settings","POST /api/v1/chat/conversations","POST /api/v1/chat/conversations/{id}/messages","GET /api/v1/chat/conversations","POST /api/v1/community/communities","POST /api/v1/content/communities/{community}/posts","GET /api/v1/feed/timeline"}{
  mux.HandleFunc(pattern,func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)})
 }
 f:=&configFake{v:platformconfig.Config{Name:"Layout",Revision:1,Registration:false,Chat:false,Community:false}}
 h:=WithPlatformConfig(mux,f)
 check:=func(h http.Handler,method,path string,want int){t.Helper();w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(method,path,nil));if w.Code!=want{t.Fatal(method,path,w.Code,w.Body.String())}}
 check(h,"POST","/api/v1/identity/register",403)
 check(h,"POST","/api/v1/chat/conversations",403)
 check(h,"POST","/api/v1/chat/conversations/abc/messages",403)
 check(h,"POST","/api/v1/community/communities",403)
 check(h,"POST","/api/v1/content/communities/abc/posts",403)
 check(h,"GET","/api/v1/chat/conversations",204)
 check(h,"GET","/api/v1",200)
 if f.calls!=1{t.Fatal("cache",f.calls)}
 f.v.Maintenance=true;h=WithPlatformConfig(mux,f)
 check(h,"GET","/api/v1/feed/timeline",503)
 check(h,"POST","/api/v1/identity/login",204)
 check(h,"PUT","/api/v1/admin/settings",204)
 f.err=platformconfig.ErrUnavailable;h=WithPlatformConfig(mux,f)
 check(h,"POST","/api/v1/identity/register",503)
 check(h,"PUT","/api/v1/admin/settings",204)
 check(h,"GET","/healthz",204)
 check(h,"POST","/api/v1/identity/appeals/login",204)
 check(h,"POST","/api/v1/identity/appeals/logout",204)
 check(h,"GET","/api/v1/moderation/appeals/warnings",204)
 check(h,"POST","/api/v1/moderation/appeals/warnings/abc",204)
}
