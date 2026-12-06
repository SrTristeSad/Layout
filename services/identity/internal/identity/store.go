package identity

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"

 "github.com/lib/pq"
)

//go:embed migrations/001_initial.sql
var initialMigration string

//go:embed migrations/002_account_actions.sql
var actionMigration string

//go:embed migrations/003_roles.sql
var roleMigration string

//go:embed migrations/004_mfa.sql
var mfaMigration string

//go:embed migrations/005_account_administration.sql
var administrationMigration string

//go:embed migrations/006_account_penalties.sql
var penaltyMigration string

//go:embed migrations/007_appeal_sessions.sql
var appealMigration string

var ErrMissing = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Account struct {
 ID string `json:"id"`
 Email string `json:"email"`
 EmailVerified bool `json:"email_verified"`
 MFAEnabled bool `json:"mfa_enabled"`
}
type Credential struct {
 Account
 Salt, Hash []byte
 Iterations int
 Version int64
}
type Store interface {
 Create(context.Context, Credential) error
 Credential(context.Context,string) (Credential,error)
 CreateSession(context.Context,[]byte,string,int64,time.Time) error
 Session(context.Context,[]byte) (Account,error)
 Revoke(context.Context,[]byte) error
 RevokeAll(context.Context,[]byte) error
 Ping(context.Context) error
}
type Postgres struct { DB *sql.DB }

func (p Postgres) Migrate(ctx context.Context) error {
 tx,err:=p.DB.BeginTx(ctx,nil)
 if err!=nil{return err}
 defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716421)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS identity_schema_versions (version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i, migration:=range []string{initialMigration,actionMigration,roleMigration,mfaMigration,administrationMigration,penaltyMigration,appealMigration}{
  version:=i+1
  var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM identity_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists {
   if _,err=tx.ExecContext(ctx,migration);err!=nil{return err}
   if _,err=tx.ExecContext(ctx,"INSERT INTO identity_schema_versions(version) VALUES($1)",version);err!=nil{return err}
  }
 }
 return tx.Commit()
}
func (p Postgres) Ping(ctx context.Context) error { return p.DB.PingContext(ctx) }
func (p Postgres) Create(ctx context.Context,c Credential) error {
 _,err:=p.DB.ExecContext(ctx,"INSERT INTO accounts(id,email,password_salt,password_hash,password_iterations) VALUES($1,$2,$3,$4,$5)",c.ID,c.Email,c.Salt,c.Hash,c.Iterations)
 var pe *pq.Error
 if errors.As(err,&pe) && pe.Code=="23505"{return ErrConflict}
 return err
}
func (p Postgres) Credential(ctx context.Context,email string)(c Credential,err error){
 err=p.DB.QueryRowContext(ctx,"SELECT id,email,email_verified_at IS NOT NULL,mfa_secret IS NOT NULL,password_salt,password_hash,password_iterations,credential_version FROM accounts WHERE email=$1 AND NOT suspended AND NOT identity_penalized(id)",email).Scan(&c.ID,&c.Email,&c.EmailVerified,&c.MFAEnabled,&c.Salt,&c.Hash,&c.Iterations,&c.Version)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing}
 return
}
func (p Postgres) CreateSession(ctx context.Context,hash []byte,id string,version int64,expires time.Time)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var current int64
 var enabled bool
 err=tx.QueryRowContext(ctx,"SELECT credential_version,mfa_secret IS NOT NULL FROM accounts WHERE id=$1 AND NOT suspended AND NOT identity_penalized(id) FOR UPDATE",id).Scan(&current,&enabled)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 if current!=version||enabled{return ErrMissing}
 if _,err=tx.ExecContext(ctx,"INSERT INTO sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)",hash,id,expires);err!=nil{return err}
 return tx.Commit()
}
func (p Postgres) Session(ctx context.Context,hash []byte)(a Account,err error){
 err=p.DB.QueryRowContext(ctx,"SELECT a.id,a.email,a.email_verified_at IS NOT NULL,a.mfa_secret IS NOT NULL FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=$1 AND s.expires_at>now() AND NOT a.suspended AND NOT identity_penalized(a.id)",hash).Scan(&a.ID,&a.Email,&a.EmailVerified,&a.MFAEnabled)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing}
 return
}
func (p Postgres) Revoke(ctx context.Context,hash []byte)error{
 _,err:=p.DB.ExecContext(ctx,"DELETE FROM sessions WHERE token_hash=$1",hash)
 return err
}

 // RevokeAll authenticates the supplied active session and deletes all sessions
 // for its account in one statement. No client-supplied account ID is accepted.
 func (p Postgres) RevokeAll(ctx context.Context,hash []byte)error{
  result,err:=p.DB.ExecContext(ctx,"DELETE FROM sessions WHERE account_id=(SELECT account_id FROM sessions WHERE token_hash=$1 AND expires_at>now())",hash)
  if err!=nil{return err}
  n,err:=result.RowsAffected();if err!=nil{return err}
  if n==0{return ErrMissing};return nil
 }
 func (p Postgres) PurgeExpired(ctx context.Context)(int64,error){
  result,err:=p.DB.ExecContext(ctx,"DELETE FROM sessions WHERE expires_at<=now()")
  if err!=nil{return 0,err}
  if _,err=p.DB.ExecContext(ctx,"DELETE FROM appeal_sessions WHERE expires_at<=now()");err!=nil{return 0,err}
  if _,err=p.DB.ExecContext(ctx,"DELETE FROM account_actions WHERE expires_at<=now()");err!=nil{return 0,err}
  if _,err=p.DB.ExecContext(ctx,"UPDATE accounts SET mfa_pending=NULL,mfa_pending_until=NULL,mfa_pending_version=NULL WHERE mfa_pending_until<=now()");err!=nil{return 0,err}
  return result.RowsAffected()
 }
