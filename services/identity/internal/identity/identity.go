package identity

import (
 "crypto/pbkdf2"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/mail"
 "strings"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)

const iterations = 600000
const sessionTTL = 24*time.Hour

type handler struct {
 store Store
 slots chan struct{}
 loginLimit *ratelimit.Limiter
 mfa *MFA
}

type credentials struct { Email string `json:"email"`; Password string `json:"password"`; Code string `json:"code,omitempty"` }

func New(store Store, recovery ...*Recovery) http.Handler {
 var r *Recovery
 if len(recovery)>0{r=recovery[0]}
 return NewWithMFA(store,r,nil)
}
func NewWithMFA(store Store,recovery *Recovery,mfa *MFA)http.Handler{
 return NewWithServices(store,recovery,mfa,nil)
}
func NewWithServices(store Store,recovery *Recovery,mfa *MFA,keys *serviceauth.Keyring)http.Handler{
 h:=&handler{store:store,slots:make(chan struct{},4),loginLimit:ratelimit.New(10,5*time.Minute,10000),mfa:mfa}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){
  httpkit.JSON(w,200,map[string]string{"service":"identity","status":"ok"})
 })
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){
  if err:=store.Ping(r.Context());err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,map[string]any{"service":"identity","status":"ok","authentication_enabled":true})
 })
 mux.HandleFunc("POST /internal/v1/register",h.register)
 mux.HandleFunc("POST /internal/v1/login",h.login)
 mux.HandleFunc("POST /internal/v1/appeals/login",h.appealLogin)
 mux.HandleFunc("POST /internal/v1/appeals/logout",h.appealLogout)
 mux.HandleFunc("GET /internal/v1/me",h.me)
 mux.HandleFunc("POST /internal/v1/logout",h.logout)
 mux.HandleFunc("POST /internal/v1/logout-all",h.logoutAll)
 if recovery!=nil{recovery.routes(mux,h)}else{
  for _,path:=range []string{"email/verification/request","email/verification/confirm","password/reset/request","password/reset/confirm"}{
   mux.HandleFunc("POST /internal/v1/"+path,func(w http.ResponseWriter,r *http.Request){fail(w,503,"mail_unavailable")})
  }
 }
 if roles,ok:=store.(RoleStore);ok{registerRoleRoutes(mux,roles)}
 h.mfaRoutes(mux)
 registerIntrospection(mux,store,keys)
 return mux
}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func input(w http.ResponseWriter,r *http.Request)(credentials,bool){
 var c credentials
 media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if err!=nil||media!="application/json"{fail(w,415,"json_required");return c,false}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 d:=json.NewDecoder(r.Body)
 d.DisallowUnknownFields()
 if d.Decode(&c)!=nil || d.Decode(new(any))!=io.EOF {fail(w,400,"invalid_json");return c,false}
 c.Email=strings.ToLower(strings.TrimSpace(c.Email))
 a,err:=mail.ParseAddress(c.Email)
 if err!=nil||a.Address!=c.Email||len(c.Email)>254||len(c.Password)==0||len(c.Password)>1024{fail(w,400,"invalid_credentials");return c,false}
 return c,true
}
func (h *handler) acquire(w http.ResponseWriter)bool{
 select{case h.slots<-struct{}{}:return true;default:w.Header().Set("Retry-After","1");fail(w,429,"busy");return false}
}
func (h *handler) release(){<-h.slots}
func randomBytes(n int)([]byte,error){b:=make([]byte,n);_,err:=rand.Read(b);return b,err}
func derive(password string,salt []byte,n int)([]byte,error){return pbkdf2.Key(sha256.New,password,salt,n,32)}
func (h *handler) register(w http.ResponseWriter,r *http.Request){
 c,ok:=input(w,r);if !ok{return}
 if len([]rune(c.Password))<12 {fail(w,400,"password_too_short");return}
 if !h.acquire(w){return};defer h.release()
 salt,err:=randomBytes(16);if err!=nil{fail(w,500,"internal_error");return}
 id,err:=randomBytes(16);if err!=nil{fail(w,500,"internal_error");return}
 hash,err:=derive(c.Password,salt,iterations);if err!=nil{fail(w,500,"internal_error");return}
 account:=Account{ID:hex.EncodeToString(id),Email:c.Email}
 err=h.store.Create(r.Context(),Credential{Account:account,Salt:salt,Hash:hash,Iterations:iterations})
 if errors.Is(err,ErrConflict){fail(w,409,"account_conflict");return}
 if err!=nil{fail(w,503,"storage_unavailable");return}
 httpkit.JSON(w,201,account)
}
func (h *handler) login(w http.ResponseWriter,r *http.Request){
 c,ok:=input(w,r);if !ok{return}
 key:=sha256.Sum256([]byte(c.Email))
 if allowed,retry:=h.loginLimit.Allow(hex.EncodeToString(key[:]),time.Now());!allowed{
  w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return
 }
 if !h.acquire(w){return};defer h.release()
 stored,err:=h.store.Credential(r.Context(),c.Email)
 missing:=errors.Is(err,ErrMissing)
 if err!=nil&&!missing{fail(w,503,"storage_unavailable");return}
 if missing {stored.Salt=make([]byte,16);stored.Hash=make([]byte,32);stored.Iterations=iterations}
 if stored.Iterations<iterations||stored.Iterations>2000000{fail(w,500,"internal_error");return}
 calculated,err:=derive(c.Password,stored.Salt,stored.Iterations)
 if err!=nil{fail(w,500,"internal_error");return}
 if subtle.ConstantTimeCompare(calculated,stored.Hash)!=1||missing{fail(w,401,"invalid_credentials");return}
 raw,err:=randomBytes(32);if err!=nil{fail(w,500,"internal_error");return}
 token:=base64.RawURLEncoding.EncodeToString(raw)
 digest:=sha256.Sum256([]byte(token))
 expires:=time.Now().UTC().Add(sessionTTL)
 if store,ok:=h.store.(MFAStore);ok{
  err=store.CreateMFASession(r.Context(),digest[:],stored.ID,stored.Version,expires,h.mfa,c.Code)
 }else if stored.MFAEnabled{err=ErrMFAUnavailable}else{err=h.store.CreateSession(r.Context(),digest[:],stored.ID,stored.Version,expires)}
 if errors.Is(err,ErrMissing){fail(w,401,"invalid_credentials");return}
 if err!=nil{mfaError(w,err);return}
 httpkit.JSON(w,200,map[string]any{"access_token":token,"token_type":"Bearer","expires_at":expires,"account":stored.Account})
}
func tokenHash(r *http.Request)([]byte,bool){
 parts:=strings.Fields(r.Header.Get("Authorization"))
 if len(parts)!=2||!strings.EqualFold(parts[0],"Bearer")||len(parts[1])!=43{return nil,false}
 b,err:=base64.RawURLEncoding.DecodeString(parts[1]);if err!=nil||len(b)!=32{return nil,false}
 digest:=sha256.Sum256([]byte(parts[1]));return digest[:],true
}
func unauthorized(w http.ResponseWriter){w.Header().Set("WWW-Authenticate","Bearer");fail(w,401,"invalid_session")}
func (h *handler) me(w http.ResponseWriter,r *http.Request){
 hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
 a,err:=h.store.Session(r.Context(),hash)
 if errors.Is(err,ErrMissing){unauthorized(w);return}
 if err!=nil{fail(w,503,"storage_unavailable");return}
 httpkit.JSON(w,200,a)
}
func (h *handler) logout(w http.ResponseWriter,r *http.Request){
 hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
 if err:=h.store.Revoke(r.Context(),hash);err!=nil{fail(w,503,"storage_unavailable");return}
 w.Header().Set("Cache-Control","no-store")
 w.WriteHeader(204)
}

func (h *handler) logoutAll(w http.ResponseWriter,r *http.Request){
 hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
 err:=h.store.RevokeAll(r.Context(),hash)
 if errors.Is(err,ErrMissing){unauthorized(w);return}
 if err!=nil{fail(w,503,"storage_unavailable");return}
 w.Header().Set("Cache-Control","no-store")
 w.WriteHeader(204)
}
