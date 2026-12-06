package posts

import (
 "context"
 "database/sql"
 "errors"
 "net/http"
 "time"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type PlatformHold struct{
 Case string `json:"case_id"`
 Subject string `json:"subject_id"`
 Actor string `json:"actor_id"`
 Version int64 `json:"version"`
 Active *bool `json:"active"`
}
type platformStore interface{SetPlatformHold(context.Context,string,PlatformHold)error}
func(p Postgres) SetPlatformHold(ctx context.Context,id string,v PlatformHold)error{
 if !idPattern.MatchString(id)||!idPattern.MatchString(v.Case)||!idPattern.MatchString(v.Subject)||!idPattern.MatchString(v.Actor)||v.Version<1||v.Active==nil{return ErrChanged}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var author string
 if err=tx.QueryRowContext(ctx,"SELECT author_id FROM posts WHERE id=$1 FOR UPDATE",id).Scan(&author);err!=nil{return missing(err)}
 if author!=v.Subject{return ErrChanged}
 var previousPost,previousActor string;var version int64;var active bool
 err=tx.QueryRowContext(ctx,"SELECT post_id,version,active,actor_id FROM platform_post_holds WHERE case_id=$1",v.Case).Scan(&previousPost,&version,&active,&previousActor)
 if err==nil{
  if previousPost!=id{return ErrChanged}
  if version>v.Version{return tx.Commit()}
  if version==v.Version{if active!=*v.Active||previousActor!=v.Actor{return ErrChanged};return tx.Commit()}
 }else if !errors.Is(err,sql.ErrNoRows){return err}
 // A case is bound to one post forever. The upsert guards against
 // concurrent malformed requests targeting different posts.
 result,err:=tx.ExecContext(ctx,`INSERT INTO platform_post_holds(case_id,post_id,version,active,actor_id)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT(case_id) DO UPDATE SET version=EXCLUDED.version,active=EXCLUDED.active,actor_id=EXCLUDED.actor_id,updated_at=clock_timestamp()
 WHERE platform_post_holds.post_id=EXCLUDED.post_id AND platform_post_holds.version<EXCLUDED.version`,v.Case,id,v.Version,*v.Active,v.Actor)
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n!=1{return ErrChanged}
 if _,err=tx.ExecContext(ctx,"UPDATE posts SET platform_hidden=EXISTS(SELECT 1 FROM platform_post_holds WHERE post_id=$1 AND active),revision=revision+1,updated_at=clock_timestamp() WHERE id=$1",id);err!=nil{return err}
 return tx.Commit()
}
func registerPlatformModeration(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(600,time.Minute,1)
 mux.HandleFunc("PUT /internal/v1/platform-moderation/posts/{id}",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="moderation"{fail(w,403,"service_forbidden");return}
  if ok,_:=limit.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  id:=r.PathValue("id");var v PlatformHold
  if !read(w,r,&v){return}
  if !idPattern.MatchString(id)||!idPattern.MatchString(v.Case)||!idPattern.MatchString(v.Subject)||!idPattern.MatchString(v.Actor)||v.Version<1||v.Active==nil{fail(w,400,"invalid_hold");return}
  s,ok:=store.(platformStore);if !ok{fail(w,503,"storage_unavailable");return}
  ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second);defer cancel()
  if err:=s.SetPlatformHold(ctx,id,v);err!=nil{storeError(w,err);return}
  w.WriteHeader(204)
 })
}
