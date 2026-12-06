package moderation

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)
type Identity interface{
 Introspect(context.Context,string)(identityclient.Principal,error)
 AccountExists(context.Context,string)(bool,error)
}
type Posts interface{Author(context.Context,string,string)(string,error)}
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
var ErrTargetMissing=errors.New("target unavailable")
type handler struct{store Store;identity Identity;posts Posts;limit,reports *ratelimit.Limiter;slots chan struct{}}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func storeError(w http.ResponseWriter,err error){
 switch{case errors.Is(err,ErrMissing):fail(w,404,"case_not_found");case errors.Is(err,ErrForbidden):fail(w,403,"forbidden");case errors.Is(err,ErrState):fail(w,409,"invalid_case_state");default:fail(w,503,"storage_unavailable")}
}
type action func(http.ResponseWriter,*http.Request,identityclient.Principal)
func(h *handler) protected(staff bool,fn action)http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:fail(w,429,"busy");return}
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel();r=r.WithContext(ctx)
 p,err:=h.identity.Introspect(ctx,r.Header.Get("Authorization"))
 if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
 if err!=nil{fail(w,503,"identity_unavailable");return}
 if !idPattern.MatchString(p.AccountID)||!p.HasPermission("account.self")||(staff&&!p.HasPermission("moderation.access")){fail(w,403,"forbidden");return}
 if ok,_:=h.limit.Allow(p.AccountID,time.Now());!ok{fail(w,429,"rate_limited");return}
 if id:=r.PathValue("id");id!=""&&!idPattern.MatchString(id){fail(w,404,"case_not_found");return}
 fn(w,r,p)
}}
func New(store Store,identity Identity,posts Posts)http.Handler{
 h:=&handler{store:store,identity:identity,posts:posts,limit:ratelimit.New(60,time.Minute,10000),reports:ratelimit.New(10,time.Hour,10000),slots:make(chan struct{},16)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"moderation","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"moderation","status":"ok"})})
 for pattern,fn:=range map[string]action{
  "POST /reports":h.create,"GET /reports/me":h.myReports,"GET /warnings/me":h.warnings,"POST /warnings/{id}/appeal":h.appeal,
 }{method,path,_:=strings.Cut(pattern," ");mux.HandleFunc(method+" /internal/v1"+path,h.protected(false,fn))}
 for pattern,fn:=range map[string]action{
  "GET /cases/{id}/enforcement":h.enforcement,"PUT /cases/{id}/enforcement":h.setEnforcement,"POST /cases/{id}/requeue":h.requeue,
  "GET /cases/{id}/evidence":h.evidence,"GET /cases":h.queue,"GET /cases/{id}":h.detail,"PUT /cases/{id}/action":h.change,"GET /cases/{id}/audit":h.auditList,
 }{method,path,_:=strings.Cut(pattern," ");mux.HandleFunc(method+" /internal/v1"+path,h.protected(true,fn))}
 mux.HandleFunc("GET /internal/v1/appeals/warnings",h.restricted(h.warnings))
 mux.HandleFunc("POST /internal/v1/appeals/warnings/{id}",h.restricted(h.appeal))
 return mux
}
func decode(w http.ResponseWriter,r *http.Request,v any)bool{
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return false}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));d.DisallowUnknownFields()
 if d.Decode(v)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false};return true
}
func validText(s string,required bool)bool{
 if (required&&s=="")||!utf8.ValidString(s)||utf8.RuneCountInString(s)>2000{return false}
 for _,r:=range s{if unicode.IsControl(r)&&r!='\n'&&r!='\t'{return false}};return true
}
func validCategory(v string)bool{switch v{case "spam","harassment","fraud","violence","sexual_content","privacy","other":return true};return false}
type reportView struct{
 ID string `json:"id"`
 TargetType string `json:"target_type"`
 Target string `json:"target_id"`
 Category string `json:"category"`
 Status string `json:"status"`
 Created time.Time `json:"created_at"`
}
func report(v Case)reportView{return reportView{v.ID,v.TargetType,v.Target,v.Category,v.Status,v.Created}}
type warningView struct{
 ID string `json:"id"`
 TargetType string `json:"target_type"`
 Target string `json:"target_id"`
 Category string `json:"category"`
 Active bool `json:"active"`
 Appeal string `json:"appeal_status"`
 Updated time.Time `json:"updated_at"`
}
func warning(v Case)warningView{return warningView{v.ID,v.TargetType,v.Target,v.Category,v.AppealStatus!="accepted",v.AppealStatus,v.Updated}}
func(h *handler) create(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 var in struct{TargetType string `json:"target_type"`;Target string `json:"target_id"`;Category string `json:"category"`;Description string `json:"description"`}
 if !decode(w,r,&in){return}
 in.Description=strings.TrimSpace(in.Description)
 if !idPattern.MatchString(in.Target)||!validCategory(in.Category)||!validText(in.Description,false)||(in.TargetType!="account"&&in.TargetType!="post"){fail(w,400,"invalid_report");return}
 if ok,_:=h.reports.Allow(p.AccountID,time.Now());!ok{fail(w,429,"report_limit");return}
 subject:=in.Target
 var snapshot *Snapshot
 if in.TargetType=="account"{
  exists,err:=h.identity.AccountExists(r.Context(),in.Target);if err!=nil{fail(w,503,"identity_unavailable");return};if !exists{fail(w,404,"target_not_found");return}
 }else{
  if h.posts==nil{fail(w,503,"posts_unavailable");return}
  var owner string;var err error
  if client,ok:=h.posts.(snapshotClient);ok{v,e:=client.Snapshot(r.Context(),in.Target,r.Header.Get("Authorization"));err=e;owner=v.Author;if e==nil{snapshot=&v}}else{owner,err=h.posts.Author(r.Context(),in.Target,r.Header.Get("Authorization"))}
  if errors.Is(err,ErrTargetMissing){fail(w,404,"target_not_found");return};if err!=nil||!idPattern.MatchString(owner){fail(w,503,"posts_unavailable");return};subject=owner
 }
 if subject==p.AccountID{fail(w,400,"self_report");return}
 var raw [16]byte;if _,err:=rand.Read(raw[:]);err!=nil{fail(w,500,"internal_error");return}
 draft:=Case{ID:hex.EncodeToString(raw[:]),Reporter:p.AccountID,TargetType:in.TargetType,Target:in.Target,Subject:subject,Category:in.Category,Description:in.Description}
 var v Case;var err error
 if snapshot!=nil{s,ok:=h.store.(evidenceStore);if !ok{fail(w,503,"storage_unavailable");return};v,err=s.CreateWithEvidence(r.Context(),draft,snapshot)}else{v,err=h.store.Create(r.Context(),draft)}
 if err!=nil{storeError(w,err);return};httpkit.JSON(w,201,report(v))
}
func page(w http.ResponseWriter,r *http.Request,cursor string)(url.Values,int,bool){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q[cursor])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return nil,0,false}
 limit:=20;if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return nil,0,false}}
 return q,limit,true
}
func(h *handler) myReports(w http.ResponseWriter,r *http.Request,p identityclient.Principal){h.list(w,r,p,"reports")}
func(h *handler) warnings(w http.ResponseWriter,r *http.Request,p identityclient.Principal){h.list(w,r,p,"warnings")}
func(h *handler) queue(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["state"])>1{fail(w,400,"invalid_query");return}
 state:=q.Get("state");if state==""{state="open"}
 if state!="open"&&state!="assigned"&&state!="appeals"{fail(w,400,"invalid_state");return}
 h.list(w,r,p,state)
}
func(h *handler) list(w http.ResponseWriter,r *http.Request,p identityclient.Principal,filter string){
 q,limit,ok:=page(w,r,"after");if !ok{return};after:=q.Get("after")
 if after!=""&&!idPattern.MatchString(after){fail(w,400,"invalid_cursor");return}
 items,err:=h.store.List(r.Context(),p.AccountID,filter,after,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].ID}
 if items==nil{items=[]Case{}}
 var result any=items
 switch filter{
 case "reports":out:=[]reportView{};for _,v:=range items{out=append(out,report(v))};result=out
 case "warnings":out:=[]warningView{};for _,v:=range items{out=append(out,warning(v))};result=out
 }
 httpkit.JSON(w,200,map[string]any{"items":result,"next_cursor":next})
}
func canReview(v Case,actor string)bool{return v.Reporter!=actor&&v.Subject!=actor}
func(h *handler) detail(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 v,err:=h.store.Get(r.Context(),r.PathValue("id"));if err!=nil{storeError(w,err);return}
 if !canReview(v,p.AccountID){fail(w,403,"forbidden");return};httpkit.JSON(w,200,v)
}
func(h *handler) change(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 var in struct{Action string `json:"action"`;Note string `json:"note"`}
 if !decode(w,r,&in){return};in.Note=strings.TrimSpace(in.Note)
 switch in.Action{case "claim","release","dismiss","warn","accept_appeal","reject_appeal":default:fail(w,400,"invalid_action");return}
 if !validText(in.Note,in.Action!="claim"&&in.Action!="release"){fail(w,400,"invalid_note");return}
 v,err:=h.store.Change(r.Context(),r.PathValue("id"),p.AccountID,in.Action,in.Note);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,v)
}
func(h *handler) appeal(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 var in struct{Reason string `json:"reason"`};if !decode(w,r,&in){return};in.Reason=strings.TrimSpace(in.Reason)
 if !validText(in.Reason,true){fail(w,400,"invalid_reason");return}
 v,err:=h.store.Change(r.Context(),r.PathValue("id"),p.AccountID,"appeal",in.Reason);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,warning(v))
}
func(h *handler) auditList(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 id:=r.PathValue("id");v,err:=h.store.Get(r.Context(),id);if err!=nil{storeError(w,err);return}
 if !canReview(v,p.AccountID){fail(w,403,"forbidden");return}
 q,limit,ok:=page(w,r,"before");if !ok{return}
 var before int64;if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return}}
 items,err:=h.store.Audit(r.Context(),id,before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if items==nil{items=[]AuditEntry{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
