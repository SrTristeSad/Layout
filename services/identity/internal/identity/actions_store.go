package identity

import (
 "context"
 "database/sql"
 "errors"
 "time"
)

type ActionStore interface {
 IssueAction(context.Context,string,string,[]byte,time.Time) error
 ConsumeAction(context.Context,string,[]byte,Credential) error
}

// IssueAction replaces the previous token for this account/purpose. Password
// recovery is available only for previously verified addresses.
func (p Postgres) IssueAction(ctx context.Context,email,purpose string,hash []byte,expires time.Time)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var id string
 err=tx.QueryRowContext(ctx,"SELECT id FROM accounts WHERE email=$1 AND NOT suspended AND NOT identity_penalized(id) AND (($2='reset' AND email_verified_at IS NOT NULL) OR ($2='verify' AND email_verified_at IS NULL)) FOR UPDATE",email,purpose).Scan(&id)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 _,err=tx.ExecContext(ctx,"INSERT INTO account_actions(token_hash,account_id,purpose,expires_at) VALUES($1,$2,$3,$4) ON CONFLICT(account_id,purpose) DO UPDATE SET token_hash=EXCLUDED.token_hash,expires_at=EXCLUDED.expires_at",hash,id,purpose,expires)
 if err!=nil{return err};return tx.Commit()
}

// ConsumeAction serializes token consumption and session creation on the account
// row. Reset rotates credential_version and revokes all existing sessions.
func (p Postgres) ConsumeAction(ctx context.Context,purpose string,hash []byte,c Credential)error{
 if purpose!="verify"&&purpose!="reset"{return ErrMissing}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var id,locked string
 err=tx.QueryRowContext(ctx,"SELECT account_id FROM account_actions WHERE token_hash=$1 AND purpose=$2 AND expires_at>clock_timestamp()",hash,purpose).Scan(&id)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 err=tx.QueryRowContext(ctx,"SELECT id FROM accounts WHERE id=$1 AND NOT suspended AND NOT identity_penalized(id) FOR UPDATE",id).Scan(&locked)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 res,err:=tx.ExecContext(ctx,"DELETE FROM account_actions WHERE token_hash=$1 AND purpose=$2 AND account_id=$3 AND expires_at>clock_timestamp()",hash,purpose,id)
 if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err};if n!=1{return ErrMissing}
 if purpose=="verify"{
  _,err=tx.ExecContext(ctx,"UPDATE accounts SET email_verified_at=COALESCE(email_verified_at,clock_timestamp()) WHERE id=$1",id)
 }else{
  _,err=tx.ExecContext(ctx,"UPDATE accounts SET password_salt=$1,password_hash=$2,password_iterations=$3,credential_version=credential_version+1,mfa_pending=NULL,mfa_pending_until=NULL,mfa_pending_version=NULL WHERE id=$4",c.Salt,c.Hash,c.Iterations,id)
  if err==nil{_,err=tx.ExecContext(ctx,"DELETE FROM sessions WHERE account_id=$1",id)}
 }
 if err!=nil{return err}
 return tx.Commit()
}
