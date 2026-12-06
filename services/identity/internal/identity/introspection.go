package identity

import (
 "errors"
 "net/http"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)

func registerIntrospection(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 registerSocialLookup(mux,store,keys)
 registerAccountAdmin(mux,store,keys)
 registerAccountPenalties(mux,store,keys)
 registerAppealIntrospection(mux,store,keys)
 limit:=ratelimit.New(1200,time.Minute,128)
 mux.HandleFunc("POST /internal/v1/session/introspect",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r)
  if !ok{fail(w,403,"service_forbidden");return}
  if allowed,retry:=limit.Allow(name,time.Now());!allowed{
   w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10))
   fail(w,429,"rate_limited");return
  }
  hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
  roles,ok:=store.(RoleStore);if !ok{fail(w,503,"authorization_unavailable");return}
  access,err:=roles.Access(r.Context(),hash)
  if errors.Is(err,ErrMissing){unauthorized(w);return}
  if err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,access)
 })
}
