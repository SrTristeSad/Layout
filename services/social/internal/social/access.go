package social

import (
 "context"
 "encoding/json"
 "io"
 "mime"
 "net/http"
 "time"

 "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type AccessStore interface{Check(context.Context,string,[]string)(map[string]socialclient.Relation,error)}
func(p Postgres) Check(ctx context.Context,viewer string,targets []string)(map[string]socialclient.Relation,error){
 result:=make(map[string]socialclient.Relation,len(targets))
 for _,id:=range targets{result[id]=socialclient.Relation{}}
 rows,err:=p.DB.QueryContext(ctx,"SELECT CASE WHEN low_id=$1 THEN high_id ELSE low_id END, low_blocks OR high_blocks, friends FROM relationship_pairs WHERE (low_id=$1 AND high_id=ANY($2)) OR (high_id=$1 AND low_id=ANY($2))",viewer,pq.Array(targets))
 if err!=nil{return nil,err};defer rows.Close()
 for rows.Next(){var id string;var rel socialclient.Relation;if err=rows.Scan(&id,&rel.Blocked,&rel.Friends);err!=nil{return nil,err};result[id]=rel}
 return result,rows.Err()
}
func registerAccess(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 registerBlockedPeers(mux,store,keys)
 limiter:=ratelimit.New(2400,time.Minute,4)
 mux.HandleFunc("POST /internal/v1/access/check",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||(name!="posts"&&name!="users"&&name!="chat"&&name!="notifications"){fail(w,403,"service_forbidden");return}
  if ok,_:=limiter.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  media,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"));if err!=nil||media!="application/json"{fail(w,415,"json_required");return}
  r.Body=http.MaxBytesReader(w,r.Body,8192)
  var in socialclient.Request
  d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
  if d.Decode(&in)!=nil||d.Decode(new(any))!=io.EOF||!validID(in.Viewer)||len(in.Targets)<1||len(in.Targets)>51{fail(w,400,"invalid_check");return}
  for _,id:=range in.Targets{if !validID(id){fail(w,400,"invalid_check");return}}
  s,ok:=store.(AccessStore);if !ok{fail(w,503,"storage_unavailable");return}
  result,err:=s.Check(r.Context(),in.Viewer,in.Targets);if err!=nil{fail(w,503,"storage_unavailable");return}
  httpkit.JSON(w,200,result)
 })
}
