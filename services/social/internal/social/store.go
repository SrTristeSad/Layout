package social

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"

 _ "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)

//go:embed migrations/001_relationships.sql
var migration string

//go:embed migrations/002_notification_outbox.sql
var outboxMigration string
var ErrBlocked=errors.New("relationship unavailable")
var ErrState=errors.New("invalid relationship transition")
type State struct {
 Following bool `json:"following"`
 FollowedBy bool `json:"followed_by"`
 Friendship string `json:"friendship"`
 Blocking bool `json:"blocking"`
}
type Counts struct{
 Followers int64 `json:"followers"`
 Following int64 `json:"following"`
 Friends int64 `json:"friends"`
}
type Store interface{
 Ping(context.Context)error
 Change(context.Context,string,string,string)error
 State(context.Context,string,string)(State,error)
 List(context.Context,string,string,string,int)([]string,error)
 Counts(context.Context,string)(Counts,error)
}
type Postgres struct{DB *sql.DB;Notify bool}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716441)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS social_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,sqlText:=range []string{migration,outboxMigration}{
  version:=i+1;var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM social_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{if _,err=tx.ExecContext(ctx,sqlText);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO social_schema_versions VALUES($1)",version);err!=nil{return err}}
 }
 return tx.Commit()
}
type pair struct{lf,hf,lb,hb,friends bool; requester sql.NullString}
func ordered(a,b string)(string,string,bool){if a<b{return a,b,true};return b,a,false}
func(p pair) state(actor string,low bool)State{
 s:=State{Friendship:"none"}
 if low{s.Following=p.lf;s.FollowedBy=p.hf;s.Blocking=p.lb}else{s.Following=p.hf;s.FollowedBy=p.lf;s.Blocking=p.hb}
 if p.friends{s.Friendship="friends"}else if p.requester.Valid{if p.requester.String==actor{s.Friendship="outgoing"}else{s.Friendship="incoming"}}
 return s
}
func(p *pair) change(actor,op string,low bool)error{
 follow,block:=&p.lf,&p.lb
 if !low{follow,block=&p.hf,&p.hb}
 switch op{
 case "block":
  *block=true;p.lf=false;p.hf=false;p.friends=false;p.requester=sql.NullString{};return nil
 case "unblock":*block=false;return nil
 case "unfollow":*follow=false;return nil
 case "friend-remove":
  if p.friends||p.requester.Valid{p.friends=false;p.requester=sql.NullString{}}
  return nil
 }
 if p.lb||p.hb{return ErrBlocked}
 switch op{
 case "follow":*follow=true
 case "friend-request":
  if p.friends{return nil}
  if p.requester.Valid&&p.requester.String!=actor{return ErrState}
  p.requester=sql.NullString{String:actor,Valid:true}
 case "friend-accept":
  if p.friends{return nil}
  if !p.requester.Valid||p.requester.String==actor{return ErrState}
  p.friends=true;p.requester=sql.NullString{}
 case "friend-decline":
  if !p.requester.Valid||p.requester.String==actor{return ErrState}
  p.requester=sql.NullString{}
 default:return ErrState
 }
 return nil
}
func(p Postgres) Change(ctx context.Context,actor,target,op string)error{
 if actor==target{return ErrState}
 low,high,isLow:=ordered(actor,target)
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 // A transaction advisory lock serializes both directions of each pair,
 // including the case where a row has not yet been created.
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,28716441))",low+high);err!=nil{return err}
 var v pair
 err=tx.QueryRowContext(ctx,"SELECT low_follows,high_follows,low_blocks,high_blocks,friends,requester FROM relationship_pairs WHERE low_id=$1 AND high_id=$2",low,high).Scan(&v.lf,&v.hf,&v.lb,&v.hb,&v.friends,&v.requester)
 if err!=nil&&!errors.Is(err,sql.ErrNoRows){return err}
 before:=v.state(actor,isLow)
 if err=v.change(actor,op,isLow);err!=nil{return err}
 after:=v.state(actor,isLow)
 if !v.lf&&!v.hf&&!v.lb&&!v.hb&&!v.friends&&!v.requester.Valid{
  _,err=tx.ExecContext(ctx,"DELETE FROM relationship_pairs WHERE low_id=$1 AND high_id=$2",low,high)
 }else{
  _,err=tx.ExecContext(ctx,"INSERT INTO relationship_pairs(low_id,high_id,low_follows,high_follows,low_blocks,high_blocks,friends,requester) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(low_id,high_id) DO UPDATE SET low_follows=EXCLUDED.low_follows,high_follows=EXCLUDED.high_follows,low_blocks=EXCLUDED.low_blocks,high_blocks=EXCLUDED.high_blocks,friends=EXCLUDED.friends,requester=EXCLUDED.requester",low,high,v.lf,v.hf,v.lb,v.hb,v.friends,v.requester)
 }
 if err!=nil{return err}
 if p.Notify{
  kind:=""
  switch op{
  case "follow":if !before.Following&&after.Following{kind="follow"}
  case "friend-request":if before.Friendship=="none"&&after.Friendship=="outgoing"{kind="friend_request"}
  case "friend-accept":if before.Friendship=="incoming"&&after.Friendship=="friends"{kind="friend_accept"}
  }
  if kind!=""{if err=notificationkit.Enqueue(ctx,tx,"social",kind,actor,target,actor);err!=nil{return err}}
 }
 return tx.Commit()
}
func(p Postgres) State(ctx context.Context,actor,target string)(State,error){
 low,high,isLow:=ordered(actor,target);var v pair
 err:=p.DB.QueryRowContext(ctx,"SELECT low_follows,high_follows,low_blocks,high_blocks,friends,requester FROM relationship_pairs WHERE low_id=$1 AND high_id=$2",low,high).Scan(&v.lf,&v.hf,&v.lb,&v.hb,&v.friends,&v.requester)
 if err!=nil&&!errors.Is(err,sql.ErrNoRows){return State{},err};return v.state(actor,isLow),nil
}
const ownPairs=" FROM relationship_pairs WHERE low_id=$1 OR high_id=$1"
const oriented="SELECT CASE WHEN low_id=$1 THEN high_id ELSE low_id END AS peer, CASE WHEN low_id=$1 THEN low_follows ELSE high_follows END AS following, CASE WHEN low_id=$1 THEN high_follows ELSE low_follows END AS follower, CASE WHEN low_id=$1 THEN low_blocks ELSE high_blocks END AS blocking, friends, requester"+ownPairs
func(p Postgres) List(ctx context.Context,actor,kind,after string,limit int)([]string,error){
 predicates:=map[string]string{"followers":"follower","following":"following","friends":"friends","incoming":"requester IS NOT NULL AND requester<>$1","outgoing":"requester=$1","blocks":"blocking"}
 predicate,ok:=predicates[kind];if !ok||limit<1||limit>51{return nil,ErrState}
 rows,err:=p.DB.QueryContext(ctx,"SELECT peer FROM ("+oriented+") q WHERE ("+predicate+") AND peer>$2 ORDER BY peer LIMIT $3",actor,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 result:=make([]string,0,limit)
 for rows.Next(){var id string;if err=rows.Scan(&id);err!=nil{return nil,err};result=append(result,id)}
 return result,rows.Err()
}
func(p Postgres) Counts(ctx context.Context,actor string)(v Counts,err error){
 err=p.DB.QueryRowContext(ctx,"SELECT count(*) FILTER(WHERE follower),count(*) FILTER(WHERE following),count(*) FILTER(WHERE friends) FROM ("+oriented+") q",actor).Scan(&v.Followers,&v.Following,&v.Friends)
 return
}
