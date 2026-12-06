package admin

import (
 "context"
 "database/sql"
 _ "embed"
 "encoding/json"
 "errors"
 "time"

 _ "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/platformconfig"
)
//go:embed migrations/001_settings.sql
var migration string
var ErrConflict=errors.New("settings revision conflict")
type SettingsStore interface{
 Get(context.Context)(platformconfig.Config,error)
 Set(context.Context,string,platformconfig.Config)(platformconfig.Config,error)
 Audit(context.Context,int64,int)([]SettingsAudit,error)
 Ping(context.Context)error
}
type Postgres struct{DB *sql.DB}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716501)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS admin_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 var exists bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM admin_schema_versions WHERE version=1)").Scan(&exists);err!=nil{return err}
 if !exists{if _,err=tx.ExecContext(ctx,migration);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO admin_schema_versions VALUES(1)");err!=nil{return err}}
 return tx.Commit()
}
const cols="name,registration_enabled,maintenance,chat_enabled,community_enabled,revision"
type scanner interface{Scan(...any)error}
func scan(s scanner)(v platformconfig.Config,err error){err=s.Scan(&v.Name,&v.Registration,&v.Maintenance,&v.Chat,&v.Community,&v.Revision);return}
func(p Postgres) Get(ctx context.Context)(platformconfig.Config,error){return scan(p.DB.QueryRowContext(ctx,"SELECT "+cols+" FROM platform_settings WHERE singleton"))}
func(p Postgres) Set(ctx context.Context,actor string,next platformconfig.Config)(platformconfig.Config,error){
 if !next.Valid()||!idPattern.MatchString(actor){return platformconfig.Config{},ErrConflict}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return platformconfig.Config{},err};defer tx.Rollback()
 prev,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+" FROM platform_settings WHERE singleton FOR UPDATE"));if err!=nil{return platformconfig.Config{},err}
 if prev.Revision!=next.Revision{return platformconfig.Config{},ErrConflict}
 if prev==next{return prev,tx.Commit()}
 next.Revision++
 if _,err=tx.ExecContext(ctx,"UPDATE platform_settings SET name=$1,registration_enabled=$2,maintenance=$3,chat_enabled=$4,community_enabled=$5,revision=$6 WHERE singleton",next.Name,next.Registration,next.Maintenance,next.Chat,next.Community,next.Revision);err!=nil{return platformconfig.Config{},err}
 before,_:=json.Marshal(prev);after,_:=json.Marshal(next)
 if _,err=tx.ExecContext(ctx,"INSERT INTO settings_audit(actor_id,previous,current) VALUES($1,$2::jsonb,$3::jsonb)",actor,string(before),string(after));err!=nil{return platformconfig.Config{},err}
 return next,tx.Commit()
}
type SettingsAudit struct{
 Seq int64 `json:"seq"`
 Actor string `json:"actor_id"`
 Previous json.RawMessage `json:"previous"`
 Current json.RawMessage `json:"current"`
 CreatedAt time.Time `json:"created_at"`
}
func(p Postgres) Audit(ctx context.Context,before int64,limit int)([]SettingsAudit,error){
 if before<0||limit<1||limit>51{return nil,ErrConflict}
 rows,err:=p.DB.QueryContext(ctx,"SELECT seq,actor_id,previous,current,created_at FROM settings_audit WHERE ($1::bigint=0 OR seq<$1) ORDER BY seq DESC LIMIT $2",before,limit);if err!=nil{return nil,err};defer rows.Close()
 out:=[]SettingsAudit{};for rows.Next(){var v SettingsAudit;if err=rows.Scan(&v.Seq,&v.Actor,&v.Previous,&v.Current,&v.CreatedAt);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
