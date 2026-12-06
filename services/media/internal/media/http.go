package media

import (
 "bytes"
 "context"
 "crypto/rand"
 "encoding/hex"
 "errors"
 "io"
 "log"
 "mime"
 "net/http"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type Auth interface{Introspect(context.Context,string)(identityclient.Principal,error)}
type handler struct{store Store; storage Storage; auth Auth; limit,uploads *ratelimit.Limiter; slots chan struct{}}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func storeError(w http.ResponseWriter,err error){
 switch{case errors.Is(err,ErrMissing):fail(w,404,"not_found");case errors.Is(err,ErrQuota):fail(w,409,"media_quota_exceeded");default:fail(w,503,"storage_unavailable")}
}
type action func(http.ResponseWriter,*http.Request,string)
func(h *handler) protected(next action)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
  a,err:=h.auth.Introspect(r.Context(),r.Header.Get("Authorization"))
  if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
  if err!=nil{fail(w,503,"identity_unavailable");return}
  if !idPattern.MatchString(a.AccountID)||!a.HasPermission("account.self"){fail(w,403,"forbidden");return}
  if ok,retry:=h.limit.Allow(a.AccountID,time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return}
  if id:=r.PathValue("id");id!=""&&!idPattern.MatchString(id){fail(w,404,"not_found");return}
  next(w,r,a.AccountID)
 }
}
func New(store Store,storage Storage,auth Auth)http.Handler{return NewWithServices(store,storage,auth,nil)}
func NewWithServices(store Store,storage Storage,auth Auth,keys *serviceauth.Keyring)http.Handler{
 h:=&handler{store:store,storage:storage,auth:auth,limit:ratelimit.New(60,time.Minute,10000),uploads:ratelimit.New(5,time.Minute,10000),slots:make(chan struct{},2)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"media","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"media","status":"ok"})})
 mux.HandleFunc("POST /internal/v1/files",h.protected(h.upload))
 mux.HandleFunc("GET /internal/v1/files/me",h.protected(h.list))
 mux.HandleFunc("GET /internal/v1/files/{id}",h.protected(h.metadata))
 mux.HandleFunc("GET /internal/v1/files/{id}/content",h.protected(h.content))
 mux.HandleFunc("DELETE /internal/v1/files/{id}",h.protected(h.delete))
 h.registerObjects(mux,keys)
 return mux
}
func(h *handler) upload(w http.ResponseWriter,r *http.Request,owner string){
 if ok,retry:=h.uploads.Allow(owner,time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return}
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if err!=nil||(ct!="image/jpeg"&&ct!="image/png"){fail(w,415,"unsupported_media");return}
 if r.ContentLength>MaxInput{fail(w,413,"image_too_large");return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.Header().Set("Retry-After","1");fail(w,429,"busy");return}
 data,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,MaxInput))
 if err!=nil{var max *http.MaxBytesError;if errors.As(err,&max){fail(w,413,"image_too_large")}else{fail(w,400,"invalid_upload")};return}
 f,clean,err:=sanitize(data,ct)
 if errors.Is(err,ErrImageSize){fail(w,413,"image_too_large");return}
 if err!=nil{fail(w,400,"invalid_image");return}
 var id [16]byte;if _,err=rand.Read(id[:]);err!=nil{fail(w,500,"internal_error");return}
 f.ID=hex.EncodeToString(id[:]);f.OwnerID=owner
 if err=h.storage.Put(r.Context(),f.ID,clean);err!=nil{fail(w,503,"storage_unavailable");return}
 // Do not delete a file on an ambiguous database commit error. A successful
 // commit may have happened even when the client saw a connection failure.
 out,err:=h.store.Create(r.Context(),f)
 if err!=nil{
  if errors.Is(err,ErrQuota){ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);if h.storage.Remove(ctx,f.ID)!=nil{log.Print("media quota cleanup failed")};cancel()}else{log.Print("media metadata write failed; reconciliation needed")}
  storeError(w,err);return
 }
 httpkit.JSON(w,201,out)
}
func(h *handler) list(w http.ResponseWriter,r *http.Request,owner string){
 q:=r.URL.Query();after:=q.Get("after");limit:=20
 if after!=""&&!idPattern.MatchString(after){fail(w,400,"invalid_cursor");return}
 if raw:=q.Get("limit");raw!=""{n,e:=strconv.Atoi(raw);if e!=nil||n<1||n>50{fail(w,400,"invalid_limit");return};limit=n}
 items,err:=h.store.List(r.Context(),owner,after,limit+1);if err!=nil{storeError(w,err);return}
 cursor:="";if len(items)>limit{items=items[:limit];cursor=items[len(items)-1].ID};if items==nil{items=[]File{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":cursor})
}
func(h *handler) metadata(w http.ResponseWriter,r *http.Request,owner string){
 f,err:=h.store.Get(r.Context(),owner,r.PathValue("id"));if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,f)
}
func(h *handler) content(w http.ResponseWriter,r *http.Request,owner string){
 f,err:=h.store.Get(r.Context(),owner,r.PathValue("id"));if err!=nil{storeError(w,err);return}
 obj,err:=h.storage.Open(r.Context(),f.ID);if err!=nil{fail(w,503,"storage_unavailable");return};defer obj.Close()
 variant,err:=mediaclient.Variant(r.URL.RawQuery)
 if err!=nil{fail(w,400,"invalid_variant");return}
 // Share the same memory/CPU budget as upload processing.
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.Header().Set("Retry-After","1");fail(w,429,"busy");return}
 data,err:=verifiedBytes(obj,f)
 if err!=nil{log.Print("media integrity check failed");fail(w,503,"media_integrity_failed");return}
 max:=mediaclient.VariantMax(variant)
 data,err=resize(r.Context(),data,f,max)
 if err!=nil{fail(w,503,"image_processing_failed");return}
 w.Header().Set("Content-Type",f.ContentType);w.Header().Set("Content-Disposition","attachment")
 w.Header().Set("Cache-Control","private, no-store");w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Content-Security-Policy","default-src 'none'; sandbox")
 w.Header().Set("Cross-Origin-Resource-Policy","same-origin")
 // Limit download to one range to avoid multipart range amplification.
 if len(r.Header.Values("Range"))>1{w.WriteHeader(416);return}
 for _,v:=range r.Header.Values("Range"){for _,c:=range v{if c==','{w.WriteHeader(416);return}}}
 http.ServeContent(w,r,f.ID,time.Time{},bytes.NewReader(data))
}
func(h *handler) delete(w http.ResponseWriter,r *http.Request,owner string){
 id:=r.PathValue("id")
 if err:=h.store.Delete(r.Context(),owner,id);err!=nil{storeError(w,err);return}
 // Once metadata is gone the API cannot serve the object. Physical cleanup
 // is best effort; the operator must reconcile files after a disk failure.
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 if err:=h.storage.Remove(ctx,id);err!=nil{log.Print("media physical cleanup failed")}
 w.Header().Set("Cache-Control","no-store");w.WriteHeader(204)
}
