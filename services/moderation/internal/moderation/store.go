package moderation

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"
 "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
//go:embed migrations/001_cases.sql
var migration string

//go:embed migrations/002_enforcement.sql
var enforcementMigration string

//go:embed migrations/003_account_enforcement.sql
var accountMigration string

//go:embed migrations/004_evidence.sql
var evidenceMigration string
var ErrMissing=errors.New("case not found")
var ErrForbidden=errors.New("case action forbidden")
var ErrState=errors.New("invalid case state")
type Case struct{
 ID string `json:"id"`
 Reporter string `json:"reporter_id"`
 TargetType string `json:"target_type"`
 Target string `json:"target_id"`
 Subject string `json:"subject_id"`
 Category string `json:"category"`
 Description string `json:"description"`
 Status string `json:"status"`
 Assignee string `json:"assignee_id,omitempty"`
 DecisionNote string `json:"decision_note,omitempty"`
 AppealStatus string `json:"appeal_status"`
 AppealText string `json:"appeal_text,omitempty"`
 AppealReviewer string `json:"appeal_reviewer,omitempty"`
 Created time.Time `json:"created_at"`
 Updated time.Time `json:"updated_at"`
}
type AuditEntry struct{
 Seq int64 `json:"seq"`
 Actor string `json:"actor_id"`
 Action string `json:"action"`
 Note string `json:"note,omitempty"`
 Created time.Time `json:"created_at"`
}
type Store interface{
 Ping(context.Context)error
 Create(context.Context,Case)(Case,error)
 List(context.Context,string,string,string,int)([]Case,error)
 Get(context.Context,string)(Case,error)
 Change(context.Context,string,string,string,string)(Case,error)
 Audit(context.Context,string,int64,int)([]AuditEntry,error)
}
type Postgres struct{DB *sql.DB;Notify bool}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716511)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS moderation_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,sqlText:=range []string{migration,enforcementMigration,accountMigration,evidenceMigration}{
  version:=i+1;var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM moderation_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{if _,err=tx.ExecContext(ctx,sqlText);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO moderation_schema_versions VALUES($1)",version);err!=nil{return err}}
 }
 return tx.Commit()
}
const cols="id,reporter_id,target_type,target_id,subject_id,category,description,status,assignee_id,decision_note,appeal_status,appeal_text,appeal_reviewer,created_at,updated_at"
type scanner interface{Scan(...any)error}
func scan(s scanner)(v Case,err error){
 err=s.Scan(&v.ID,&v.Reporter,&v.TargetType,&v.Target,&v.Subject,&v.Category,&v.Description,&v.Status,&v.Assignee,&v.DecisionNote,&v.AppealStatus,&v.AppealText,&v.AppealReviewer,&v.Created,&v.Updated)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func audit(ctx context.Context,tx *sql.Tx,id,actor,action,note string)error{
 _,err:=tx.ExecContext(ctx,"INSERT INTO moderation_audit(case_id,actor_id,action,note) VALUES($1,$2,$3,$4)",id,actor,action,note);return err
}
func(p Postgres) Create(ctx context.Context,v Case)(Case,error){return p.CreateWithEvidence(ctx,v,nil)}
func(p Postgres) CreateWithEvidence(ctx context.Context,v Case,e *Snapshot)(Case,error){
 if e!=nil&&(v.TargetType!="post"||e.ID!=v.Target||e.Author!=v.Subject||!e.Valid()){return Case{},ErrState}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Case{},err};defer tx.Rollback()
 out,err:=scan(tx.QueryRowContext(ctx,"INSERT INTO moderation_cases(id,reporter_id,target_type,target_id,subject_id,category,description) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING "+cols,v.ID,v.Reporter,v.TargetType,v.Target,v.Subject,v.Category,v.Description))
 if err!=nil{var pe *pq.Error;if errors.As(err,&pe)&&pe.Code=="23505"{return Case{},ErrState};return Case{},err}
 if e!=nil{if _,err=tx.ExecContext(ctx,"INSERT INTO case_evidence(case_id,body,post_updated_at) VALUES($1,$2,$3)",v.ID,e.Body,e.Updated);err!=nil{return Case{},err}}
 if err=audit(ctx,tx,v.ID,v.Reporter,"report","");err!=nil{return Case{},err}
 return out,tx.Commit()
}
func(p Postgres) Get(ctx context.Context,id string)(Case,error){
 return scan(p.DB.QueryRowContext(ctx,"SELECT "+cols+" FROM moderation_cases WHERE id=$1",id))
}
// Fixed filters, never interpolate user input into SQL.
func(p Postgres) List(ctx context.Context,actor,filter,after string,limit int)([]Case,error){
 if limit<1||limit>51{return nil,ErrState}
 rows,err:=p.DB.QueryContext(ctx,`SELECT `+cols+` FROM moderation_cases WHERE id>$3 AND (
 ($2='reports' AND reporter_id=$1) OR
 ($2='warnings' AND subject_id=$1 AND status='warned') OR
 ($2='open' AND status='open' AND reporter_id<>$1 AND subject_id<>$1) OR
 ($2='assigned' AND status='assigned' AND assignee_id=$1) OR
 ($2='appeals' AND appeal_status='pending' AND reporter_id<>$1 AND subject_id<>$1 AND assignee_id<>$1)
 ) ORDER BY id LIMIT $4`,actor,filter,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Case{};for rows.Next(){v,e:=scan(rows);if e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
// All transitions use a row lock. A warning is a case decision, not a
// suspension or an automatic content removal.
func(p Postgres) Change(ctx context.Context,id,actor,action,note string)(Case,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Case{},err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+" FROM moderation_cases WHERE id=$1 FOR UPDATE",id));if err!=nil{return Case{},err}
 if action=="appeal"{
  if actor!=v.Subject||v.Status!="warned"{return Case{},ErrMissing}
  if v.AppealStatus!="none"{return Case{},ErrState}
  v.AppealStatus="pending";v.AppealText=note
 }else{
  if actor==v.Reporter||actor==v.Subject{return Case{},ErrForbidden}
  switch action{
  case "claim":if v.Status!="open"{return Case{},ErrState};v.Status="assigned";v.Assignee=actor
  case "release":if v.Status!="assigned"||v.Assignee!=actor{return Case{},ErrForbidden};v.Status="open";v.Assignee=""
  case "dismiss","warn":
   if v.Status!="assigned"||v.Assignee!=actor{return Case{},ErrForbidden}
   v.Status="dismissed";if action=="warn"{v.Status="warned"};v.DecisionNote=note
  case "accept_appeal","reject_appeal":
   if v.Assignee==actor{return Case{},ErrForbidden};if v.AppealStatus!="pending"{return Case{},ErrState}
   v.AppealStatus="rejected";if action=="accept_appeal"{v.AppealStatus="accepted"};v.AppealReviewer=actor
  default:return Case{},ErrState
  }
 }
 out,err:=scan(tx.QueryRowContext(ctx,"UPDATE moderation_cases SET status=$2,assignee_id=$3,decision_note=$4,appeal_status=$5,appeal_text=$6,appeal_reviewer=$7,updated_at=clock_timestamp() WHERE id=$1 RETURNING "+cols,id,v.Status,v.Assignee,v.DecisionNote,v.AppealStatus,v.AppealText,v.AppealReviewer))
 if err!=nil{return Case{},err}
 if action=="accept_appeal"{
  if _,err=tx.ExecContext(ctx,"UPDATE case_enforcement SET active=false,version=version+1,actor_id=$2,outcome='pending',next_attempt=clock_timestamp(),updated_at=clock_timestamp() WHERE case_id=$1 AND active",id,actor);err!=nil{return Case{},err}
 }
 if p.Notify{
  send:=func(kind,recipient string)error{return notificationkit.Enqueue(ctx,tx,"moderation",kind,notificationkit.SystemActor,recipient,id)}
  switch action{
  case "warn":if err=send("moderation_warning",v.Subject);err!=nil{return Case{},err};if err=send("moderation_report_resolved",v.Reporter);err!=nil{return Case{},err}
  case "dismiss":if err=send("moderation_report_resolved",v.Reporter);err!=nil{return Case{},err}
  case "accept_appeal":if err=send("moderation_appeal_accepted",v.Subject);err!=nil{return Case{},err}
  case "reject_appeal":if err=send("moderation_appeal_rejected",v.Subject);err!=nil{return Case{},err}
  }
 }
 if err=audit(ctx,tx,id,actor,action,note);err!=nil{return Case{},err}
 return out,tx.Commit()
}
func(p Postgres) Audit(ctx context.Context,id string,before int64,limit int)([]AuditEntry,error){
 if before<0||limit<1||limit>51{return nil,ErrState}
 rows,err:=p.DB.QueryContext(ctx,"SELECT seq,actor_id,action,note,created_at FROM moderation_audit WHERE case_id=$1 AND ($2::bigint=0 OR seq<$2) ORDER BY seq DESC LIMIT $3",id,before,limit);if err!=nil{return nil,err};defer rows.Close()
 out:=[]AuditEntry{};for rows.Next(){var v AuditEntry;if err=rows.Scan(&v.Seq,&v.Actor,&v.Action,&v.Note,&v.Created);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
