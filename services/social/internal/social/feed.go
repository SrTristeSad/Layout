package social

import (
 "context"
 "net/http"
 "time"

 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type feedStore interface{FeedAuthors(context.Context,string)([]feedkit.Author,error)}
func(p Postgres) FeedAuthors(ctx context.Context,viewer string)([]feedkit.Author,error){
 rows,err:=p.DB.QueryContext(ctx,`SELECT CASE WHEN low_id=$1 THEN high_id ELSE low_id END AS peer, friends
 FROM relationship_pairs
 WHERE NOT (low_blocks OR high_blocks)
 AND ((low_id=$1 AND (low_follows OR friends)) OR (high_id=$1 AND (high_follows OR friends)))
 ORDER BY peer LIMIT $2`,viewer,feedkit.MaxAuthors+1)
 if err!=nil{return nil,err};defer rows.Close()
 items:=[]feedkit.Author{}
 for rows.Next(){var a feedkit.Author;if err=rows.Scan(&a.ID,&a.Friend);err!=nil{return nil,err};items=append(items,a)}
 if err=rows.Err();err!=nil{return nil,err}
 if len(items)>feedkit.MaxAuthors{return nil,feedkit.ErrGraphLimit}
 return items,nil
}
func registerFeed(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(2400,time.Minute,1)
 mux.HandleFunc("GET /internal/v1/feed/authors/{id}",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="feed"{fail(w,403,"service_forbidden");return}
  if ok,_:=limit.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  id:=r.PathValue("id");if !validID(id){fail(w,400,"invalid_account");return}
  s,ok:=store.(feedStore);if !ok{fail(w,503,"storage_unavailable");return}
  items,err:=s.FeedAuthors(r.Context(),id)
  if err==feedkit.ErrGraphLimit{fail(w,409,"feed_graph_limit");return}
  if err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,items)
 })
}
