package payments

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)
type Identity interface{
 Introspect(context.Context,string)(identityclient.Principal,error)
 AccountExists(context.Context,string)(bool,error)
}
type handler struct{store Store;identity Identity;limit,writes *ratelimit.Limiter;slots chan struct{}}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func storeError(w http.ResponseWriter,err error){
 switch{
 case errors.Is(err,ErrMissing):fail(w,404,"product_not_found")
 case errors.Is(err,ErrOwned):fail(w,409,"already_owned")
 case errors.Is(err,ErrUnavailable):fail(w,409,"product_unavailable")
 case errors.Is(err,ErrInvalid):fail(w,400,"invalid_operation")
 case errors.Is(err,ErrConflict):fail(w,409,"idempotency_conflict")
 case errors.Is(err,ErrInsufficient):fail(w,409,"insufficient_credits")
 case errors.Is(err,ErrCapacity):fail(w,409,"wallet_capacity")
 default:fail(w,503,"storage_unavailable")
 }
}
type action func(http.ResponseWriter,*http.Request,identityclient.Principal)
func(h *handler) protect(admin,write bool,fn action)http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:fail(w,429,"busy");return}
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel();r=r.WithContext(ctx)
 p,err:=h.identity.Introspect(ctx,r.Header.Get("Authorization"))
 if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
 if err!=nil{fail(w,503,"identity_unavailable");return}
 if !accountID(p.AccountID)||!p.HasPermission("account.self")||(admin&&!p.HasPermission("administration.access")){fail(w,403,"forbidden");return}
 if ok,_:=h.limit.Allow(p.AccountID,time.Now());!ok{fail(w,429,"rate_limited");return}
 if write{if ok,_:=h.writes.Allow(p.AccountID,time.Now());!ok{fail(w,429,"write_limit");return}}
 fn(w,r,p)
}}
func New(store Store,identity Identity)http.Handler{
 h:=&handler{store:store,identity:identity,limit:ratelimit.New(60,time.Minute,10000),writes:ratelimit.New(10,time.Minute,10000),slots:make(chan struct{},16)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"payments","mode":"test_credits","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"payments","mode":"test_credits","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/wallet",h.protect(false,false,h.wallet))
 mux.HandleFunc("GET /internal/v1/wallet/history",h.protect(false,false,h.history))
 mux.HandleFunc("POST /internal/v1/transfers",h.protect(false,true,h.transfer))
 mux.HandleFunc("POST /internal/v1/admin/grants",h.protect(true,true,h.grant))
 mux.HandleFunc("POST /internal/v1/admin/revocations",h.protect(true,true,h.revoke))
 mux.HandleFunc("GET /internal/v1/admin/ledger",h.protect(true,false,h.audit))
 registerCatalog(mux,h)
 return mux
}
func(h *handler) wallet(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 balance,err:=h.store.Balance(r.Context(),p.AccountID);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,map[string]any{"balance":balance,"unit":"test_credit","redeemable":false})
}
func decode(w http.ResponseWriter,r *http.Request,out any)bool{return decodeLimit(w,r,out,4096)}
func decodeLimit(w http.ResponseWriter,r *http.Request,out any,max int64)bool{
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return false}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,max));d.DisallowUnknownFields()
 if d.Decode(out)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false};return true
}
func(h *handler) transfer(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 var in struct{Request string `json:"request_id"`;Recipient string `json:"recipient_id"`;Amount int64 `json:"amount"`}
 if !decode(w,r,&in){return}
 h.apply(w,r,Command{Actor:p.AccountID,Request:in.Request,Kind:"transfer",Debit:p.AccountID,Credit:in.Recipient,Amount:in.Amount})
}
func(h *handler) grant(w http.ResponseWriter,r *http.Request,p identityclient.Principal){h.adjust(w,r,p,true)}
func(h *handler) revoke(w http.ResponseWriter,r *http.Request,p identityclient.Principal){h.adjust(w,r,p,false)}
func(h *handler) adjust(w http.ResponseWriter,r *http.Request,p identityclient.Principal,grant bool){
 var in struct{Request string `json:"request_id"`;Account string `json:"account_id"`;Amount int64 `json:"amount"`;Reason string `json:"reason"`}
 if !decode(w,r,&in){return}
 if !accountID(in.Account){fail(w,400,"invalid_account");return}
 c:=Command{Actor:p.AccountID,Request:in.Request,Kind:"grant",Debit:Treasury,Credit:in.Account,Amount:in.Amount,Reason:strings.TrimSpace(in.Reason)}
 if !grant{c.Kind="revoke";c.Debit,c.Credit=c.Credit,c.Debit}
 h.apply(w,r,c)
}
func(h *handler) apply(w http.ResponseWriter,r *http.Request,c Command){
 if !c.Valid(){fail(w,400,"invalid_operation");return}
 // Grants/transfers must address an active Identity account. A revocation
 // can debit an existing wallet of a suspended account, but cannot create
 // a negative balance. The store never accepts a client-supplied actor.
 if c.Credit!=Treasury{
  exists,err:=h.identity.AccountExists(r.Context(),c.Credit);if err!=nil{fail(w,503,"identity_unavailable");return}
  if !exists{fail(w,404,"recipient_not_found");return}
 }
 v,err:=h.store.Apply(r.Context(),c);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,v)
}
func page(w http.ResponseWriter,r *http.Request)(int64,int,bool){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["before"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return 0,0,false}
 before:=int64(0);limit:=20
 if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return 0,0,false}}
 if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return 0,0,false}}
 return before,limit,true
}
func(h *handler) history(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 before,limit,ok:=page(w,r);if !ok{return}
 items,err:=h.store.History(r.Context(),p.AccountID,before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if items==nil{items=[]WalletEntry{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next,"unit":"test_credit"})
}
func(h *handler) audit(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 before,limit,ok:=page(w,r);if !ok{return}
 items,err:=h.store.Audit(r.Context(),before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if items==nil{items=[]Entry{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next,"unit":"test_credit"})
}
