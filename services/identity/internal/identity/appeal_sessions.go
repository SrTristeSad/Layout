package identity

import (
 "context"
 "database/sql"
 "errors"
 "time"
)
const appealTTL=15*time.Minute
type AppealStore interface{
 AppealCredential(context.Context,string)(Credential,error)
 CreateAppealSession(context.Context,[]byte,string,int64,time.Time,*MFA,string)error
 AppealSubject(context.Context,[]byte)(string,error)
 RevokeAppeal(context.Context,[]byte)error
}
// These credentials never enter the ordinary session creation path.
func(p Postgres) AppealCredential(ctx context.Context,email string)(c Credential,err error){
 err=p.DB.QueryRowContext(ctx,"SELECT id,email,email_verified_at IS NOT NULL,mfa_secret IS NOT NULL,password_salt,password_hash,password_iterations,credential_version FROM accounts WHERE email=$1 AND (suspended OR identity_penalized(id))",email).Scan(&c.ID,&c.Email,&c.EmailVerified,&c.MFAEnabled,&c.Salt,&c.Hash,&c.Iterations,&c.Version)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func(p Postgres) CreateAppealSession(ctx context.Context,hash []byte,id string,version int64,expires time.Time,m *MFA,code string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var current int64;var blocked bool;var blob []byte;var last int64
 err=tx.QueryRowContext(ctx,"SELECT credential_version,mfa_secret,mfa_last_step FROM accounts WHERE id=$1 FOR UPDATE",id).Scan(&current,&blob,&last)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 // Check effective state in a new statement after obtaining the account lock.
 if err=tx.QueryRowContext(ctx,"SELECT suspended OR identity_penalized(id) FROM accounts WHERE id=$1",id).Scan(&blocked);err!=nil{return err}
 if !blocked||current!=version{return ErrMissing}
 if len(blob)>0{if err=verifyFactor(ctx,tx,id,m,code,blob,last);err!=nil{return err}}
 // One restricted session per account; a fresh login invalidates the old one.
 if _,err=tx.ExecContext(ctx,"DELETE FROM appeal_sessions WHERE account_id=$1",id);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO appeal_sessions(token_hash,account_id,credential_version,expires_at) VALUES($1,$2,$3,$4)",hash,id,version,expires);err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) AppealSubject(ctx context.Context,hash []byte)(id string,err error){
 err=p.DB.QueryRowContext(ctx,"SELECT a.id FROM appeal_sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() AND s.credential_version=a.credential_version AND (a.suspended OR identity_penalized(a.id))",hash).Scan(&id)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func(p Postgres) RevokeAppeal(ctx context.Context,hash []byte)error{
 _,err:=p.DB.ExecContext(ctx,"DELETE FROM appeal_sessions WHERE token_hash=$1",hash);return err
}
