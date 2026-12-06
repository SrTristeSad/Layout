package moderation

import(
 "context"
 "net/http"
 "strings"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type enforcementStore interface{
 Enforcement(context.Context,string)(Enforcement,error)
 SetTimedEnforcement(context.Context,string,string,string,bool,bool,*int64)(Enforcement,error)
 Requeue(context.Context,string,string,string)(Case,error)
}
func(h *handler) enforcement(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 id:=r.PathValue("id")
 v,err:=h.store.Get(r.Context(),id);if err!=nil{storeError(w,err);return}
 if !canReview(v,p.AccountID){fail(w,403,"forbidden");return}
 s,ok:=h.store.(enforcementStore);if !ok{fail(w,503,"storage_unavailable");return}
 out,err:=s.Enforcement(r.Context(),id);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,out)
}
func(h *handler) setEnforcement(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 var in struct{Active *bool `json:"active"`;Note string `json:"note"`;Duration *int64 `json:"duration_seconds"`}
 if !decode(w,r,&in){return};in.Note=strings.TrimSpace(in.Note)
 if in.Active==nil||!validText(in.Note,true){fail(w,400,"invalid_penalty");return}
 s,ok:=h.store.(enforcementStore);if !ok{fail(w,503,"storage_unavailable");return}
 out,err:=s.SetTimedEnforcement(r.Context(),r.PathValue("id"),p.AccountID,in.Note,*in.Active,p.HasPermission("administration.access"),in.Duration)
 if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,out)
}
func(h *handler) requeue(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 if !p.HasPermission("administration.access"){fail(w,403,"forbidden");return}
 var in struct{Note string `json:"note"`};if !decode(w,r,&in){return};in.Note=strings.TrimSpace(in.Note)
 if !validText(in.Note,true){fail(w,400,"invalid_note");return}
 s,ok:=h.store.(enforcementStore);if !ok{fail(w,503,"storage_unavailable");return}
 v,err:=s.Requeue(r.Context(),r.PathValue("id"),p.AccountID,in.Note);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
