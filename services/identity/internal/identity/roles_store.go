package identity

import (
 "context"
 "database/sql"
 "errors"
)

var ErrForbidden = errors.New("forbidden")
var ErrLastAdmin = errors.New("last administrator")
var ErrBootstrap = errors.New("administrator already initialized")

type Access struct {
 AccountID string `json:"account_id"`
 Roles []string `json:"roles"`
 Permissions []string `json:"permissions"`
}
type RoleStore interface {
 Access(context.Context,[]byte)(Access,error)
 ChangeRole(context.Context,[]byte,string,string,bool)error
}

// Access derives authority from a live bearer session and current database
// assignments. Unverified accounts never receive staff roles.
func (p Postgres) Access(ctx context.Context,hash []byte)(Access,error){
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead})
 if err!=nil{return Access{},err};defer tx.Rollback()
 a:=Access{Roles:[]string{"user"},Permissions:[]string{}}
 var verified bool
 err=tx.QueryRowContext(ctx,"SELECT a.id,a.email_verified_at IS NOT NULL FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() AND NOT a.suspended AND NOT identity_penalized(a.id)",hash).Scan(&a.AccountID,&verified)
 if errors.Is(err,sql.ErrNoRows){return Access{},ErrMissing};if err!=nil{return Access{},err}
 if verified{
  rows,err:=tx.QueryContext(ctx,"SELECT role_name FROM account_roles WHERE account_id=$1 ORDER BY role_name",a.AccountID)
  if err!=nil{return Access{},err}
  for rows.Next(){var name string;if err=rows.Scan(&name);err!=nil{rows.Close();return Access{},err};a.Roles=append(a.Roles,name)}
  err=rows.Err();rows.Close();if err!=nil{return Access{},err}
 }
 rows,err:=tx.QueryContext(ctx,"SELECT DISTINCT rp.permission_name FROM role_permissions rp WHERE rp.role_name='user' OR ($2 AND rp.role_name IN (SELECT role_name FROM account_roles WHERE account_id=$1)) ORDER BY rp.permission_name",a.AccountID,verified)
 if err!=nil{return Access{},err}
 for rows.Next(){var permission string;if err=rows.Scan(&permission);err!=nil{rows.Close();return Access{},err};a.Permissions=append(a.Permissions,permission)}
 err=rows.Err();rows.Close();if err!=nil{return Access{},err}
 return a,tx.Commit()
}

// All authority-changing operations acquire the same transaction-level lock.
// Bootstrap is deliberately local and can succeed only once per database.
func (p Postgres) BootstrapAdmin(ctx context.Context,id string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716422)");err!=nil{return err}
 var initialized bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM role_audit WHERE action='bootstrap') OR EXISTS(SELECT 1 FROM account_roles WHERE role_name='admin')").Scan(&initialized);err!=nil{return err}
 if initialized{return ErrBootstrap}
 if err=verifiedTarget(ctx,tx,id);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO account_roles(account_id,role_name) VALUES($1,'admin')",id);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO role_audit(target_id,role_name,action) VALUES($1,'admin','bootstrap')",id);err!=nil{return err}
 return tx.Commit()
}
func verifiedTarget(ctx context.Context,tx *sql.Tx,id string)error{
 var verified bool
 err:=tx.QueryRowContext(ctx,"SELECT email_verified_at IS NOT NULL AND NOT suspended AND NOT identity_penalized(id) FROM accounts WHERE id=$1 FOR UPDATE",id).Scan(&verified)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 if !verified{return ErrForbidden};return nil
}
func (p Postgres) ChangeRole(ctx context.Context,hash []byte,target,role string,grant bool)error{
 // Only built-in staff roles are writable in this release.
 if role!="admin"&&role!="moderator"{return ErrForbidden}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716422)");err!=nil{return err}
 var actor string
 var allowed bool
 err=tx.QueryRowContext(ctx,"SELECT a.id,a.email_verified_at IS NOT NULL AND EXISTS(SELECT 1 FROM account_roles ar JOIN role_permissions rp ON rp.role_name=ar.role_name WHERE ar.account_id=a.id AND rp.permission_name='identity.roles.manage') FROM accounts a JOIN sessions s ON s.account_id=a.id WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() AND NOT a.suspended AND NOT identity_penalized(a.id)",hash).Scan(&actor,&allowed)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 if !allowed||actor==target{return ErrForbidden}
 if grant{
  if err=verifiedTarget(ctx,tx,target);err!=nil{
   if errors.Is(err,ErrMissing){return ErrConflict};return err
  }
 }else{
  var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM accounts WHERE id=$1)",target).Scan(&exists);err!=nil{return err}
  if !exists{return ErrConflict}
  if role=="admin"{
   var count int
   if err=tx.QueryRowContext(ctx,"SELECT count(*) FROM account_roles WHERE role_name='admin'").Scan(&count);err!=nil{return err}
   if count<=1{return ErrLastAdmin}
  }
 }
 var result sql.Result
 action:="revoke"
 if grant{
  action="grant"
  result,err=tx.ExecContext(ctx,"INSERT INTO account_roles(account_id,role_name) VALUES($1,$2) ON CONFLICT DO NOTHING",target,role)
 }else{
  result,err=tx.ExecContext(ctx,"DELETE FROM account_roles WHERE account_id=$1 AND role_name=$2",target,role)
 }
 if err!=nil{return err}
 n,err:=result.RowsAffected();if err!=nil{return err}
 if n>0{
  if _,err=tx.ExecContext(ctx,"INSERT INTO role_audit(actor_id,target_id,role_name,action) VALUES($1,$2,$3,$4)",actor,target,role,action);err!=nil{return err}
 }
 return tx.Commit()
}
