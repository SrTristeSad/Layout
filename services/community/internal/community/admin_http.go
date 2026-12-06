package community

import (
 "context"
 "net/http"
 "net/url"
 "strconv"

 "github.com/SrTristeSad/Layout/packages/httpkit"
)
type adminStore interface{
 Transfer(context.Context,string,string,string)error
 Archive(context.Context,string,string,bool)error
 Counts(context.Context,string,string)(Counts,error)
 Audit(context.Context,string,string,int64,int)([]AuditEntry,error)
}
func(h *handler) admin(w http.ResponseWriter)(adminStore,bool){
 s,ok:=h.store.(adminStore);if !ok{fail(w,503,"storage_unavailable")};return s,ok
}
func(h *handler) transfer(w http.ResponseWriter,r *http.Request,actor string){
 var in struct{Target string `json:"account_id"`}
 if !decode(w,r,&in){return}
 if !idPattern.MatchString(in.Target)||in.Target==actor{fail(w,400,"invalid_target");return}
 s,ok:=h.admin(w);if !ok{return}
 if err:=s.Transfer(r.Context(),r.PathValue("id"),actor,in.Target);err!=nil{storeError(w,err);return};w.WriteHeader(204)
}
func(h *handler) archive(w http.ResponseWriter,r *http.Request,actor string){
 var in struct{Archived *bool `json:"archived"`}
 if !decode(w,r,&in){return}
 if in.Archived==nil{fail(w,400,"invalid_archive");return}
 s,ok:=h.admin(w);if !ok{return}
 if err:=s.Archive(r.Context(),r.PathValue("id"),actor,*in.Archived);err!=nil{storeError(w,err);return};w.WriteHeader(204)
}
func(h *handler) counts(w http.ResponseWriter,r *http.Request,actor string){
 s,ok:=h.admin(w);if !ok{return}
 v,err:=s.Counts(r.Context(),r.PathValue("id"),actor);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func(h *handler) auditList(w http.ResponseWriter,r *http.Request,actor string){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["before"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return}
 var before int64;limit:=20
 if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return}}
 if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return}}
 s,ok:=h.admin(w);if !ok{return}
 items,err:=s.Audit(r.Context(),r.PathValue("id"),actor,before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if items==nil{items=[]AuditEntry{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
