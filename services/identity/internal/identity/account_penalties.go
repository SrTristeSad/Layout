package identity

import(
 "context"
 "database/sql"
 "errors"
 "net/http"
 "time"

 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
type AccountPenalty struct{
 CaseID string `json:"case_id"`
 Subject string `json:"subject_id"`
 Actor string `json:"actor_id"`
 Version int64 `json:"version"`
 Active *bool `json:"active"`
 ExpiresAt *time.Time `json:"expires_at"`
}
func(v AccountPenalty) valid(target string)bool{
 return adminID.MatchString(target)&&v.Subject==target&&adminID.MatchString(v.CaseID)&&adminID.MatchString(v.Actor)&&v.Actor!=target&&v.Version>0&&v.Active!=nil&&(v.ExpiresAt==nil||(!v.ExpiresAt.IsZero()&&v.ExpiresAt.Year()<=9999))
}
type penaltyStore interface{SetAccountPenalty(context.Context,string,AccountPenalty)error}
func(p Postgres) SetAccountPenalty(ctx context.Context,target string,v AccountPenalty)error{
 if !v.valid(target){return ErrConflict}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 // Serialize with role grants and manual administrative suspension.
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716422)");err!=nil{return err}
 var staff bool
 err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM account_roles WHERE account_id=$1) FROM accounts WHERE id=$1 FOR UPDATE",target).Scan(&staff)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 var previousTarget,actor string;var version int64;var active bool;var expires sql.NullTime
 err=tx.QueryRowContext(ctx,"SELECT account_id,version,active,actor_id,expires_at FROM account_penalties WHERE case_id=$1",v.CaseID).Scan(&previousTarget,&version,&active,&actor,&expires)
 if err==nil{
  if previousTarget!=target{return ErrConflict}
  if version>v.Version{return tx.Commit()}
  if version==v.Version{
   equal:=(!expires.Valid&&v.ExpiresAt==nil)||(expires.Valid&&v.ExpiresAt!=nil&&expires.Time.Equal(*v.ExpiresAt))
   if active!=*v.Active||actor!=v.Actor||!equal{return ErrConflict};return tx.Commit()
  }
 }else if !errors.Is(err,sql.ErrNoRows){return err}
 // An account may have become staff since the moderation decision.
 // Never impose a live hold on a staff account, but permit release.
 var effective bool
 if err=tx.QueryRowContext(ctx,"SELECT $1::boolean AND ($2::timestamptz IS NULL OR $2::timestamptz>clock_timestamp())",*v.Active,v.ExpiresAt).Scan(&effective);err!=nil{return err}
 if effective&&staff{return ErrConflict}
 result,err:=tx.ExecContext(ctx,`INSERT INTO account_penalties(case_id,account_id,version,active,actor_id,expires_at)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(case_id) DO UPDATE SET version=EXCLUDED.version,active=EXCLUDED.active,actor_id=EXCLUDED.actor_id,expires_at=EXCLUDED.expires_at,updated_at=clock_timestamp()
 WHERE account_penalties.account_id=EXCLUDED.account_id AND account_penalties.version<EXCLUDED.version`,v.CaseID,target,v.Version,*v.Active,v.Actor,v.ExpiresAt)
 if err!=nil{return err};n,err:=result.RowsAffected();if err!=nil{return err};if n!=1{return ErrConflict}
 if effective{
  if _,err=tx.ExecContext(ctx,"UPDATE accounts SET credential_version=credential_version+1,mfa_pending=NULL,mfa_pending_until=NULL,mfa_pending_version=NULL WHERE id=$1",target);err!=nil{return err}
  if _,err=tx.ExecContext(ctx,"DELETE FROM sessions WHERE account_id=$1",target);err!=nil{return err}
  if _,err=tx.ExecContext(ctx,"DELETE FROM account_actions WHERE account_id=$1",target);err!=nil{return err}
 }
 return tx.Commit()
}
func registerAccountPenalties(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(600,time.Minute,1)
 mux.HandleFunc("PUT /internal/v1/platform-moderation/accounts/{id}",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="moderation"{fail(w,403,"service_forbidden");return}
  if ok,_:=limit.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  var v AccountPenalty
  if !readAction(w,r,&v){return}
  target:=r.PathValue("id");if !v.valid(target){fail(w,400,"invalid_penalty");return}
  if v.ExpiresAt!=nil{t:=v.ExpiresAt.UTC().Truncate(time.Microsecond);v.ExpiresAt=&t}
  s,ok:=store.(penaltyStore);if !ok{fail(w,503,"storage_unavailable");return}
  ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second);defer cancel()
  err:=s.SetAccountPenalty(ctx,target,v)
  switch{case errors.Is(err,ErrMissing):fail(w,404,"account_not_found");case errors.Is(err,ErrConflict):fail(w,409,"penalty_conflict");case err!=nil:fail(w,503,"storage_unavailable");default:w.WriteHeader(204)}
 })
}
