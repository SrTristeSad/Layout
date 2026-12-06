package identity

import (
 "crypto/sha256"
 "crypto/subtle"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "net/http"
 "strconv"
 "time"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func(h *handler) appealLogin(w http.ResponseWriter,r *http.Request){
 c,ok:=input(w,r);if !ok{return}
 key:=sha256.Sum256([]byte(c.Email))
 if allowed,retry:=h.loginLimit.Allow(hex.EncodeToString(key[:]),time.Now());!allowed{
  w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return
 }
 if !h.acquire(w){return};defer h.release()
 s,ok:=h.store.(AppealStore);if !ok{fail(w,503,"appeals_unavailable");return}
 stored,err:=s.AppealCredential(r.Context(),c.Email)
 missing:=errors.Is(err,ErrMissing)
 if err!=nil&&!missing{fail(w,503,"storage_unavailable");return}
 if missing{stored.Salt=make([]byte,16);stored.Hash=make([]byte,32);stored.Iterations=iterations}
 if stored.Iterations<iterations||stored.Iterations>2000000{fail(w,500,"internal_error");return}
 calculated,err:=derive(c.Password,stored.Salt,stored.Iterations);if err!=nil{fail(w,500,"internal_error");return}
 if subtle.ConstantTimeCompare(calculated,stored.Hash)!=1||missing{fail(w,401,"invalid_credentials");return}
 raw,err:=randomBytes(32);if err!=nil{fail(w,500,"internal_error");return}
 token:=base64.RawURLEncoding.EncodeToString(raw);digest:=sha256.Sum256([]byte(token))
 expires:=time.Now().UTC().Add(appealTTL)
 err=s.CreateAppealSession(r.Context(),digest[:],stored.ID,stored.Version,expires,h.mfa,c.Code)
 if errors.Is(err,ErrMissing){fail(w,401,"invalid_credentials");return};if err!=nil{mfaError(w,err);return}
 httpkit.JSON(w,200,map[string]any{"access_token":token,"token_type":"Bearer","scope":"moderation.appeal","expires_at":expires})
}
func(h *handler) appealLogout(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{unauthorized(w);return}
 hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
 s,ok:=h.store.(AppealStore);if !ok{fail(w,503,"appeals_unavailable");return}
 if err:=s.RevokeAppeal(r.Context(),hash);err!=nil{fail(w,503,"storage_unavailable");return}
 w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
}
func registerAppealIntrospection(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(600,time.Minute,1)
 mux.HandleFunc("POST /internal/v1/appeals/introspect",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="moderation"{fail(w,403,"service_forbidden");return}
  if ok,_:=limit.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  if len(r.Header.Values("Authorization"))!=1{unauthorized(w);return}
  hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
  s,ok:=store.(AppealStore);if !ok{fail(w,503,"appeals_unavailable");return}
  id,err:=s.AppealSubject(r.Context(),hash)
  if errors.Is(err,ErrMissing){unauthorized(w);return};if err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,map[string]string{"account_id":id,"scope":"moderation.appeal"})
 })
}
