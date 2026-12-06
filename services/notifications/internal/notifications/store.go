package notifications

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"

 "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
//go:embed migrations/001_notifications.sql
var migration string

//go:embed migrations/002_moderation.sql
var moderationMigration string
var ErrMissing=errors.New("notification not found")
var ErrConflict=errors.New("event conflict")
var kinds=[]string{"message","comment","reaction","follow","friend_request","friend_accept","moderation_warning","moderation_report_resolved","moderation_appeal_accepted","moderation_appeal_rejected"}
type Item struct{
 Seq int64 `json:"seq"`
 Kind string `json:"kind"`
 Actor string `json:"actor_id,omitempty"`
 Resource string `json:"resource_id"`
 Created time.Time `json:"created_at"`
 Read bool `json:"read"`
}
type Store interface{
 Ping(context.Context)error
 Ingest(context.Context,string,notificationkit.Event)error
 List(context.Context,string,int64,int,bool)([]Item,error)
 Count(context.Context,string)(int64,error)
 Read(context.Context,string,int64)error
 ReadAll(context.Context,string,int64)error
 Preferences(context.Context,string)(map[string]bool,error)
 SetPreference(context.Context,string,string,bool)error
}
type Postgres struct{DB *sql.DB}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716481)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS notification_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,sqlText:=range []string{migration,moderationMigration}{
  version:=i+1;var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM notification_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{if _,err=tx.ExecContext(ctx,sqlText);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO notification_schema_versions VALUES($1)",version);err!=nil{return err}}
 }
 return tx.Commit()
}
func(p Postgres) Ingest(ctx context.Context,source string,e notificationkit.Event)error{return p.IngestFiltered(ctx,source,e,false)}
func(p Postgres) IngestFiltered(ctx context.Context,source string,e notificationkit.Event,blocked bool)error{
 if !e.Valid(source){return ErrConflict}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 // Retain suppressed events as deduplication receipts. A retry cannot
 // resurrect an event that was suppressed by the recipient's preference.
 result,err:=tx.ExecContext(ctx,"INSERT INTO notifications(source,event_id,kind,recipient_id,actor_id,resource_id,suppressed) VALUES($1,$2,$3,$4,$5,$6,($7::boolean OR NOT COALESCE((SELECT enabled FROM notification_preferences WHERE account_id=$4 AND kind=$3),true))) ON CONFLICT(source,event_id) DO NOTHING",source,e.ID,e.Kind,e.Recipient,e.Actor,e.Resource,blocked)
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err}
 if n==0{
  var matches bool
  if err=tx.QueryRowContext(ctx,"SELECT kind=$3 AND recipient_id=$4 AND actor_id=$5 AND resource_id=$6 FROM notifications WHERE source=$1 AND event_id=$2",source,e.ID,e.Kind,e.Recipient,e.Actor,e.Resource).Scan(&matches);err!=nil{return err}
  if !matches{return ErrConflict}
 }
 return tx.Commit()
}
func(p Postgres) List(ctx context.Context,owner string,before int64,limit int,unread bool)([]Item,error){return p.ListVisible(ctx,owner,before,limit,unread,nil)}
func(p Postgres) ListVisible(ctx context.Context,owner string,before int64,limit int,unread bool,blocked []string)([]Item,error){
 if blocked==nil{blocked=[]string{}}
 if limit<1||limit>51||before<0{return nil,ErrConflict}
 rows,err:=p.DB.QueryContext(ctx,"SELECT seq,kind,CASE WHEN source='moderation' THEN '' ELSE actor_id END,resource_id,created_at,read_at IS NOT NULL FROM notifications WHERE recipient_id=$1 AND NOT suppressed AND ($2::bigint=0 OR seq<$2) AND (NOT $3::boolean OR read_at IS NULL) AND (source='moderation' OR NOT (actor_id=ANY($5))) ORDER BY seq DESC LIMIT $4",owner,before,unread,limit,pq.Array(blocked))
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Item{};for rows.Next(){var v Item;if err=rows.Scan(&v.Seq,&v.Kind,&v.Actor,&v.Resource,&v.Created,&v.Read);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
func(p Postgres) Count(ctx context.Context,owner string)(int64,error){return p.CountVisible(ctx,owner,nil)}
func(p Postgres) CountVisible(ctx context.Context,owner string,blocked []string)(n int64,err error){
 if blocked==nil{blocked=[]string{}}
 err=p.DB.QueryRowContext(ctx,"SELECT count(*) FROM notifications WHERE recipient_id=$1 AND NOT suppressed AND read_at IS NULL AND (source='moderation' OR NOT (actor_id=ANY($2)))",owner,pq.Array(blocked)).Scan(&n);return
}
func(p Postgres) Read(ctx context.Context,owner string,seq int64)error{
 result,err:=p.DB.ExecContext(ctx,"UPDATE notifications SET read_at=COALESCE(read_at,clock_timestamp()) WHERE recipient_id=$1 AND seq=$2 AND NOT suppressed",owner,seq)
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n==0{return ErrMissing};return nil
}
func(p Postgres) ReadAll(ctx context.Context,owner string,through int64)error{
 _,err:=p.DB.ExecContext(ctx,"UPDATE notifications SET read_at=clock_timestamp() WHERE recipient_id=$1 AND seq<=$2 AND NOT suppressed AND read_at IS NULL",owner,through);return err
}
func(p Postgres) Preferences(ctx context.Context,owner string)(map[string]bool,error){
 rows,err:=p.DB.QueryContext(ctx,"SELECT kind,enabled FROM notification_preferences WHERE account_id=$1",owner)
 if err!=nil{return nil,err};defer rows.Close()
 out:=map[string]bool{};for _,k:=range kinds{out[k]=true}
 for rows.Next(){var k string;var v bool;if err=rows.Scan(&k,&v);err!=nil{return nil,err};out[k]=v}
 return out,rows.Err()
}
func(p Postgres) SetPreference(ctx context.Context,owner,kind string,enabled bool)error{
 _,err:=p.DB.ExecContext(ctx,"INSERT INTO notification_preferences(account_id,kind,enabled) VALUES($1,$2,$3) ON CONFLICT(account_id,kind) DO UPDATE SET enabled=EXCLUDED.enabled",owner,kind,enabled);return err
}
