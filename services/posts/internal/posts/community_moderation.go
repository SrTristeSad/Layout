package posts

import (
 "context"
 "database/sql"
 "net/http"
 "net/url"
 "strconv"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
)
type ModerationEntry struct{
 Seq int64 `json:"seq"`
 PostID string `json:"post_id"`
 ActorID string `json:"actor_id"`
 Hidden bool `json:"hidden"`
 CreatedAt time.Time `json:"created_at"`
}
type moderationStore interface{
 Moderate(context.Context,string,string,string,bool)error
 ModerationAudit(context.Context,string,int64,int)([]ModerationEntry,error)
}
func(p Postgres) Moderate(ctx context.Context,community,id,actor string,hidden bool)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var current bool
 if err=tx.QueryRowContext(ctx,"SELECT hidden FROM posts WHERE id=$1 AND community_id=$2 AND community_id<>'' FOR UPDATE",id,community).Scan(&current);err!=nil{return missing(err)}
 if current==hidden{return tx.Commit()}
 if _,err=tx.ExecContext(ctx,"UPDATE posts SET hidden=$2,revision=revision+1,updated_at=clock_timestamp() WHERE id=$1",id,hidden);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO community_post_audit(community_id,post_id,actor_id,hidden) VALUES($1,$2,$3,$4)",community,id,actor,hidden);err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) ModerationAudit(ctx context.Context,community string,before int64,limit int)([]ModerationEntry,error){
 if limit<1||limit>51||before<0{return nil,sql.ErrNoRows}
 rows,err:=p.DB.QueryContext(ctx,"SELECT seq,post_id,actor_id,hidden,created_at FROM community_post_audit WHERE community_id=$1 AND ($2::bigint=0 OR seq<$2) ORDER BY seq DESC LIMIT $3",community,before,limit);if err!=nil{return nil,err};defer rows.Close()
 out:=[]ModerationEntry{};for rows.Next(){var v ModerationEntry;if err=rows.Scan(&v.Seq,&v.PostID,&v.ActorID,&v.Hidden,&v.CreatedAt);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
func(h *handler) moderate(w http.ResponseWriter,r *http.Request,actor string){
 community,id:=r.PathValue("community"),r.PathValue("id")
 var in struct{Hidden *bool `json:"hidden"`}
 if !read(w,r,&in){return}
 if in.Hidden==nil{fail(w,400,"invalid_moderation");return}
 if _,ok:=h.communityAccess(w,r,actor,community,"moderate");!ok{return}
 s,ok:=h.store.(moderationStore);if !ok{fail(w,503,"storage_unavailable");return}
 if err:=s.Moderate(r.Context(),community,id,actor,*in.Hidden);err!=nil{storeError(w,err);return}
 w.WriteHeader(204)
}
func(h *handler) moderationAudit(w http.ResponseWriter,r *http.Request,actor string){
 community:=r.PathValue("community")
 if _,ok:=h.communityAccess(w,r,actor,community,"moderate");!ok{return}
 q,err:=url.ParseQuery(r.URL.RawQuery);if err!=nil||len(q["before"])>1||len(q["limit"])>1{fail(w,400,"invalid_query");return}
 var before int64;limit:=20
 if raw:=q.Get("before");raw!=""{before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<1{fail(w,400,"invalid_cursor");return}}
 if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>50{fail(w,400,"invalid_limit");return}}
 s,ok:=h.store.(moderationStore);if !ok{fail(w,503,"storage_unavailable");return}
 items,err:=s.ModerationAudit(r.Context(),community,before,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=strconv.FormatInt(items[len(items)-1].Seq,10)}
 if _,ok:=h.communityAccess(w,r,actor,community,"moderate");!ok{return}
 if items==nil{items=[]ModerationEntry{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
