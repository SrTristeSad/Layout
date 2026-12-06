package identity

import (
 "crypto/sha256"
 "crypto/subtle"
 "encoding/hex"
 "errors"
 "net/http"
 "net/url"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)

func mfaError(w http.ResponseWriter,err error){
 switch{
 case errors.Is(err,ErrMissing):unauthorized(w)
 case errors.Is(err,ErrMFARequired):fail(w,401,"mfa_required")
 case errors.Is(err,ErrMFACode):fail(w,401,"invalid_mfa_code")
 case errors.Is(err,ErrMFAState):fail(w,409,"invalid_mfa_state")
 case errors.Is(err,ErrMFAUnavailable):fail(w,503,"mfa_unavailable")
 default:fail(w,503,"storage_unavailable")
 }
}
func (h *handler) mfaRoutes(mux *http.ServeMux){
 limiter:=ratelimit.New(10,5*time.Minute,10000)
 for _,operation:=range []string{"setup","confirm","disable"}{
  mux.HandleFunc("POST /internal/v1/mfa/"+operation,func(w http.ResponseWriter,r *http.Request){
   store,ok:=h.store.(MFAStore)
   if !ok||h.mfa==nil{fail(w,503,"mfa_unavailable");return}
   session,ok:=tokenHash(r);if !ok{unauthorized(w);return}
   a,err:=h.store.Session(r.Context(),session);if err!=nil{mfaError(w,err);return}
   if allowed,retry:=limiter.Allow(a.ID,time.Now());!allowed{
    w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return
   }
   var in struct{Password string `json:"password"`;Code string `json:"code"`}
   if !readAction(w,r,&in){return}
   if len(in.Password)==0||len(in.Password)>1024{fail(w,400,"invalid_password");return}
   if !h.acquire(w){return};defer h.release()
   c,err:=h.store.Credential(r.Context(),a.Email);if err!=nil{mfaError(w,err);return}
   if c.ID!=a.ID||c.Iterations<iterations||c.Iterations>2000000{fail(w,401,"invalid_credentials");return}
   calculated,err:=derive(in.Password,c.Salt,c.Iterations)
   if err!=nil||subtle.ConstantTimeCompare(calculated,c.Hash)!=1{fail(w,401,"invalid_credentials");return}
   switch operation{
   case "setup":
    secret,err:=randomBytes(20);if err!=nil{fail(w,500,"internal_error");return}
    blob,err:=h.mfa.seal(a.ID,secret);if err!=nil{fail(w,500,"internal_error");return}
    if err=store.SetupMFA(r.Context(),session,a.ID,c.Version,blob);err!=nil{mfaError(w,err);return}
    encoded:=secretText(secret)
    query:=url.Values{"secret":{encoded},"issuer":{"Layout"},"algorithm":{"SHA1"},"digits":{"6"},"period":{"30"}}
    uri:="otpauth://totp/"+url.PathEscape("Layout:"+a.Email)+"?"+query.Encode()
    httpkit.JSON(w,200,map[string]any{"secret":encoded,"otpauth_uri":uri,"expires_in":600})
   case "confirm":
    codes:=make([]string,10);hashes:=make([][]byte,10)
    for i:=range codes{raw,err:=randomBytes(16);if err!=nil{fail(w,500,"internal_error");return};codes[i]=hex.EncodeToString(raw);digest:=sha256.Sum256(raw);hashes[i]=digest[:]}
    if err=store.ConfirmMFA(r.Context(),session,a.ID,c.Version,h.mfa,in.Code,hashes);err!=nil{mfaError(w,err);return}
    httpkit.JSON(w,200,map[string]any{"recovery_codes":codes,"reauthenticate":true})
   case "disable":
    if err=store.DisableMFA(r.Context(),session,a.ID,c.Version,h.mfa,in.Code);err!=nil{mfaError(w,err);return}
    w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
   }
  })
 }
}
