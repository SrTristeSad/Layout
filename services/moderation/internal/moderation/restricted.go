package moderation

import(
 "context"
 "errors"
 "net/http"
 "time"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type appealIdentity interface{AppealSubject(context.Context,string)(string,error)}
func(h *handler) restricted(fn action)http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:fail(w,429,"busy");return}
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel();r=r.WithContext(ctx)
 s,ok:=h.identity.(appealIdentity);if !ok{fail(w,503,"appeals_unavailable");return}
 id,err:=s.AppealSubject(ctx,r.Header.Get("Authorization"))
 if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
 if err!=nil||!idPattern.MatchString(id){fail(w,503,"identity_unavailable");return}
 if ok,_:=h.limit.Allow(id,time.Now());!ok{fail(w,429,"rate_limited");return}
 if cid:=r.PathValue("id");cid!=""&&!idPattern.MatchString(cid){fail(w,404,"case_not_found");return}
 // No account.self or staff permissions are ever assigned.
 fn(w,r,identityclient.Principal{AccountID:id})
}}
