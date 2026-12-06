package identity

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "errors"
 "time"
)

var ErrMFARequired=errors.New("mfa required")
var ErrMFACode=errors.New("invalid mfa code")
var ErrMFAState=errors.New("invalid mfa state")
var ErrMFAUnavailable=errors.New("mfa unavailable")

type MFAStore interface {
 CreateMFASession(context.Context,[]byte,string,int64,time.Time,*MFA,string)error
 SetupMFA(context.Context,[]byte,string,int64,[]byte)error
 ConfirmMFA(context.Context,[]byte,string,int64,*MFA,string,[][]byte)error
 DisableMFA(context.Context,[]byte,string,int64,*MFA,string)error
}

// Locking the account serializes enrollment, password reset and login.
// Session validity is checked again after obtaining the lock.
func lockMFA(ctx context.Context,tx *sql.Tx,id string,version int64,session []byte)error{
 var current int64
 err:=tx.QueryRowContext(ctx,"SELECT credential_version FROM accounts WHERE id=$1 AND NOT suspended AND NOT identity_penalized(id) FOR UPDATE",id).Scan(&current)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 if current!=version{return ErrMissing}
 if session!=nil{
  var valid bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM sessions WHERE account_id=$1 AND token_hash=$2 AND expires_at>clock_timestamp())",id,session).Scan(&valid);err!=nil{return err}
  if !valid{return ErrMissing}
 }
 return nil
}
func verifyFactor(ctx context.Context,tx *sql.Tx,id string,m *MFA,code string,blob []byte,last int64)error{
 if len(blob)==0{return ErrMFAState}
 if m==nil{return ErrMFAUnavailable}
 if code==""{return ErrMFARequired}
 secret,err:=m.open(id,blob);if err!=nil{return ErrMFAUnavailable}
 if step,ok:=matchTOTP(secret,code,time.Now(),last);ok{
  _,err=tx.ExecContext(ctx,"UPDATE accounts SET mfa_last_step=$2 WHERE id=$1",id,step);return err
 }
 raw,err:=hex.DecodeString(code)
 if err!=nil||len(raw)!=16||hex.EncodeToString(raw)!=code{return ErrMFACode}
 digest:=sha256.Sum256(raw)
 result,err:=tx.ExecContext(ctx,"DELETE FROM mfa_recovery_codes WHERE account_id=$1 AND code_hash=$2",id,digest[:])
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n!=1{return ErrMFACode}
 return nil
}
func(p Postgres) CreateMFASession(ctx context.Context,hash []byte,id string,version int64,expires time.Time,m *MFA,code string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if err=lockMFA(ctx,tx,id,version,nil);err!=nil{return err}
 var blob []byte;var last int64
 if err=tx.QueryRowContext(ctx,"SELECT mfa_secret,mfa_last_step FROM accounts WHERE id=$1",id).Scan(&blob,&last);err!=nil{return err}
 if len(blob)>0{if err=verifyFactor(ctx,tx,id,m,code,blob,last);err!=nil{return err}}
 if _,err=tx.ExecContext(ctx,"INSERT INTO sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)",hash,id,expires);err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) SetupMFA(ctx context.Context,session []byte,id string,version int64,blob []byte)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if err=lockMFA(ctx,tx,id,version,session);err!=nil{return err}
 result,err:=tx.ExecContext(ctx,"UPDATE accounts SET mfa_pending=$2,mfa_pending_until=clock_timestamp()+interval '10 minutes',mfa_pending_version=$3 WHERE id=$1 AND mfa_secret IS NULL AND email_verified_at IS NOT NULL",id,blob,version)
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n!=1{return ErrMFAState};return tx.Commit()
}
func(p Postgres) ConfirmMFA(ctx context.Context,session []byte,id string,version int64,m *MFA,code string,hashes [][]byte)error{
 if m==nil{return ErrMFAUnavailable}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if err=lockMFA(ctx,tx,id,version,session);err!=nil{return err}
 var blob []byte
 err=tx.QueryRowContext(ctx,"SELECT mfa_pending FROM accounts WHERE id=$1 AND mfa_secret IS NULL AND mfa_pending_until>clock_timestamp() AND mfa_pending_version=$2",id,version).Scan(&blob)
 if errors.Is(err,sql.ErrNoRows){return ErrMFAState};if err!=nil{return err}
 secret,err:=m.open(id,blob);if err!=nil{return ErrMFAUnavailable}
 step,ok:=matchTOTP(secret,code,time.Now(),-1);if !ok{return ErrMFACode}
 if _,err=tx.ExecContext(ctx,"UPDATE accounts SET mfa_secret=mfa_pending,mfa_last_step=$2,mfa_pending=NULL,mfa_pending_until=NULL,mfa_pending_version=NULL,credential_version=credential_version+1 WHERE id=$1",id,step);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM mfa_recovery_codes WHERE account_id=$1",id);err!=nil{return err}
 for _,digest:=range hashes{if _,err=tx.ExecContext(ctx,"INSERT INTO mfa_recovery_codes(account_id,code_hash) VALUES($1,$2)",id,digest);err!=nil{return err}}
 if _,err=tx.ExecContext(ctx,"DELETE FROM sessions WHERE account_id=$1",id);err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) DisableMFA(ctx context.Context,session []byte,id string,version int64,m *MFA,code string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if err=lockMFA(ctx,tx,id,version,session);err!=nil{return err}
 var blob []byte;var last int64
 if err=tx.QueryRowContext(ctx,"SELECT mfa_secret,mfa_last_step FROM accounts WHERE id=$1",id).Scan(&blob,&last);err!=nil{return err}
 if err=verifyFactor(ctx,tx,id,m,code,blob,last);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"UPDATE accounts SET mfa_secret=NULL,mfa_last_step=-1,mfa_pending=NULL,mfa_pending_until=NULL,mfa_pending_version=NULL,credential_version=credential_version+1 WHERE id=$1",id);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM mfa_recovery_codes WHERE account_id=$1",id);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM sessions WHERE account_id=$1",id);err!=nil{return err}
 return tx.Commit()
}
