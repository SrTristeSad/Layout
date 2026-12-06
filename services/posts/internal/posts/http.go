package posts

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/socialclient"
 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type Auth interface{Introspect(context.Context,string)(identityclient.Principal,error)}
type Social interface{Check(context.Context,string,[]string)(map[string]socialclient.Relation,error)}
type handler struct{store Store; auth Auth; social Social; media mediaclient.Media; community CommunityAccess; limit *ratelimit.Limiter}
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
func newID()(string,error){var b [16]byte;_,err:=rand.Read(b[:]);return hex.EncodeToString(b[:]),err}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func storeError(w http.ResponseWriter,err error){
 if errors.Is(err,ErrMissing){fail(w,404,"not_found")}else if errors.Is(err,ErrChanged){fail(w,409,"post_changed")}else{fail(w,503,"storage_unavailable")}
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
  for _,key:=range []string{"id","comment","media","community"}{if v:=r.PathValue(key);v!=""&&!idPattern.MatchString(v){fail(w,404,"not_found");return}}
  next(w,r,a.AccountID)
 }
}
func New(store Store,auth Auth,social Social)http.Handler{return NewWithMedia(store,auth,social,nil)}
func NewWithMedia(store Store,auth Auth,social Social,media mediaclient.Media)http.Handler{return NewWithServices(store,auth,social,media,nil)}
func NewWithServices(store Store,auth Auth,social Social,media mediaclient.Media,keys *serviceauth.Keyring)http.Handler{return NewWithCommunity(store,auth,social,media,keys,nil)}
func NewWithCommunity(store Store,auth Auth,social Social,media mediaclient.Media,keys *serviceauth.Keyring,community CommunityAccess)http.Handler{
 h:=&handler{store:store,auth:auth,social:social,media:media,community:community,limit:ratelimit.New(60,time.Minute,10000)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"posts","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){if store.Ping(r.Context())!=nil{fail(w,503,"storage_unavailable");return};httpkit.JSON(w,200,map[string]string{"service":"posts","status":"ok"})})
 for pattern,fn:=range map[string]action{
  "POST /communities/{community}/posts":h.createCommunity,"GET /communities/{community}/posts":h.communityTimeline,"PUT /communities/{community}/posts/{id}":h.updateCommunity,
  "PUT /communities/{community}/posts/{id}/moderation":h.moderate,"GET /communities/{community}/moderation/audit":h.moderationAudit,
  "POST /posts":h.create,"GET /posts/me":h.own,"GET /posts/{id}":h.get,
  "PUT /posts/{id}":h.update,"DELETE /posts/{id}":h.delete,
  "POST /posts/{id}/comments":h.addComment,"GET /posts/{id}/comments":h.comments,
  "DELETE /posts/{id}/comments/{comment}":h.deleteComment,
  "PUT /posts/{id}/media":h.setMedia,"GET /posts/{id}/media/{media}":h.getMedia,
  "PUT /posts/{id}/reaction":h.react,"DELETE /posts/{id}/reaction":h.unreact,
 }{method,path,_:=strings.Cut(pattern," ");mux.HandleFunc(method+" /internal/v1"+path,h.protected(fn))}
 registerFeed(mux,store,keys)
 registerPlatformModeration(mux,store,keys)
 return mux
}
func read(w http.ResponseWriter,r *http.Request,out any)bool{
 media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||media!="application/json"{fail(w,415,"json_required");return false}
 r.Body=http.MaxBytesReader(w,r.Body,32768);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(out)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return false};return true
}
func validBody(s string,max int)bool{
 if s==""||!utf8.ValidString(s)||utf8.RuneCountInString(s)>max{return false}
 for _,r:=range s{if unicode.IsControl(r)&&r!='\n'&&r!='\t'{return false}}
 return true
}
func input(w http.ResponseWriter,r *http.Request,creating bool)(Post,bool){
 var in struct{Body string `json:"body"`;Visibility string `json:"visibility"`}
 if !read(w,r,&in){return Post{},false}
 in.Body=strings.TrimSpace(in.Body)
 if creating&&in.Visibility==""{in.Visibility="private"}
 if !validBody(in.Body,5000)||(in.Visibility!="private"&&in.Visibility!="public"&&in.Visibility!="friends"){fail(w,400,"invalid_post");return Post{},false}
 return Post{Body:in.Body,Visibility:in.Visibility},true
}
func(h *handler) visible(w http.ResponseWriter,r *http.Request,actor string)(Post,bool){
 p,err:=h.store.Get(r.Context(),r.PathValue("id"));if err!=nil{storeError(w,err);return Post{},false}
 if p.Hidden||p.PlatformHidden{fail(w,404,"not_found");return Post{},false}
 if p.CommunityID!=""{
  if _,ok:=h.communityAccess(w,r,actor,p.CommunityID,"read");!ok{return Post{},false}
  if p.AuthorID==actor{return p,true}
  if !h.authorVisible(w,r,actor,p.AuthorID){return Post{},false};return p,true
 }
 if p.AuthorID==actor{return p,true}
 if p.Visibility=="private"{fail(w,404,"not_found");return Post{},false}
 rel,err:=h.social.Check(r.Context(),actor,[]string{p.AuthorID})
 v,ok:=rel[p.AuthorID];if err!=nil||!ok{fail(w,503,"social_unavailable");return Post{},false}
 if v.Blocked||(p.Visibility=="friends"&&!v.Friends){fail(w,404,"not_found");return Post{},false}
 if p.Visibility!="friends"&&p.Visibility!="public"{fail(w,404,"not_found");return Post{},false}
 return p,true
}
func(h *handler) create(w http.ResponseWriter,r *http.Request,actor string){
 p,ok:=input(w,r,true);if !ok{return};id,err:=newID();if err!=nil{fail(w,500,"internal_error");return}
 p.ID=id;p.AuthorID=actor;p,err=h.store.Create(r.Context(),p);if err!=nil{storeError(w,err);return};httpkit.JSON(w,201,p)
}
func(h *handler) get(w http.ResponseWriter,r *http.Request,actor string){if p,ok:=h.visible(w,r,actor);ok{httpkit.JSON(w,200,p)}}
func(h *handler) update(w http.ResponseWriter,r *http.Request,actor string){
 p,ok:=input(w,r,false);if !ok{return};p.ID=r.PathValue("id");p.AuthorID=actor
 p,err:=h.store.Update(r.Context(),p);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,p)
}
func(h *handler) delete(w http.ResponseWriter,r *http.Request,actor string){if err:=h.store.Delete(r.Context(),r.PathValue("id"),actor);err!=nil{storeError(w,err);return};w.WriteHeader(204)}
func page(w http.ResponseWriter,r *http.Request)(string,int,bool){
 q:=r.URL.Query();after:=q.Get("after");limit:=20
 if after!=""&&!idPattern.MatchString(after){fail(w,400,"invalid_cursor");return "",0,false}
 if raw:=q.Get("limit");raw!=""{n,e:=strconv.Atoi(raw);if e!=nil||n<1||n>50{fail(w,400,"invalid_limit");return "",0,false};limit=n}
 return after,limit,true
}
func(h *handler) own(w http.ResponseWriter,r *http.Request,actor string){
 after,limit,ok:=page(w,r);if !ok{return};list,err:=h.store.Own(r.Context(),actor,after,limit+1);if err!=nil{storeError(w,err);return}
 cursor:="";if len(list)>limit{list=list[:limit];cursor=list[len(list)-1].ID};if list==nil{list=[]Post{}}
 httpkit.JSON(w,200,map[string]any{"items":list,"next_cursor":cursor})
}
func(h *handler) addComment(w http.ResponseWriter,r *http.Request,actor string){
 p,ok:=h.visible(w,r,actor);if !ok{return}
 if p.CommunityID!=""{if _,ok=h.communityAccess(w,r,actor,p.CommunityID,"interact");!ok{return}}
 var in struct{Body string `json:"body"`};if !read(w,r,&in){return};in.Body=strings.TrimSpace(in.Body)
 if !validBody(in.Body,1000){fail(w,400,"invalid_comment");return}
 id,err:=newID();if err!=nil{fail(w,500,"internal_error");return}
 c,err:=h.store.AddComment(r.Context(),Comment{ID:id,PostID:p.ID,AuthorID:actor,Body:in.Body},p.Revision)
 if err!=nil{storeError(w,err);return};httpkit.JSON(w,201,c)
}
func(h *handler) comments(w http.ResponseWriter,r *http.Request,actor string){
 p,ok:=h.visible(w,r,actor);if !ok{return};after,limit,ok:=page(w,r);if !ok{return}
 rows,err:=h.store.Comments(r.Context(),p.ID,after,limit+1);if err!=nil{storeError(w,err);return}
 cursor:="";if len(rows)>limit{rows=rows[:limit];cursor=rows[len(rows)-1].ID}
 targets:=[]string{};seen:=map[string]bool{}
 for _,c:=range rows{if c.AuthorID!=actor&&!seen[c.AuthorID]{targets=append(targets,c.AuthorID);seen[c.AuthorID]=true}}
 rel,err:=h.social.Check(r.Context(),actor,targets);if err!=nil{fail(w,503,"social_unavailable");return}
 for _,id:=range targets{if _,ok:=rel[id];!ok{fail(w,503,"social_unavailable");return}}
 list:=[]Comment{};for _,c:=range rows{if !rel[c.AuthorID].Blocked{list=append(list,c)}}
 // Detect concurrent post edits/deletion before returning the comment page.
 current,err:=h.store.Get(r.Context(),p.ID);if err!=nil{storeError(w,err);return}
 if current.Revision!=p.Revision{fail(w,409,"post_changed");return}
 if p.CommunityID!=""{if _,ok=h.communityAccess(w,r,actor,p.CommunityID,"read");!ok{return}}
 httpkit.JSON(w,200,map[string]any{"items":list,"next_cursor":cursor})
}
func(h *handler) deleteComment(w http.ResponseWriter,r *http.Request,actor string){if err:=h.store.DeleteComment(r.Context(),r.PathValue("id"),r.PathValue("comment"),actor);err!=nil{storeError(w,err);return};w.WriteHeader(204)}
func(h *handler) react(w http.ResponseWriter,r *http.Request,actor string){
 p,ok:=h.visible(w,r,actor);if !ok{return};if p.CommunityID!=""{if _,ok=h.communityAccess(w,r,actor,p.CommunityID,"interact");!ok{return}};var in struct{Kind string `json:"kind"`};if !read(w,r,&in){return}
 switch in.Kind{case "like","love","haha","wow","sad","angry":default:fail(w,400,"invalid_reaction");return}
 if err:=h.store.React(r.Context(),p.ID,actor,in.Kind,p.Revision);err!=nil{storeError(w,err);return};w.WriteHeader(204)
}
func(h *handler) unreact(w http.ResponseWriter,r *http.Request,actor string){if err:=h.store.React(r.Context(),r.PathValue("id"),actor,"",0);err!=nil{storeError(w,err);return};w.WriteHeader(204)}
