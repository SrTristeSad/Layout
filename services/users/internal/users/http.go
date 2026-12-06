package users

import (
 "context"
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
 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)

type Authenticator interface {
 Introspect(context.Context,string)(identityclient.Principal,error)
}
type handler struct{store Store; auth Authenticator; media mediaclient.Media; social Social; limit *ratelimit.Limiter}
var usernamePattern=regexp.MustCompile("^[a-z0-9_]{3,30}$")
var prefixPattern=regexp.MustCompile("^[a-z0-9_]{2,30}$")
var reserved=map[string]bool{"admin":true,"administrator":true,"moderator":true,"support":true,"layout":true,"system":true,"api":true,"root":true,"me":true,"search":true,"profiles":true,"status":true}

type profileInput struct{
 Username string `json:"username"`
 DisplayName string `json:"display_name"`
 Bio string `json:"bio"`
 Visibility string `json:"visibility"`
}
func validText(v string,max int,multiline bool)bool{
 if !utf8.ValidString(v)||utf8.RuneCountInString(v)>max{return false}
 for _,r:=range v{if unicode.IsControl(r)&&!(multiline&&r=='\n'){return false}}
 return true
}
func normalize(in profileInput,id string,creating bool)(Profile,bool){
 p:=Profile{AccountID:id,Username:strings.ToLower(strings.TrimSpace(in.Username)),DisplayName:strings.TrimSpace(in.DisplayName),Bio:strings.TrimSpace(in.Bio),Visibility:in.Visibility}
 if creating&&p.Visibility==""{p.Visibility="private"}
 ok:=usernamePattern.MatchString(p.Username)&&!reserved[p.Username]&&p.DisplayName!=""&&validText(p.DisplayName,80,false)&&validText(p.Bio,500,true)&&(p.Visibility=="public"||p.Visibility=="private")
 return p,ok
}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func New(store Store,auth Authenticator)http.Handler{return NewWithMedia(store,auth,nil,nil)}
func NewWithMedia(store Store,auth Authenticator,media mediaclient.Media,social Social)http.Handler{
 h:=&handler{store:store,auth:auth,media:media,social:social,limit:ratelimit.New(60,time.Minute,10000)}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"users","status":"ok"})})
 mux.HandleFunc("GET /internal/v1/status",func(w http.ResponseWriter,r *http.Request){
  if err:=store.Ping(r.Context());err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,map[string]string{"service":"users","status":"ok"})
 })
 mux.HandleFunc("POST /internal/v1/profiles",h.protected(h.create))
 mux.HandleFunc("GET /internal/v1/profiles/me",h.protected(h.own))
 mux.HandleFunc("PUT /internal/v1/profiles/me",h.protected(h.update))
 mux.HandleFunc("GET /internal/v1/profiles/by-username/{username}",h.protected(h.visible))
 mux.HandleFunc("GET /internal/v1/profiles/search",h.protected(h.search))
 mux.HandleFunc("PUT /internal/v1/profiles/me/media",h.protected(h.setMedia))
 mux.HandleFunc("GET /internal/v1/profiles/by-username/{username}/media/{kind}",h.protected(h.getMedia))
 return mux
}
type action func(http.ResponseWriter,*http.Request,identityclient.Principal)
func(h *handler) protected(next action)http.HandlerFunc{
 return func(w http.ResponseWriter,r *http.Request){
  if len(r.Header.Values("Authorization"))!=1{w.Header().Set("WWW-Authenticate","Bearer");fail(w,401,"invalid_session");return}
  p,err:=h.auth.Introspect(r.Context(),r.Header.Get("Authorization"))
  if errors.Is(err,identityclient.ErrInvalidSession){w.Header().Set("WWW-Authenticate","Bearer");fail(w,401,"invalid_session");return}
  if err!=nil{fail(w,503,"identity_unavailable");return}
  raw,err:=hex.DecodeString(p.AccountID)
  if err!=nil||len(raw)!=16||hex.EncodeToString(raw)!=p.AccountID||!p.HasPermission("account.self"){fail(w,403,"forbidden");return}
  if ok,retry:=h.limit.Allow(p.AccountID,time.Now());!ok{
   w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return
  }
  next(w,r,p)
 }
}
func parse(w http.ResponseWriter,r *http.Request,id string,creating bool)(Profile,bool){
 var in profileInput
 media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if err!=nil||media!="application/json"{fail(w,415,"json_required");return Profile{},false}
 r.Body=http.MaxBytesReader(w,r.Body,8192)
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(&in)!=nil||d.Decode(new(any))!=io.EOF{fail(w,400,"invalid_json");return Profile{},false}
 p,ok:=normalize(in,id,creating)
 if !ok{fail(w,400,"invalid_profile")}
 return p,ok
}
func output(w http.ResponseWriter,v Profile,err error,status int){
 switch{
 case errors.Is(err,ErrMissing):fail(w,404,"profile_not_found")
 case errors.Is(err,ErrConflict):fail(w,409,"profile_conflict")
 case err!=nil:fail(w,503,"storage_unavailable")
 default:httpkit.JSON(w,status,v)
 }
}
func(h *handler) create(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 v,ok:=parse(w,r,a.AccountID,true);if !ok{return}
 p,err:=h.store.Create(r.Context(),v);output(w,p,err,201)
}
func(h *handler) update(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 v,ok:=parse(w,r,a.AccountID,false);if !ok{return}
 p,err:=h.store.Update(r.Context(),v);output(w,p,err,200)
}
func(h *handler) own(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 p,err:=h.store.Own(r.Context(),a.AccountID);output(w,p,err,200)
}
func(h *handler) visible(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 username:=strings.ToLower(r.PathValue("username"))
 if !usernamePattern.MatchString(username){fail(w,404,"profile_not_found");return}
 p,err:=h.store.Visible(r.Context(),a.AccountID,username)
 if err==nil&&h.social!=nil&&!h.canSee(w,r,a.AccountID,p.AccountID){return}
 output(w,p,err,200)
}
func(h *handler) search(w http.ResponseWriter,r *http.Request,a identityclient.Principal){
 q:=r.URL.Query()
 prefix:=strings.ToLower(strings.TrimSpace(q.Get("q")));after:=q.Get("after")
 limit:=20
 if raw:=q.Get("limit");raw!=""{n,err:=strconv.Atoi(raw);if err!=nil||n<1||n>50{fail(w,400,"invalid_limit");return};limit=n}
 if !prefixPattern.MatchString(prefix)||(after!=""&&(!usernamePattern.MatchString(after)||!strings.HasPrefix(after,prefix))){fail(w,400,"invalid_search");return}
 list,err:=h.store.Search(r.Context(),prefix,after,limit+1)
 if err!=nil{fail(w,503,"storage_unavailable");return}
 next:=""
 if len(list)>limit{list=list[:limit];next=list[len(list)-1].Username}
 if h.social!=nil{
  targets:=[]string{};for _,p:=range list{if p.AccountID!=a.AccountID{targets=append(targets,p.AccountID)}}
  relations,e:=h.social.Check(r.Context(),a.AccountID,targets);if e!=nil{fail(w,503,"social_unavailable");return}
  for _,id:=range targets{if _,ok:=relations[id];!ok{fail(w,503,"social_unavailable");return}}
  filtered:=[]Profile{};for _,p:=range list{if !relations[p.AccountID].Blocked{filtered=append(filtered,p)}};list=filtered
 }
 if list==nil{list=[]Profile{}}
 httpkit.JSON(w,200,map[string]any{"items":list,"next_cursor":next})
}
