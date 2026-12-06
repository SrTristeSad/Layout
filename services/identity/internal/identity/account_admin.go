package identity

import (
 "context"
 "database/sql"
 "errors"
 "time"
)
type AdminAccount struct{
 ID string `json:"id"`
 Email string `json:"email"`
 Verified bool `json:"email_verified"`
 Suspended bool `json:"suspended"`
 AdministrativeSuspension bool `json:"administrative_suspension"`
 Staff bool `json:"staff"`
 CreatedAt time.Time `json:"created_at"`
}
type StatusEntry struct{
 Seq int64 `json:"seq"`
 Actor string `json:"actor_id"`
 Target string `json:"target_id"`
 Suspended bool `json:"suspended"`
 Reason string `json:"reason"`
 CreatedAt time.Time `json:"created_at"`
}
type AccountAdminStore interface{
 AdminAccounts(context.Context,[]byte,string,int)([]AdminAccount,error)
 AdminSetStatus(context.Context,[]byte,string,bool,string)error
 AdminStatusAudit(context.Context,[]byte,int64,int)([]StatusEntry,error)
}
func adminActor(ctx context.Context,tx *sql.Tx,hash []byte)(string,error){
 var actor string;var allowed bool
 err:=tx.QueryRowContext(ctx,`SELECT a.id,a.email_verified_at IS NOT NULL AND EXISTS(
 SELECT 1 FROM account_roles ar JOIN role_permissions rp ON rp.role_name=ar.role_name
 WHERE ar.account_id=a.id AND rp.permission_name='identity.accounts.manage')
 FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=$1
 AND s.expires_at>clock_timestamp() AND NOT a.suspended AND NOT identity_penalized(a.id)`,hash).Scan(&actor,&allowed)
 if errors.Is(err,sql.ErrNoRows){return "",ErrMissing};if err!=nil{return "",err}
 if !allowed{return "",ErrForbidden};return actor,nil
}
func(p Postgres) AdminAccounts(ctx context.Context,hash []byte,after string,limit int)([]AdminAccount,error){
 if limit<1||limit>51{return nil,ErrForbidden}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return nil,err};defer tx.Rollback()
 if _,err=adminActor(ctx,tx,hash);err!=nil{return nil,err}
 rows,err:=tx.QueryContext(ctx,`SELECT a.id,a.email,a.email_verified_at IS NOT NULL,(a.suspended OR identity_penalized(a.id)),a.suspended,
 EXISTS(SELECT 1 FROM account_roles ar WHERE ar.account_id=a.id),a.created_at
 FROM accounts a WHERE a.id COLLATE "C">$1 ORDER BY a.id COLLATE "C" LIMIT $2`,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]AdminAccount{};for rows.Next(){var v AdminAccount;if err=rows.Scan(&v.ID,&v.Email,&v.Verified,&v.Suspended,&v.AdministrativeSuspension,&v.Staff,&v.CreatedAt);err!=nil{rows.Close();return nil,err};out=append(out,v)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err};return out,tx.Commit()
}
func(p Postgres) AdminSetStatus(ctx context.Context,hash []byte,target string,suspended bool,reason string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 // Shared with role changes and bootstrap: a target cannot acquire staff
 // authority while being suspended, or lose authority during this check.
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716422)");err!=nil{return err}
 actor,err:=adminActor(ctx,tx,hash);if err!=nil{return err}
 if actor==target{return ErrForbidden}
 var current,staff bool
 err=tx.QueryRowContext(ctx,"SELECT suspended,EXISTS(SELECT 1 FROM account_roles WHERE account_id=$1) FROM accounts WHERE id=$1 FOR UPDATE",target).Scan(&current,&staff)
 if errors.Is(err,sql.ErrNoRows){return ErrConflict};if err!=nil{return err}
 // No staff-to-staff suspension; explicitly revoke staff roles first.
 if staff{return ErrForbidden}
 if current==suspended{return tx.Commit()}
 if _,err=tx.ExecContext(ctx,"UPDATE accounts SET suspended=$2,credential_version=credential_version+1,mfa_pending=NULL,mfa_pending_until=NULL,mfa_pending_version=NULL WHERE id=$1",target,suspended);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM sessions WHERE account_id=$1",target);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM account_actions WHERE account_id=$1",target);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO account_status_audit(actor_id,target_id,suspended,reason) VALUES($1,$2,$3,$4)",actor,target,suspended,reason);err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) AdminStatusAudit(ctx context.Context,hash []byte,before int64,limit int)([]StatusEntry,error){
 if limit<1||limit>51||before<0{return nil,ErrForbidden}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return nil,err};defer tx.Rollback()
 if _,err=adminActor(ctx,tx,hash);err!=nil{return nil,err}
 rows,err:=tx.QueryContext(ctx,"SELECT seq,actor_id,target_id,suspended,reason,created_at FROM account_status_audit WHERE ($1::bigint=0 OR seq<$1) ORDER BY seq DESC LIMIT $2",before,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]StatusEntry{};for rows.Next(){var v StatusEntry;if err=rows.Scan(&v.Seq,&v.Actor,&v.Target,&v.Suspended,&v.Reason,&v.CreatedAt);err!=nil{rows.Close();return nil,err};out=append(out,v)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err};return out,tx.Commit()
}

type AccountStats struct{
 Total int64 `json:"total"`
 Active int64 `json:"active"`
 Suspended int64 `json:"suspended"`
 Verified int64 `json:"verified"`
 Staff int64 `json:"staff"`
}
func(p Postgres) AdminAccountStats(ctx context.Context,hash []byte)(AccountStats,error){
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return AccountStats{},err};defer tx.Rollback()
 if _,err=adminActor(ctx,tx,hash);err!=nil{return AccountStats{},err}
 var v AccountStats
 err=tx.QueryRowContext(ctx,`SELECT count(*),count(*) FILTER(WHERE NOT suspended AND NOT identity_penalized(id)),count(*) FILTER(WHERE suspended OR identity_penalized(id)),count(*) FILTER(WHERE email_verified_at IS NOT NULL),count(*) FILTER(WHERE EXISTS(SELECT 1 FROM account_roles ar WHERE ar.account_id=accounts.id)) FROM accounts`).Scan(&v.Total,&v.Active,&v.Suspended,&v.Verified,&v.Staff)
 if err!=nil{return AccountStats{},err};return v,tx.Commit()
}
