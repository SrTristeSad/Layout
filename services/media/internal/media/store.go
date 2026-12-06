package media

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"

 _ "github.com/lib/pq"
)

//go:embed migrations/001_media.sql
var migration string

var ErrMissing=errors.New("media not found")
var ErrQuota=errors.New("media quota exceeded")
const OwnerQuota int64=256<<20
const OwnerFiles int64=200

type File struct{
 ID string `json:"id"`
 OwnerID string `json:"owner_id"`
 ContentType string `json:"content_type"`
 Size int64 `json:"size_bytes"`
 Width int `json:"width"`
 Height int `json:"height"`
 SHA256 string `json:"sha256"`
 CreatedAt time.Time `json:"created_at"`
}
type Store interface{
 Ping(context.Context)error
 Create(context.Context,File)(File,error)
 Get(context.Context,string,string)(File,error)
 List(context.Context,string,string,int)([]File,error)
 Delete(context.Context,string,string)error
}
type Postgres struct{DB *sql.DB}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716461)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS media_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 var exists bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM media_schema_versions WHERE version=1)").Scan(&exists);err!=nil{return err}
 if !exists{
  if _,err=tx.ExecContext(ctx,migration);err!=nil{return err}
  if _,err=tx.ExecContext(ctx,"INSERT INTO media_schema_versions(version) VALUES(1)");err!=nil{return err}
 }
 return tx.Commit()
}
const cols="id,owner_id,content_type,size_bytes,width,height,sha256,created_at"
type scanner interface{Scan(...any)error}
func scan(s scanner)(f File,err error){
 err=s.Scan(&f.ID,&f.OwnerID,&f.ContentType,&f.Size,&f.Width,&f.Height,&f.SHA256,&f.CreatedAt)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func(p Postgres) Create(ctx context.Context,f File)(File,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return File{},err};defer tx.Rollback()
 // Serialize concurrent reservations by the same account.
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,28716461))",f.OwnerID);err!=nil{return File{},err}
 var total,count int64
 if err=tx.QueryRowContext(ctx,"SELECT COALESCE(sum(size_bytes),0),count(*) FROM media_files WHERE owner_id=$1",f.OwnerID).Scan(&total,&count);err!=nil{return File{},err}
 if f.Size>OwnerQuota-total||count>=OwnerFiles{return File{},ErrQuota}
 out,err:=scan(tx.QueryRowContext(ctx,"INSERT INTO media_files(id,owner_id,content_type,size_bytes,width,height,sha256) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING "+cols,f.ID,f.OwnerID,f.ContentType,f.Size,f.Width,f.Height,f.SHA256))
 if err!=nil{return File{},err};if err=tx.Commit();err!=nil{return File{},err};return out,nil
}
func(p Postgres) Get(ctx context.Context,owner,id string)(File,error){
 return scan(p.DB.QueryRowContext(ctx,"SELECT "+cols+" FROM media_files WHERE owner_id=$1 AND id=$2",owner,id))
}
func(p Postgres) List(ctx context.Context,owner,after string,limit int)([]File,error){
 if limit<1||limit>51{return nil,errors.New("invalid limit")}
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+cols+" FROM media_files WHERE owner_id=$1 AND id>$2 ORDER BY id LIMIT $3",owner,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]File{};for rows.Next(){f,err:=scan(rows);if err!=nil{return nil,err};out=append(out,f)}
 return out,rows.Err()
}
func(p Postgres) Delete(ctx context.Context,owner,id string)error{
 result,err:=p.DB.ExecContext(ctx,"DELETE FROM media_files WHERE owner_id=$1 AND id=$2",owner,id)
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return ErrMissing};return nil
}
