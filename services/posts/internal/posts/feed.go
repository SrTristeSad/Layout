package posts

import (
 "context"
 "database/sql"
 "net/http"
 "time"

 "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type feedStore interface{FeedPosts(context.Context,feedkit.Query)([]feedkit.Post,error)}
func(p Postgres) FeedPosts(ctx context.Context,q feedkit.Query)([]feedkit.Post,error){
 if !q.Valid(){return nil,feedkit.ErrCursor}
 cursor,err:=feedkit.Decode(q.Before);if err!=nil{return nil,err}
 var before sql.NullTime
 if !cursor.Time.IsZero(){before=sql.NullTime{Time:cursor.Time,Valid:true}}
 authors,friends:=[]string{},[]string{}
 for _,a:=range q.Authors{authors=append(authors,a.ID);if a.Friend{friends=append(friends,a.ID)}}
 rows,err:=p.DB.QueryContext(ctx,`SELECT `+postCols+` FROM posts
 WHERE community_id='' AND NOT platform_hidden AND (author_id=$1 OR (author_id=ANY($2) AND (visibility='public' OR (visibility='friends' AND author_id=ANY($3)))))
 AND ($4::timestamptz IS NULL OR (created_at,id)<($4::timestamptz,$5::text COLLATE "C"))
 ORDER BY created_at DESC,id DESC LIMIT $6`,q.Viewer,pq.Array(authors),pq.Array(friends),before,cursor.ID,q.Limit)
 if err!=nil{return nil,err};defer rows.Close()
 items:=[]feedkit.Post{}
 for rows.Next(){p,err:=scanPost(rows);if err!=nil{return nil,err};items=append(items,feedkit.Post{ID:p.ID,AuthorID:p.AuthorID,Body:p.Body,Visibility:p.Visibility,MediaIDs:p.MediaIDs,CreatedAt:p.CreatedAt,UpdatedAt:p.UpdatedAt})}
 return items,rows.Err()
}
func registerFeed(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(1200,time.Minute,1)
 mux.HandleFunc("POST /internal/v1/feed/posts",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="feed"{fail(w,403,"service_forbidden");return}
  if ok,_:=limit.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  var q feedkit.Query
  if !readFeedQuery(w,r,&q){return}
  if !q.Valid(){fail(w,400,"invalid_feed_query");return}
  s,ok:=store.(feedStore);if !ok{fail(w,503,"storage_unavailable");return}
  items,err:=s.FeedPosts(r.Context(),q);if err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,items)
 })
}
