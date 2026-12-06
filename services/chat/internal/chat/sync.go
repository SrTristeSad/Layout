package chat

import (
 "context"
 "database/sql"
 "net/http"
 "strconv"

 "github.com/SrTristeSad/Layout/packages/httpkit"
)

type SyncPage struct {
 Conversation Conversation `json:"conversation"`
 Items []Message `json:"items"`
 NextSeq int64 `json:"next_seq"`
 HasMore bool `json:"has_more"`
}
type syncStore interface{
 Sync(context.Context,string,string,int64,int)(SyncPage,error)
}
// Sync reads membership, watermarks and new messages from one snapshot.
func(p Postgres) Sync(ctx context.Context,id,actor string,after int64,limit int)(SyncPage,error){
 if after<0||limit<1||limit>50{return SyncPage{},ErrRead}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead})
 if err!=nil{return SyncPage{},err};defer tx.Rollback()
 v,err:=scanPair(tx.QueryRowContext(ctx,"SELECT "+pairCols+" FROM conversations WHERE id=$1 AND (low_id=$2 OR high_id=$2)",id,actor))
 if err!=nil{return SyncPage{},err}
 if after>v.Last{return SyncPage{},ErrRead}
 rows,err:=tx.QueryContext(ctx,"SELECT "+messageCols+" FROM messages WHERE conversation_id=$1 AND seq>$2 ORDER BY seq LIMIT $3",id,after,limit+1)
 if err!=nil{return SyncPage{},err}
 out:=SyncPage{Conversation:v.view(actor),Items:[]Message{},NextSeq:after}
 for rows.Next(){m,e:=scanMessage(rows);if e!=nil{rows.Close();return SyncPage{},e};out.Items=append(out.Items,m)}
 err=rows.Err();rows.Close();if err!=nil{return SyncPage{},err}
 if len(out.Items)>limit{out.Items=out.Items[:limit];out.HasMore=true}
 if len(out.Items)>0{out.NextSeq=out.Items[len(out.Items)-1].Seq}
 return out,tx.Commit()
}
func(h *handler) syncMessages(w http.ResponseWriter,r *http.Request,actor string){
 q,limit,ok:=query(w,r,"after");if !ok{return}
 var after int64
 if raw:=q.Get("after");raw!=""{v,e:=strconv.ParseInt(raw,10,64);if e!=nil||v<0{fail(w,400,"invalid_cursor");return};after=v}
 s,ok:=h.store.(syncStore);if !ok{fail(w,503,"storage_unavailable");return}
 page,err:=s.Sync(r.Context(),r.PathValue("id"),actor,after,limit)
 if err!=nil{storeError(w,err);return}
 httpkit.JSON(w,200,page)
}
