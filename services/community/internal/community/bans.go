package community

import (
 "context"
 "database/sql"
 "net/http"
 "github.com/SrTristeSad/Layout/packages/httpkit"
)
type banStore interface{Bans(context.Context,string,string,string,int)([]Member,error)}
func(p Postgres) Bans(ctx context.Context,id,actor,after string,limit int)([]Member,error){
 if limit<1||limit>51{return nil,ErrState}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return nil,err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id));if err!=nil{return nil,err}
 if v.Archived||!staff(v.Role){return nil,ErrForbidden}
 rows,err:=tx.QueryContext(ctx,"SELECT account_id,role,joined_at FROM community_members WHERE community_id=$1 AND account_id>$2 AND role='banned' ORDER BY account_id LIMIT $3",id,after,limit);if err!=nil{return nil,err}
 out:=[]Member{};for rows.Next(){var v Member;if err=rows.Scan(&v.AccountID,&v.Role,&v.JoinedAt);err!=nil{rows.Close();return nil,err};out=append(out,v)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err};return out,tx.Commit()
}
func(h *handler) bans(w http.ResponseWriter,r *http.Request,actor string){
 after,limit,ok:=page(w,r);if !ok{return}
 s,ok:=h.store.(banStore);if !ok{fail(w,503,"storage_unavailable");return}
 items,err:=s.Bans(r.Context(),r.PathValue("id"),actor,after,limit+1);if err!=nil{storeError(w,err);return}
 next:="";if len(items)>limit{items=items[:limit];next=items[len(items)-1].AccountID};if items==nil{items=[]Member{}}
 httpkit.JSON(w,200,map[string]any{"items":items,"next_cursor":next})
}
