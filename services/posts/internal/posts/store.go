package posts

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"

 "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)

//go:embed migrations/001_posts.sql
var migration string

//go:embed migrations/002_attachments.sql
var attachmentMigration string

//go:embed migrations/003_feed_index.sql
var feedMigration string

//go:embed migrations/004_notification_outbox.sql
var outboxMigration string

//go:embed migrations/005_community_posts.sql
var communityMigration string

//go:embed migrations/006_community_moderation.sql
var moderationMigration string

//go:embed migrations/007_platform_moderation.sql
var platformMigration string

var ErrMissing=errors.New("not found")
var ErrChanged=errors.New("post changed")
type Post struct {
 ID string `json:"id"`
 AuthorID string `json:"author_id"`
 CommunityID string `json:"community_id,omitempty"`
 Hidden bool `json:"-"`
 PlatformHidden bool `json:"-"`
 Body string `json:"body"`
 Visibility string `json:"visibility"`
 MediaIDs []string `json:"media_ids"`
 Revision int64 `json:"-"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type Comment struct {
 ID string `json:"id"`
 PostID string `json:"post_id"`
 AuthorID string `json:"author_id"`
 Body string `json:"body"`
 CreatedAt time.Time `json:"created_at"`
}
type Store interface {
 Ping(context.Context)error
 Create(context.Context,Post)(Post,error)
 Get(context.Context,string)(Post,error)
 Update(context.Context,Post)(Post,error)
 Delete(context.Context,string,string)error
 Own(context.Context,string,string,int)([]Post,error)
 AddComment(context.Context,Comment,int64)(Comment,error)
 Comments(context.Context,string,string,int)([]Comment,error)
 DeleteComment(context.Context,string,string,string)error
 React(context.Context,string,string,string,int64)error
}
type Postgres struct{DB *sql.DB;Notify bool}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716451)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS posts_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,sqlText:=range []string{migration,attachmentMigration,feedMigration,outboxMigration,communityMigration,moderationMigration,platformMigration}{
  version:=i+1
  var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM posts_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{
   if _,err=tx.ExecContext(ctx,sqlText);err!=nil{return err}
   if _,err=tx.ExecContext(ctx,"INSERT INTO posts_schema_versions(version) VALUES($1)",version);err!=nil{return err}
  }
 }
 return tx.Commit()
}
type scanner interface{Scan(...any)error}
const postCols="id,author_id,body,visibility,revision,created_at,updated_at,media_ids,community_id,hidden,platform_hidden"
const commentCols="id,post_id,author_id,body,created_at"
func missing(err error)error{if errors.Is(err,sql.ErrNoRows){return ErrMissing};return err}
func scanPost(s scanner)(v Post,err error){err=s.Scan(&v.ID,&v.AuthorID,&v.Body,&v.Visibility,&v.Revision,&v.CreatedAt,&v.UpdatedAt,pq.Array(&v.MediaIDs),&v.CommunityID,&v.Hidden,&v.PlatformHidden);return v,missing(err)}
func scanComment(s scanner)(v Comment,err error){err=s.Scan(&v.ID,&v.PostID,&v.AuthorID,&v.Body,&v.CreatedAt);return v,missing(err)}
func(p Postgres) Create(ctx context.Context,v Post)(Post,error){
 return scanPost(p.DB.QueryRowContext(ctx,"INSERT INTO posts(id,author_id,body,visibility,community_id) VALUES($1,$2,$3,$4,$5) RETURNING "+postCols,v.ID,v.AuthorID,v.Body,v.Visibility,v.CommunityID))
}
func(p Postgres) Get(ctx context.Context,id string)(Post,error){
 return scanPost(p.DB.QueryRowContext(ctx,"SELECT "+postCols+" FROM posts WHERE id=$1",id))
}
func(p Postgres) Update(ctx context.Context,v Post)(Post,error){
 return scanPost(p.DB.QueryRowContext(ctx,"UPDATE posts SET body=$3,visibility=$4,revision=revision+1,updated_at=clock_timestamp() WHERE id=$1 AND author_id=$2 AND community_id='' AND NOT platform_hidden RETURNING "+postCols,v.ID,v.AuthorID,v.Body,v.Visibility))
}
func affected(result sql.Result,err error)error{if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return ErrMissing};return nil}
func(p Postgres) Delete(ctx context.Context,id,actor string)error{
 return affected(p.DB.ExecContext(ctx,"DELETE FROM posts WHERE id=$1 AND author_id=$2",id,actor))
}
func(p Postgres) Own(ctx context.Context,actor,after string,limit int)([]Post,error){
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+postCols+" FROM posts WHERE author_id=$1 AND community_id='' AND NOT platform_hidden AND id>$2 ORDER BY id LIMIT $3",actor,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Post{};for rows.Next(){v,e:=scanPost(rows);if e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
func lockRevision(ctx context.Context,tx *sql.Tx,id string,revision int64)error{
 var current int64
 if err:=tx.QueryRowContext(ctx,"SELECT revision FROM posts WHERE id=$1 AND NOT platform_hidden FOR UPDATE",id).Scan(&current);err!=nil{return missing(err)}
 if current!=revision{return ErrChanged};return nil
}
func(p Postgres) AddComment(ctx context.Context,v Comment,revision int64)(Comment,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Comment{},err};defer tx.Rollback()
 if err=lockRevision(ctx,tx,v.PostID,revision);err!=nil{return Comment{},err}
 out,err:=scanComment(tx.QueryRowContext(ctx,"INSERT INTO comments(id,post_id,author_id,body) VALUES($1,$2,$3,$4) RETURNING "+commentCols,v.ID,v.PostID,v.AuthorID,v.Body))
 if err!=nil{return Comment{},err}
 if p.Notify{
  var owner string
  if err=tx.QueryRowContext(ctx,"SELECT author_id FROM posts WHERE id=$1",v.PostID).Scan(&owner);err!=nil{return Comment{},err}
  if err=notificationkit.Enqueue(ctx,tx,"posts","comment",v.AuthorID,owner,v.PostID);err!=nil{return Comment{},err}
 }
 return out,tx.Commit()
}
func(p Postgres) Comments(ctx context.Context,id,after string,limit int)([]Comment,error){
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+commentCols+" FROM comments WHERE post_id=$1 AND id>$2 ORDER BY id LIMIT $3",id,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Comment{};for rows.Next(){v,e:=scanComment(rows);if e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
// The comment author can delete their own comment even after losing post access.
// The post owner may remove any comment on their own post.
func(p Postgres) DeleteComment(ctx context.Context,post,id,actor string)error{
 return affected(p.DB.ExecContext(ctx,"DELETE FROM comments c USING posts p WHERE c.post_id=p.id AND c.post_id=$1 AND c.id=$2 AND (c.author_id=$3 OR p.author_id=$3)",post,id,actor))
}
func(p Postgres) React(ctx context.Context,post,actor,kind string,revision int64)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if kind==""{
  // Lock existing post so removal cannot race with reaction insertion.
  var ignored string
  e:=tx.QueryRowContext(ctx,"SELECT id FROM posts WHERE id=$1 FOR UPDATE",post).Scan(&ignored);if e!=nil&&!errors.Is(e,sql.ErrNoRows){return e}
  _,err=tx.ExecContext(ctx,"DELETE FROM reactions WHERE post_id=$1 AND account_id=$2",post,actor)
 }else{
  if err=lockRevision(ctx,tx,post,revision);err!=nil{return err}
  // The post lock serializes reaction mutations and determines whether
  // this is a new reaction or merely a change of kind.
  result,e:=tx.ExecContext(ctx,"INSERT INTO reactions(post_id,account_id,kind) VALUES($1,$2,$3) ON CONFLICT(post_id,account_id) DO NOTHING",post,actor,kind)
  if e!=nil{return e};n,e:=result.RowsAffected();if e!=nil{return e}
  if n==0{_,err=tx.ExecContext(ctx,"UPDATE reactions SET kind=$3 WHERE post_id=$1 AND account_id=$2",post,actor,kind)}else if p.Notify{
   var owner string
   if err=tx.QueryRowContext(ctx,"SELECT author_id FROM posts WHERE id=$1",post).Scan(&owner);err!=nil{return err}
   err=notificationkit.Enqueue(ctx,tx,"posts","reaction",actor,owner,post)
  }
 }
 if err!=nil{return err};return tx.Commit()
}

func(p Postgres) SetMedia(ctx context.Context,id,actor string,ids []string)(Post,error){
 if ids==nil{ids=[]string{}}
 return scanPost(p.DB.QueryRowContext(ctx,"UPDATE posts SET media_ids=$3,revision=revision+1,updated_at=clock_timestamp() WHERE id=$1 AND author_id=$2 AND NOT hidden AND NOT platform_hidden RETURNING "+postCols,id,actor,pq.Array(ids)))
}
