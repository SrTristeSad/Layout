package media

import (
 "net/http"
 "time"

 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func(h *handler) registerObjects(mux *http.ServeMux,keys *serviceauth.Keyring){
 limiter:=ratelimit.New(2400,time.Minute,3)
 mux.HandleFunc("GET /internal/v1/objects/{owner}/{id}",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r)
  if !ok||(name!="posts"&&name!="users"&&name!="community"){fail(w,403,"service_forbidden");return}
  if ok,_:=limiter.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  owner,id:=r.PathValue("owner"),r.PathValue("id")
  if !idPattern.MatchString(owner)||!idPattern.MatchString(id){fail(w,404,"not_found");return}
  h.content(w,r,owner)
 })
}
