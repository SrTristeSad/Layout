package moderation

import(
 "context"
 "database/sql"
 "errors"
 "log"
 "net/http"
 "time"
 "unicode/utf8"
 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type Snapshot struct{
 ID string `json:"id"`
 Author string `json:"author_id"`
 Body string `json:"body"`
 Updated time.Time `json:"updated_at"`
}
func(s Snapshot) Valid()bool{return idPattern.MatchString(s.ID)&&idPattern.MatchString(s.Author)&&!s.Updated.IsZero()&&utf8.ValidString(s.Body)&&utf8.RuneCountInString(s.Body)<=5000}
type Evidence struct{
 Body string `json:"body"`
 PostUpdated time.Time `json:"post_updated_at"`
 Captured time.Time `json:"captured_at"`
 Expires time.Time `json:"expires_at"`
}
type snapshotClient interface{Snapshot(context.Context,string,string)(Snapshot,error)}
type evidenceStore interface{
 CreateWithEvidence(context.Context,Case,*Snapshot)(Case,error)
 Evidence(context.Context,string,string)(Evidence,error)
}
func(p Postgres) Evidence(ctx context.Context,id,actor string)(Evidence,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Evidence{},err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+" FROM moderation_cases WHERE id=$1 FOR UPDATE",id));if err!=nil{return Evidence{},err}
 // Assigned reviewer or an eligible independent reviewer of a pending
 // appeal. No access for either party or unrelated staff before assignment.
 if !canReview(v,actor)||!((v.Assignee==actor&&v.Status!="open")||(v.AppealStatus=="pending"&&v.Assignee!=actor)||v.AppealReviewer==actor){return Evidence{},ErrForbidden}
 var out Evidence
 err=tx.QueryRowContext(ctx,"SELECT body,post_updated_at,captured_at,expires_at FROM case_evidence WHERE case_id=$1 AND expires_at>clock_timestamp()",id).Scan(&out.Body,&out.PostUpdated,&out.Captured,&out.Expires)
 if errors.Is(err,sql.ErrNoRows){return Evidence{},ErrMissing};if err!=nil{return Evidence{},err}
 if err=audit(ctx,tx,id,actor,"read_evidence","");err!=nil{return Evidence{},err}
 return out,tx.Commit()
}
func(p Postgres) PurgeEvidence(ctx context.Context)(int64,error){
 result,err:=p.DB.ExecContext(ctx,"DELETE FROM case_evidence WHERE case_id IN (SELECT case_id FROM case_evidence WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED)");if err!=nil{return 0,err};return result.RowsAffected()
}
func(p Postgres) RunEvidenceRetention(ctx context.Context){
 ticker:=time.NewTicker(time.Minute);defer ticker.Stop()
 for{
  if ctx.Err()!=nil{return}
  c,cancel:=context.WithTimeout(ctx,5*time.Second);_,err:=p.PurgeEvidence(c);cancel()
  if err!=nil&&ctx.Err()==nil{log.Print("evidence retention unavailable")}
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
func(h *handler) evidence(w http.ResponseWriter,r *http.Request,p identityclient.Principal){
 s,ok:=h.store.(evidenceStore);if !ok{fail(w,503,"storage_unavailable");return}
 v,err:=s.Evidence(r.Context(),r.PathValue("id"),p.AccountID);if err!=nil{storeError(w,err);return};httpkit.JSON(w,200,v)
}
