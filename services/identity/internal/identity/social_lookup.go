package identity

import (
 "context"
 "net/http"
 "encoding/hex"
 "time"
 "strconv"

 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type accountLookup interface{AccountExists(context.Context,string)(bool,error)}
func(p Postgres) AccountExists(ctx context.Context,id string)(exists bool,err error){
 err=p.DB.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM accounts WHERE id=$1 AND NOT suspended AND NOT identity_penalized(id))",id).Scan(&exists);return
}
func registerSocialLookup(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(1200,time.Minute,4)
 mux.HandleFunc("GET /internal/v1/accounts/{id}/exists",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||(name!="social"&&name!="chat"&&name!="moderation"&&name!="payments"){fail(w,403,"service_forbidden");return}
  if allowed,retry:=limit.Allow(name,time.Now());!allowed{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return}
  id:=r.PathValue("id");raw,err:=hex.DecodeString(id)
  if err!=nil||len(raw)!=16||hex.EncodeToString(raw)!=id{fail(w,400,"invalid_account");return}
  lookup,ok:=store.(accountLookup);if !ok{fail(w,503,"storage_unavailable");return}
  exists,err:=lookup.AccountExists(r.Context(),id);if err!=nil{fail(w,503,"storage_unavailable");return}
  w.Header().Set("Cache-Control","no-store")
  if !exists{w.WriteHeader(404);return};w.WriteHeader(204)
 })
}
