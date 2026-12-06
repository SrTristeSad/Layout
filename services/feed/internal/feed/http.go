package feed

import (
 "context"
 "errors"
 "net/http"
 "net/url"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
)
type Auth interface{Introspect(context.Context,string)(identityclient.Principal,error)}
type Graph interface{Authors(context.Context,string)([]feedkit.Author,error)}
type Content interface{Posts(context.Context,feedkit.Query)([]feedkit.Post,error)}
type handler struct{auth Auth;graph Graph;content Content;limit *ratelimit.Limiter;slots chan struct{}}
func fail(w http.ResponseWriter,status int,code string){httpkit.JSON(w,status,map[string]string{"error":code})}
func New(auth Auth,graph Graph,content Content)http.Handler{
 h:=&handler{auth:auth,graph:graph,content:content,limit:ratelimit.New(30,time.Minute,10000),slots:make(chan struct{},16)}
 mux:=http.NewServeMux()
 health:=func(w http.ResponseWriter,r *http.Request){httpkit.JSON(w,200,map[string]string{"service":"feed","status":"ok"})}
 mux.HandleFunc("GET /healthz",health)
 mux.HandleFunc("GET /internal/v1/status",health)
 mux.HandleFunc("GET /internal/v1/timeline",h.timeline)
 return mux
}
func graphError(w http.ResponseWriter,err error){
 if errors.Is(err,feedkit.ErrGraphLimit){fail(w,409,"feed_graph_limit");return}
 fail(w,503,"social_unavailable")
}
func(h *handler) timeline(w http.ResponseWriter,r *http.Request){
 if len(r.Header.Values("Authorization"))!=1{fail(w,401,"invalid_session");return}
 // Keep cumulative dependency latency below the gateway header timeout.
 ctx,cancel:=context.WithTimeout(r.Context(),4*time.Second);defer cancel()
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:w.Header().Set("Retry-After","1");fail(w,429,"busy");return}
 a,err:=h.auth.Introspect(ctx,r.Header.Get("Authorization"))
 if errors.Is(err,identityclient.ErrInvalidSession){fail(w,401,"invalid_session");return}
 if err!=nil{fail(w,503,"identity_unavailable");return}
 if !feedkit.ID.MatchString(a.AccountID)||!a.HasPermission("account.self"){fail(w,403,"forbidden");return}
 if ok,retry:=h.limit.Allow(a.AccountID,time.Now());!ok{w.Header().Set("Retry-After",strconv.FormatInt(int64((retry+time.Second-1)/time.Second),10));fail(w,429,"rate_limited");return}
 values,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(values["limit"])>1||len(values["before"])>1{fail(w,400,"invalid_query");return}
 limit:=20
 if raw:=values.Get("limit");raw!=""{n,e:=strconv.Atoi(raw);if e!=nil||n<1||n>feedkit.MaxPage{fail(w,400,"invalid_limit");return};limit=n}
 before:=values.Get("before")
 if _,err=feedkit.Decode(before);err!=nil{fail(w,400,"invalid_cursor");return}
 authors,err:=h.graph.Authors(ctx,a.AccountID);if err!=nil{graphError(w,err);return}
 items,err:=h.content.Posts(ctx,feedkit.Query{Viewer:a.AccountID,Authors:authors,Before:before,Limit:limit+1})
 if err!=nil||len(items)>limit+1{fail(w,503,"posts_unavailable");return}
 cursor:=""
 if len(items)>limit{items=items[:limit];last:=items[len(items)-1];cursor=feedkit.Encode(feedkit.Cursor{Time:last.CreatedAt,ID:last.ID})}
 // Refresh the graph after selecting candidates. Do not return items that
 // became blocked, unfollowed, or lost friendship since the first read.
 current,err:=h.graph.Authors(ctx,a.AccountID);if err!=nil{graphError(w,err);return}
 eligible:=map[string]bool{};for _,v:=range current{eligible[v.ID]=v.Friend}
 result:=[]feedkit.Post{};for _,p:=range items{if feedkit.Allowed(a.AccountID,eligible,p){result=append(result,p)}}
 httpkit.JSON(w,200,map[string]any{"items":result,"next_cursor":cursor})
}
