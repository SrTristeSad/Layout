package notificationkit

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "log"
 "time"
)

// Enqueue uses the caller's local transaction. A new event ID is generated
// only for a real domain transition. Retries reuse the stored event.
func Enqueue(ctx context.Context,tx *sql.Tx,source,kind,actor,recipient,resource string)error{
 if actor==recipient{return nil}
 var raw [32]byte
 if _,err:=rand.Read(raw[:]);err!=nil{return err}
 e:=Event{ID:hex.EncodeToString(raw[:]),Kind:kind,Actor:actor,Recipient:recipient,Resource:resource}
 if !e.Valid(source){return ErrUnavailable}
 _,err:=tx.ExecContext(ctx,"INSERT INTO notification_outbox(event_id,kind,recipient_id,actor_id,resource_id) VALUES($1,$2,$3,$4,$5)",e.ID,e.Kind,e.Recipient,e.Actor,e.Resource)
 return err
}
type Publisher interface{Publish(context.Context,Event)error}
type Outbox struct{DB *sql.DB}
func(o Outbox) Claim(ctx context.Context)([]Event,error){
 rows,err:=o.DB.QueryContext(ctx,`WITH due AS (
 SELECT event_id FROM notification_outbox WHERE next_attempt<=clock_timestamp()
 ORDER BY next_attempt,event_id LIMIT 8 FOR UPDATE SKIP LOCKED
 ) UPDATE notification_outbox o SET next_attempt=clock_timestamp()+interval '90 seconds'
 FROM due WHERE o.event_id=due.event_id RETURNING o.event_id,o.kind,o.recipient_id,o.actor_id,o.resource_id`)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Event{}
 for rows.Next(){var e Event;if err=rows.Scan(&e.ID,&e.Kind,&e.Recipient,&e.Actor,&e.Resource);err!=nil{return nil,err};out=append(out,e)}
 return out,rows.Err()
}
func(o Outbox) Deliver(ctx context.Context,pub Publisher)error{
 check,cancel:=context.WithTimeout(ctx,3*time.Second)
 events,err:=o.Claim(check);cancel();if err!=nil{return err}
 for _,e:=range events{
  attempt,stop:=context.WithTimeout(ctx,4*time.Second)
  err=pub.Publish(attempt,e);stop()
  if err!=nil{if ctx.Err()!=nil{return ctx.Err()};log.Print("notification delivery deferred");continue}
  ack,stop:=context.WithTimeout(ctx,3*time.Second)
  _,err=o.DB.ExecContext(ack,"DELETE FROM notification_outbox WHERE event_id=$1",e.ID);stop()
  if err!=nil{return err}
 }
 return nil
}
func(o Outbox) Run(ctx context.Context,pub Publisher){
 ticker:=time.NewTicker(2*time.Second);defer ticker.Stop()
 for{
  if ctx.Err()!=nil{return}
  if err:=o.Deliver(ctx,pub);err!=nil&&ctx.Err()==nil{log.Print("notification outbox unavailable")}
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
