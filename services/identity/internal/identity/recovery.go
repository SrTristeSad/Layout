package identity

import (
 "context"
 "crypto/sha256"
 "encoding/base64"
 "encoding/json"
 "errors"
 "io"
 "log"
 "mime"
 "net/http"
 "net/mail"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)

type Mailer interface{ Send(context.Context,string,string,string)error }
type mailJob struct{email,purpose string}
type Recovery struct{
 store ActionStore
 mailer Mailer
 queue chan mailJob
 limit *ratelimit.Limiter
}
func NewRecovery(store ActionStore,mailer Mailer)*Recovery{
 return &Recovery{store:store,mailer:mailer,queue:make(chan mailJob,64),limit:ratelimit.New(3,15*time.Minute,10000)}
}
// Run processes a bounded in-memory queue. A request accepted into this queue
// is not a delivery guarantee. Never log recipients, codes or SMTP errors.
func (s *Recovery) Run(ctx context.Context){
 for{
  select{
  case <-ctx.Done():return
  case job:=<-s.queue:
   task,cancel:=context.WithTimeout(ctx,12*time.Second)
   if err:=s.deliver(task,job);err!=nil&&!errors.Is(err,ErrMissing)&&ctx.Err()==nil{log.Print("identity action delivery failed")}
   cancel()
  }
 }
}
func (s *Recovery) deliver(ctx context.Context,job mailJob)error{
 raw,err:=randomBytes(32);if err!=nil{return err}
 token:=base64.RawURLEncoding.EncodeToString(raw)
 hash:=sha256.Sum256([]byte(token))
 ttl:=24*time.Hour;subject:="Layout email verification"
 if job.purpose=="reset"{ttl=30*time.Minute;subject="Layout password reset"}
 if err=s.store.IssueAction(ctx,job.email,job.purpose,hash[:],time.Now().Add(ttl));err!=nil{return err}
 return s.mailer.Send(ctx,job.email,subject,"Your one-time Layout code: "+token+"\r\nIf you did not request this, ignore this message. Never share the code.\r\n")
}
func (s *Recovery) enqueue(w http.ResponseWriter,email,purpose string){
 key:=sha256.Sum256([]byte(purpose+":"+email))
 // Respond identically when throttled, to avoid exposing account state.
 if allowed,_:=s.limit.Allow(base64.RawURLEncoding.EncodeToString(key[:]),time.Now());!allowed{
  httpkit.JSON(w,202,map[string]string{"status":"accepted"});return
 }
 select{case s.queue<-mailJob{email,purpose}:httpkit.JSON(w,202,map[string]string{"status":"accepted"})
 default:fail(w,503,"mail_unavailable")}
}
func readAction(w http.ResponseWriter,r *http.Request,out any)bool{
 media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if err!=nil||media!="application/json"{fail(w,415,"json_required");return false}
 r.Body=http.MaxBytesReader(w,r.Body,4096);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(out)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false}
 return true
}
func (s *Recovery) routes(mux *http.ServeMux,h *handler){
 mux.HandleFunc("POST /internal/v1/email/verification/request",func(w http.ResponseWriter,r *http.Request){
  hash,ok:=tokenHash(r);if !ok{unauthorized(w);return}
  a,err:=h.store.Session(r.Context(),hash)
  if errors.Is(err,ErrMissing){unauthorized(w);return};if err!=nil{fail(w,503,"storage_unavailable");return}
  if a.EmailVerified{httpkit.JSON(w,202,map[string]string{"status":"accepted"});return}
  s.enqueue(w,a.Email,"verify")
 })
 mux.HandleFunc("POST /internal/v1/password/reset/request",func(w http.ResponseWriter,r *http.Request){
  var in struct{Email string `json:"email"`}
  if !readAction(w,r,&in){return}
  email:=strings.ToLower(strings.TrimSpace(in.Email));a,err:=mail.ParseAddress(email)
  if err!=nil||a.Address!=email||len(email)>254{fail(w,400,"invalid_email");return}
  s.enqueue(w,email,"reset")
 })
 mux.HandleFunc("POST /internal/v1/email/verification/confirm",func(w http.ResponseWriter,r *http.Request){
  var in struct{Token string `json:"token"`};if !readAction(w,r,&in){return}
  s.consume(w,r,h,"verify",in.Token,"")
 })
 mux.HandleFunc("POST /internal/v1/password/reset/confirm",func(w http.ResponseWriter,r *http.Request){
  var in struct{Token string `json:"token"`;Password string `json:"password"`};if !readAction(w,r,&in){return}
  if len([]rune(in.Password))<12||len(in.Password)>1024{fail(w,400,"invalid_password");return}
  s.consume(w,r,h,"reset",in.Token,in.Password)
 })
}
func (s *Recovery) consume(w http.ResponseWriter,r *http.Request,h *handler,purpose,token,password string){
 raw,err:=base64.RawURLEncoding.Strict().DecodeString(token)
 if err!=nil||len(raw)!=32||len(token)!=43{fail(w,400,"invalid_token");return}
 hash:=sha256.Sum256([]byte(token));var c Credential
 if purpose=="reset"{
  if !h.acquire(w){return};defer h.release()
  c.Salt,err=randomBytes(16);if err!=nil{fail(w,500,"internal_error");return}
  c.Hash,err=derive(password,c.Salt,iterations);c.Iterations=iterations
  if err!=nil{fail(w,500,"internal_error");return}
 }
 err=s.store.ConsumeAction(r.Context(),purpose,hash[:],c)
 if errors.Is(err,ErrMissing){fail(w,400,"invalid_token");return}
 if err!=nil{fail(w,503,"storage_unavailable");return}
 w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
}
