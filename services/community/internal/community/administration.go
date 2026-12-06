package community

import (
 "context"
 "database/sql"
 "errors"
 "time"
)
type Counts struct{
 Members int64 `json:"members"`
 Pending *int64 `json:"pending,omitempty"`
 Banned *int64 `json:"banned,omitempty"`
}
type AuditEntry struct{
 Seq int64 `json:"seq"`
 Actor string `json:"actor_id"`
 Target string `json:"target_id,omitempty"`
 Action string `json:"action"`
 PreviousRole string `json:"previous_role,omitempty"`
 NextRole string `json:"next_role,omitempty"`
 CreatedAt time.Time `json:"created_at"`
}
func audit(ctx context.Context,tx *sql.Tx,id,actor,target,action,previous,next string)error{
 _,err:=tx.ExecContext(ctx,"INSERT INTO community_audit(community_id,actor_id,target_id,action,previous_role,next_role) VALUES($1,$2,$3,$4,$5,$6)",id,actor,target,action,previous,next);return err
}
func(p Postgres) Transfer(ctx context.Context,id,actor,target string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 v,err:=lock(ctx,tx,id,actor);if err!=nil{return err}
 if v.Role!="owner"||v.OwnerID!=actor||actor==target{return ErrForbidden}
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND account_id=$2",id,target).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 if role!="admin"{return ErrState}
 // Demote first to preserve the partial unique owner index.
 if _,err=tx.ExecContext(ctx,"UPDATE community_members SET role='admin' WHERE community_id=$1 AND account_id=$2",id,actor);err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"UPDATE community_members SET role='owner' WHERE community_id=$1 AND account_id=$2",id,target);err!=nil{return err}
 // Detach previous owner's personal assets; never transfer their ownership.
 if _,err=tx.ExecContext(ctx,"UPDATE communities SET owner_id=$2,avatar_id='',cover_id='',updated_at=clock_timestamp() WHERE id=$1",id,target);err!=nil{return err}
 if err=audit(ctx,tx,id,actor,target,"transfer","admin","owner");err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) Archive(ctx context.Context,id,actor string,archived bool)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 v,err:=lockRaw(ctx,tx,id,actor);if err!=nil{return err}
 if v.Role!="owner"||v.OwnerID!=actor{return ErrForbidden}
 if v.Archived==archived{return tx.Commit()}
 if _,err=tx.ExecContext(ctx,"UPDATE communities SET archived=$2,updated_at=clock_timestamp() WHERE id=$1",id,archived);err!=nil{return err}
 action:="archive";if !archived{action="restore"}
 if err=audit(ctx,tx,id,actor,"",action,"","");err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) Counts(ctx context.Context,id,actor string)(Counts,error){
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return Counts{},err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id));if err!=nil{return Counts{},err}
 if v.Archived||v.Role=="banned"||(v.Visibility!="public"&&!active(v.Role)){return Counts{},ErrMissing}
 var out Counts;var pending,banned int64
 err=tx.QueryRowContext(ctx,"SELECT count(*) FILTER(WHERE role IN ('owner','admin','moderator','member')),count(*) FILTER(WHERE role='pending'),count(*) FILTER(WHERE role='banned') FROM community_members WHERE community_id=$1",id).Scan(&out.Members,&pending,&banned)
 if err!=nil{return Counts{},err}
 if staff(v.Role){out.Pending=&pending;out.Banned=&banned}
 return out,tx.Commit()
}
func(p Postgres) Audit(ctx context.Context,id,actor string,before int64,limit int)([]AuditEntry,error){
 if limit<1||limit>51||before<0{return nil,ErrState}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return nil,err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id));if err!=nil{return nil,err}
 // Owner-only history, including archived communities.
 if v.Role!="owner"||v.OwnerID!=actor{return nil,ErrForbidden}
 rows,err:=tx.QueryContext(ctx,"SELECT seq,actor_id,target_id,action,previous_role,next_role,created_at FROM community_audit WHERE community_id=$1 AND ($2::bigint=0 OR seq<$2) ORDER BY seq DESC LIMIT $3",id,before,limit);if err!=nil{return nil,err}
 out:=[]AuditEntry{};for rows.Next(){var v AuditEntry;if err=rows.Scan(&v.Seq,&v.Actor,&v.Target,&v.Action,&v.PreviousRole,&v.NextRole,&v.CreatedAt);err!=nil{rows.Close();return nil,err};out=append(out,v)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err};return out,tx.Commit()
}
