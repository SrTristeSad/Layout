package chat

import (
 "context"
 "log"
 "time"

 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
type Publisher interface{Publish(context.Context,notificationkit.Event)error}
// Claim a bounded batch by moving its retry deadline forward atomically.
// Failed or interrupted sends become eligible again after the lease expires.
// Consumers deduplicate by event ID, so concurrent or repeated attempts
// do not create duplicate notifications.
func(p Postgres) claimEvents(ctx context.Context)([]notificationkit.Event,error){
 rows,err:=p.DB.QueryContext(ctx,`WITH due AS (
 SELECT event_id FROM notification_outbox WHERE next_attempt<=clock_timestamp()
 ORDER BY next_attempt,event_id LIMIT 10 FOR UPDATE SKIP LOCKED
 ) UPDATE notification_outbox o SET next_attempt=clock_timestamp()+interval '60 seconds'
 FROM due WHERE o.event_id=due.event_id RETURNING o.event_id,o.recipient_id,o.actor_id,o.resource_id`)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]notificationkit.Event{}
 for rows.Next(){e:=notificationkit.Event{Kind:"message"};if err=rows.Scan(&e.ID,&e.Recipient,&e.Actor,&e.Resource);err!=nil{return nil,err};out=append(out,e)}
 return out,rows.Err()
}
func(p Postgres) deliver(ctx context.Context,pub Publisher)error{
 check,cancel:=context.WithTimeout(ctx,3*time.Second)
 events,err:=p.claimEvents(check);cancel();if err!=nil{return err}
 for _,e:=range events{
  attempt,stop:=context.WithTimeout(ctx,4*time.Second)
  err=pub.Publish(attempt,e);stop()
  if err!=nil{if ctx.Err()!=nil{return ctx.Err()};log.Print("notification delivery deferred");continue}
  ack,stop:=context.WithTimeout(ctx,3*time.Second)
  _,err=p.DB.ExecContext(ack,"DELETE FROM notification_outbox WHERE event_id=$1",e.ID);stop()
  if err!=nil{return err}
 }
 return nil
}
func(p Postgres) RunOutbox(ctx context.Context,pub Publisher){
 ticker:=time.NewTicker(2*time.Second);defer ticker.Stop()
 for{
  if ctx.Err()!=nil{return}
  if err:=p.deliver(ctx,pub);err!=nil&&ctx.Err()==nil{log.Print("notification outbox unavailable")}
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
