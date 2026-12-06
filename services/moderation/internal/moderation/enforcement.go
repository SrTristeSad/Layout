package moderation

import (
 "context"
 "database/sql"
 "errors"
 "log"
 "time"
)
type Enforcement struct{
 CaseID string `json:"case_id"`
 Version int64 `json:"version"`
 Active bool `json:"active"`
 AppliedVersion int64 `json:"applied_version"`
 Outcome string `json:"outcome"`
 Updated time.Time `json:"updated_at"`
}
const enforcementCols="case_id,version,active,applied_version,outcome,updated_at"
func scanEnforcement(s scanner)(v Enforcement,err error){
 err=s.Scan(&v.CaseID,&v.Version,&v.Active,&v.AppliedVersion,&v.Outcome,&v.Updated)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func(p Postgres) Enforcement(ctx context.Context,id string)(Enforcement,error){
 return scanEnforcement(p.DB.QueryRowContext(ctx,"SELECT "+enforcementCols+" FROM post_enforcement WHERE case_id=$1",id))
}
// Hide requires a warning decision by the assigned moderator. A manual
// restore requires a platform administrator, not the original reviewer.
// Appeals can also release the hold atomically with the case decision.
func(p Postgres) SetEnforcement(ctx context.Context,id,actor,note string,active,admin bool)(Enforcement,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Enforcement{},err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+" FROM moderation_cases WHERE id=$1 FOR UPDATE",id));if err!=nil{return Enforcement{},err}
 if v.Reporter==actor||v.Subject==actor{return Enforcement{},ErrForbidden}
 if v.TargetType!="post"||v.Status!="warned"{return Enforcement{},ErrState}
 if active{
  if v.Assignee!=actor{return Enforcement{},ErrForbidden}
  if v.AppealStatus=="accepted"{return Enforcement{},ErrState}
 }else if !admin||v.Assignee==actor{return Enforcement{},ErrForbidden}
 previous,err:=scanEnforcement(tx.QueryRowContext(ctx,"SELECT "+enforcementCols+" FROM post_enforcement WHERE case_id=$1 FOR UPDATE",id))
 if err!=nil&&!errors.Is(err,ErrMissing){return Enforcement{},err}
 if errors.Is(err,ErrMissing)&&!active{return Enforcement{},ErrMissing}
 if err==nil&&previous.Active==active{return previous,tx.Commit()}
 // A manually restored hold cannot be reimposed on the same case.
 if err==nil&&active&&!previous.Active{return Enforcement{},ErrState}
 out,err:=scanEnforcement(tx.QueryRowContext(ctx,`INSERT INTO post_enforcement(case_id,version,active,actor_id)
 VALUES($1,1,$2,$3) ON CONFLICT(case_id) DO UPDATE SET version=post_enforcement.version+1,
 active=EXCLUDED.active,actor_id=EXCLUDED.actor_id,outcome='pending',next_attempt=clock_timestamp(),updated_at=clock_timestamp()
 RETURNING `+enforcementCols,id,active,actor))
 if err!=nil{return Enforcement{},err}
 action:="hide_post";if !active{action="restore_post"}
 if err=audit(ctx,tx,id,actor,action,note);err!=nil{return Enforcement{},err}
 return out,tx.Commit()
}
func(p Postgres) Requeue(ctx context.Context,id,actor,note string)(Case,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Case{},err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+" FROM moderation_cases WHERE id=$1 FOR UPDATE",id));if err!=nil{return Case{},err}
 if actor==v.Reporter||actor==v.Subject{return Case{},ErrForbidden}
 if v.Status!="assigned"{return Case{},ErrState}
 out,err:=scan(tx.QueryRowContext(ctx,"UPDATE moderation_cases SET status='open',assignee_id='',updated_at=clock_timestamp() WHERE id=$1 RETURNING "+cols,id));if err!=nil{return Case{},err}
 if err=audit(ctx,tx,id,actor,"requeue",note);err!=nil{return Case{},err}
 return out,tx.Commit()
}
type Command struct{
 CaseID string `json:"case_id"`
 Subject string `json:"subject_id"`
 Actor string `json:"actor_id"`
 Version int64 `json:"version"`
 Active bool `json:"active"`
 PostID string `json:"-"`
}
type Enforcer interface{Apply(context.Context,Command)(string,error)}
func(p Postgres) claim(ctx context.Context)([]Command,error){
 rows,err:=p.DB.QueryContext(ctx,`WITH due AS (
 SELECT case_id FROM post_enforcement WHERE outcome='pending' AND next_attempt<=clock_timestamp()
 ORDER BY next_attempt,case_id LIMIT 8 FOR UPDATE SKIP LOCKED
 ), leased AS (
 UPDATE post_enforcement e SET next_attempt=clock_timestamp()+interval '90 seconds'
 FROM due WHERE e.case_id=due.case_id RETURNING e.case_id,e.version,e.active,e.actor_id
 ) SELECT l.case_id,l.version,l.active,l.actor_id,c.target_id,c.subject_id
 FROM leased l JOIN moderation_cases c ON c.id=l.case_id`)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Command{};for rows.Next(){var v Command;if err=rows.Scan(&v.CaseID,&v.Version,&v.Active,&v.Actor,&v.PostID,&v.Subject);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
func(p Postgres) Deliver(ctx context.Context,client Enforcer)error{
 check,cancel:=context.WithTimeout(ctx,3*time.Second);batch,err:=p.claim(check);cancel();if err!=nil{return err}
 for _,cmd:=range batch{
  call,stop:=context.WithTimeout(ctx,4*time.Second);result,err:=client.Apply(call,cmd);stop()
  if err!=nil{if ctx.Err()!=nil{return ctx.Err()};log.Print("post enforcement delivery deferred");continue}
  if result!="applied"&&result!="target_missing"&&result!="conflict"{continue}
  ack,stop:=context.WithTimeout(ctx,3*time.Second)
  _,err=p.DB.ExecContext(ack,"UPDATE post_enforcement SET outcome=$3,applied_version=CASE WHEN $3='applied' THEN $2 ELSE applied_version END,updated_at=clock_timestamp() WHERE case_id=$1 AND version=$2",cmd.CaseID,cmd.Version,result);stop();if err!=nil{return err}
 }
 return nil
}
func(p Postgres) RunEnforcement(ctx context.Context,client Enforcer){
 ticker:=time.NewTicker(2*time.Second);defer ticker.Stop()
 for{
  if ctx.Err()!=nil{return}
  if err:=p.Deliver(ctx,client);err!=nil&&ctx.Err()==nil{log.Print("post enforcement queue unavailable")}
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
