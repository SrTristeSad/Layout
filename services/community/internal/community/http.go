package community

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
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
)
type Auth interface{Introspect(context.Context,string)(identityclient.Principal,error)}
type handler struct{store Store;auth Auth;media mediaclient.Media;limit,creates *ratelimit.Limiter;slots chan struct{}}
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
func newID()(string,error){var b [16]byte;_,err:=rand.Read(b[:]);return hex.EncodeToString(b[:]),err}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func storeError(w http.ResponseWriter,err error){
 switch{case errors.Is(err,ErrMissing):fail(w,404,"community_not_found");case errors.Is(err,ErrForbidden):fail(w,403,"forbidden");case errors.Is(err,ErrState):fail(w,409,"invalid_membership_transition");default:fail(w,503,"storage_unavailable")}
}
type action func(http.ResponseWriter,*http.Request,string)
func(h *handler) protected(fn action)http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel();r=r.WithContext(ctx)
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:fail(w,429,"busy");return}
 a,err:=h.auth.Introspect(ctx,r.Header.Get("Authorization"))
 if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
 if err!=nil{fail(w,503,"identity_unavailable");return}
 if !idPattern.MatchString(a.AccountID)||!a.HasPermission("account.self"){fail(w,403,"forbidden");return}
 if ok,_:=h.limit.Allow(a.AccountID,time.Now());!ok{fail(w,429,"rate_limited");return}
 for _,key:=range []string{"id","member"}{if v:=r.PathValue(key);v!=""&&!idPattern.MatchString(v){fail(w,404,"community_not_found");return}}
 fn(w,r,a.AccountID)
}}
func New(store Store,auth Auth)http.Handler{return NewWithServices(store,auth,nil)}
func NewWithServices(store Store,auth Auth,keys *serviceauth.Keyring)http.Handler{return NewWithMedia(store,auth,keys,nil)}
func NewWithMedia(store Store,auth Auth,keys *serviceauth.Keyring,media mediaclient.Media)http.Handler{
 h:=&handler{store:store,auth:auth,media:media,limit:ratelimit.New(60,time.Minute,10000),creates:ratelimit.New(5,time.Hour,10000),slots:make(chan struct{},32)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"community","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"community","status":"ok"})})
 for pattern,fn:=range map[string]action{
 "POST /communities":h.create,"GET /communities":h.discover,"GET /communities/me":h.own,
 "GET /communities/{id}":h.get,"PUT /communities/{id}":h.update,
 "POST /communities/{id}/join":h.join,"DELETE /communities/{id}/membership":h.leave,
 "GET /communities/{id}/members":h.members,"GET /communities/{id}/requests":h.requests,
 "PUT /communities/{id}/members/{member}":h.change,
 "PUT /communities/{id}/media":h.setMedia,"GET /communities/{id}/media/{kind}":h.getMedia,
 "PUT /communities/{id}/owner":h.transfer,"PUT /communities/{id}/archive":h.archive,
 "GET /communities/{id}/counts":h.counts,"GET /communities/{id}/audit":h.auditList,
 }{method,path,_:=strings.Cut(pattern," ");mux.HandleFunc(method+" /internal/v1"+path,h.protected(fn))}
 registerAccess(mux,store,keys)
 mux.HandleFunc("GET /internal/v1/communities/{id}/bans",h.protected(h.bans))
 return mux
}
func decode(w http.ResponseWriter,r *http.Request,out any)bool{
 ct,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||ct!="application/json"{fail(w,415,"json_required");return false}
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));d.DisallowUnknownFields()
 if d.Decode(out)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false};return true
}
func validText(v string,max int,allowEmpty bool)bool{
 if (!allowEmpty&&v=="")||!utf8.ValidString(v)||utf8.RuneCountInString(v)>max{return false}
 for _,r:=range v{if unicode.IsControl(r)&&(!allowEmpty||(r!='\n'&&r!='\t')){return false}}
 return true
}
func input(w http.ResponseWriter,r *http.Request,create bool)(Community,bool){
 var in struct{Kind string `json:"kind"`;Name string `json:"name"`;Description string `json:"description"`;Visibility string `json:"visibility"`}
 if !decode(w,r,&in){return Community{},false}
 in.Name=strings.TrimSpace(in.Name);in.Description=strings.TrimSpace(in.Description)
 if create&&in.Visibility==""{in.Visibility="private"}
 if !validText(in.Name,100,false)||!validText(in.Description,2000,true)||(in.Visibility!="public"&&in.Visibility!="private")||(create&&in.Kind!="group"&&in.Kind!="page")||(!create&&in.Kind!=""){fail(w,400,"invalid_community");return Community{},false}
 return Community{Kind:in.Kind,Name:in.Name,Description:in.Description,Visibility:in.Visibility},true
}
func(h *handler) create(w http.ResponseWriter,r *http.Request,actor string){
 v,ok:=input(w,r,true);if !ok{return}
 if ok,_:=h.creates.Allow(actor,time.Now());!ok{fail(w,429,"creation_limit");return}
 id,err:=newID();if err!=nil{fail(w,500,"internal_error");return}
 v.ID=id;v.OwnerID=actor
 v,err=h.store.Create(r.Context(),v);if err!=nil{storeError(w,err);return};httpkit.JSON(w,201,v)
}
func(h *handler) get(w http.ResponseWriter,r *http.Request,actor string){
 v,err:=h.store.Get(r.Context(),r.PathValue("id"),actor);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func(h *handler) update(w http.ResponseWriter,r *http.Request,actor string){
 v,ok:=input(w,r,false);if !ok{return}
 v,err:=h.store.Update(r.Context(),r.PathValue("id"),actor,v);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
func page(w http.ResponseWriter,r *http.Request)(string,int,bool){
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["after"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return "",0,false}
 after:=q.Get("after");limit:=20
 if after!=""&&!idPattern.MatchString(after){fail(w,400,"invalid_cursor");return "",0,false}
 if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return "",0,false}}
 return after,limit,true
}
func(h *handler) discover(w http.ResponseWriter,r *http.Request,actor string){h.list(w,r,actor,false)}
func(h *handler) own(w http.ResponseWriter,r *http.Request,actor string){h.list(w,r,actor,true)}
func(h *handler) list(w http.ResponseWriter,r *http.Request,actor string,own bool){
 after,limit,ok:=page(w,r);if !ok{return}
 items,err:=h.store.List(r.Context(),actor,after,limit+1,own);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].ID}
 if items==nil{items=[]Community{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
func(h *handler) join(w http.ResponseWriter,r *http.Request,actor string){
 role,err:=h.store.Join(r.Context(),r.PathValue("id"),actor);if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,map[string]string{"my_role":role})
}
func(h *handler) leave(w http.ResponseWriter,r *http.Request,actor string){
 if err:=h.store.Leave(r.Context(),r.PathValue("id"),actor);err!=nil{storeError(w,err);return};w.WriteHeader(204)
}
func(h *handler) members(w http.ResponseWriter,r *http.Request,actor string){h.memberList(w,r,actor,false)}
func(h *handler) requests(w http.ResponseWriter,r *http.Request,actor string){h.memberList(w,r,actor,true)}
func(h *handler) memberList(w http.ResponseWriter,r *http.Request,actor string,pending bool){
 after,limit,ok:=page(w,r);if !ok{return}
 items,err:=h.store.Members(r.Context(),r.PathValue("id"),actor,after,limit+1,pending);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].AccountID}
 if items==nil{items=[]Member{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
func(h *handler) change(w http.ResponseWriter,r *http.Request,actor string){
 var in struct{Action string `json:"action"`};if !decode(w,r,&in){return}
 switch in.Action{case "approve","reject","remove","admin","moderator","member","ban","unban":default:fail(w,400,"invalid_action");return}
 if err:=h.store.Change(r.Context(),r.PathValue("id"),actor,r.PathValue("member"),in.Action);err!=nil{storeError(w,err);return};w.WriteHeader(204)
}
