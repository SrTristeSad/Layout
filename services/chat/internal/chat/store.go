package chat

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"

 _ "github.com/lib/pq"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)

//go:embed migrations/001_chat.sql
var migration string

//go:embed migrations/002_notification_outbox.sql
var outboxMigration string

var ErrMissing=errors.New("conversation not found")
var ErrConflict=errors.New("message client id conflict")
var ErrRead=errors.New("invalid read position")

type Conversation struct{
 ID string `json:"id"`
 PeerID string `json:"peer_id"`
 LastSeq int64 `json:"last_seq"`
 ReadSeq int64 `json:"read_seq"`
 PeerReadSeq int64 `json:"peer_read_seq"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type Message struct{
 ConversationID string `json:"conversation_id"`
 Seq int64 `json:"seq"`
 SenderID string `json:"sender_id"`
 ClientID string `json:"client_id"`
 Body string `json:"body"`
 CreatedAt time.Time `json:"created_at"`
}
type Store interface{
 Ping(context.Context)error
 Create(context.Context,string,string,string)(Conversation,error)
 Get(context.Context,string,string)(Conversation,error)
 List(context.Context,string,string,int)([]Conversation,error)
 Send(context.Context,string,string,string,string)(Message,error)
 History(context.Context,string,string,int64,int)([]Message,error)
 Read(context.Context,string,string,int64)(Conversation,error)
}
type Postgres struct{DB *sql.DB;Notify bool}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716471)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS chat_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,sqlText:=range []string{migration,outboxMigration}{
  var exists bool
  version:=i+1
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM chat_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{if _,err=tx.ExecContext(ctx,sqlText);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO chat_schema_versions VALUES($1)",version);err!=nil{return err}}
 }
 return tx.Commit()
}
type scanner interface{Scan(...any)error}
type pair struct{ID,Low,High string;Last,LowRead,HighRead int64;Created,Updated time.Time}
const pairCols="id,low_id,high_id,last_seq,low_read,high_read,created_at,updated_at"
func scanPair(s scanner)(v pair,err error){
 err=s.Scan(&v.ID,&v.Low,&v.High,&v.Last,&v.LowRead,&v.HighRead,&v.Created,&v.Updated)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func(v pair) view(actor string)Conversation{
 c:=Conversation{ID:v.ID,LastSeq:v.Last,CreatedAt:v.Created,UpdatedAt:v.Updated}
 if actor==v.Low{c.PeerID=v.High;c.ReadSeq=v.LowRead;c.PeerReadSeq=v.HighRead}else{c.PeerID=v.Low;c.ReadSeq=v.HighRead;c.PeerReadSeq=v.LowRead}
 return c
}
func(p Postgres) Create(ctx context.Context,id,actor,peer string)(Conversation,error){
 if actor==peer{return Conversation{},ErrConflict}
 low,high:=actor,peer;if low>high{low,high=high,low}
 // A unique pair plus no-op update returns the existing conversation even
 // when two accounts create it concurrently.
 v,err:=scanPair(p.DB.QueryRowContext(ctx,"INSERT INTO conversations(id,low_id,high_id) VALUES($1,$2,$3) ON CONFLICT(low_id,high_id) DO UPDATE SET low_id=EXCLUDED.low_id RETURNING "+pairCols,id,low,high))
 if err!=nil{return Conversation{},err};return v.view(actor),nil
}
func(p Postgres) Get(ctx context.Context,id,actor string)(Conversation,error){
 v,err:=scanPair(p.DB.QueryRowContext(ctx,"SELECT "+pairCols+" FROM conversations WHERE id=$1 AND (low_id=$2 OR high_id=$2)",id,actor))
 if err!=nil{return Conversation{},err};return v.view(actor),nil
}
func(p Postgres) List(ctx context.Context,actor,after string,limit int)([]Conversation,error){
 if limit<1||limit>51{return nil,ErrConflict}
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+pairCols+" FROM conversations WHERE (low_id=$1 OR high_id=$1) AND id>$2 ORDER BY id LIMIT $3",actor,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Conversation{};for rows.Next(){v,e:=scanPair(rows);if e!=nil{return nil,e};out=append(out,v.view(actor))}
 return out,rows.Err()
}
const messageCols="conversation_id,seq,sender_id,client_id,body,created_at"
func scanMessage(s scanner)(v Message,err error){err=s.Scan(&v.ConversationID,&v.Seq,&v.SenderID,&v.ClientID,&v.Body,&v.CreatedAt);return}
func lock(ctx context.Context,tx *sql.Tx,id,actor string)(pair,error){
 return scanPair(tx.QueryRowContext(ctx,"SELECT "+pairCols+" FROM conversations WHERE id=$1 AND (low_id=$2 OR high_id=$2) FOR UPDATE",id,actor))
}
func(p Postgres) Send(ctx context.Context,id,actor,clientID,body string)(Message,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Message{},err};defer tx.Rollback()
 pair,err:=lock(ctx,tx,id,actor);if err!=nil{return Message{},err}
 old,err:=scanMessage(tx.QueryRowContext(ctx,"SELECT "+messageCols+" FROM messages WHERE conversation_id=$1 AND sender_id=$2 AND client_id=$3",id,actor,clientID))
 if err==nil{
  if old.Body!=body{return Message{},ErrConflict}
  return old,tx.Commit()
 }
 if !errors.Is(err,sql.ErrNoRows){return Message{},err}
 var seq int64
 if err=tx.QueryRowContext(ctx,"UPDATE conversations SET last_seq=last_seq+1,updated_at=clock_timestamp() WHERE id=$1 RETURNING last_seq",id).Scan(&seq);err!=nil{return Message{},err}
 v,err:=scanMessage(tx.QueryRowContext(ctx,"INSERT INTO messages(conversation_id,seq,sender_id,client_id,body) VALUES($1,$2,$3,$4,$5) RETURNING "+messageCols,id,seq,actor,clientID,body))
 if err!=nil{return Message{},err}
 if p.Notify{
  event:=notificationkit.MessageEvent(id,actor,pair.view(actor).PeerID,clientID)
  if _,err=tx.ExecContext(ctx,"INSERT INTO notification_outbox(event_id,recipient_id,actor_id,resource_id) VALUES($1,$2,$3,$4)",event.ID,event.Recipient,event.Actor,event.Resource);err!=nil{return Message{},err}
 }
 return v,tx.Commit()
}
func(p Postgres) History(ctx context.Context,id,actor string,before int64,limit int)([]Message,error){
 if limit<1||limit>51||before<0{return nil,ErrConflict}
 // Read membership and history in the same database snapshot.
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return nil,err};defer tx.Rollback()
 if _,err=scanPair(tx.QueryRowContext(ctx,"SELECT "+pairCols+" FROM conversations WHERE id=$1 AND (low_id=$2 OR high_id=$2)",id,actor));err!=nil{return nil,err}
 rows,err:=tx.QueryContext(ctx,"SELECT "+messageCols+" FROM messages WHERE conversation_id=$1 AND ($2::bigint=0 OR seq<$2) ORDER BY seq DESC LIMIT $3",id,before,limit)
 if err!=nil{return nil,err}
 out:=[]Message{}
 for rows.Next(){v,e:=scanMessage(rows);if e!=nil{rows.Close();return nil,e};out=append(out,v)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err};return out,tx.Commit()
}
func(p Postgres) Read(ctx context.Context,id,actor string,seq int64)(Conversation,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Conversation{},err};defer tx.Rollback()
 v,err:=lock(ctx,tx,id,actor);if err!=nil{return Conversation{},err}
 if seq<0||seq>v.Last{return Conversation{},ErrRead}
 v,err=scanPair(tx.QueryRowContext(ctx,"UPDATE conversations SET low_read=CASE WHEN low_id=$2 THEN greatest(low_read,$3) ELSE low_read END, high_read=CASE WHEN high_id=$2 THEN greatest(high_read,$3) ELSE high_read END WHERE id=$1 RETURNING "+pairCols,id,actor,seq))
 if err!=nil{return Conversation{},err};return v.view(actor),tx.Commit()
}
