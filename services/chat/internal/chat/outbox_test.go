package chat

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
type publisherFake struct{events []notificationkit.Event;fail bool}
func(p *publisherFake) Publish(_ context.Context,e notificationkit.Event)error{p.events=append(p.events,e);if p.fail{return notificationkit.ErrUnavailable};return nil}
func TestPostgresOutbox(t *testing.T){
 dsn:=os.Getenv("CHAT_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db,Notify:true};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 v,err:=p.Create(ctx,id,a,c);if err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM conversations WHERE id=$1",v.ID)
 defer db.Exec("DELETE FROM notification_outbox WHERE resource_id=$1",v.ID)
 if _,err=p.Send(ctx,v.ID,a,b,"hello");err!=nil{t.Fatal(err)}
 if _,err=p.Send(ctx,v.ID,a,b,"hello");err!=nil{t.Fatal(err)}
 var n int
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM notification_outbox WHERE resource_id=$1",v.ID).Scan(&n);err!=nil||n!=1{t.Fatal(n,err)}
 pub:=&publisherFake{fail:true}
 if err=p.deliver(ctx,pub);err!=nil||len(pub.events)!=1||pub.events[0].Recipient!=c{t.Fatal(pub.events,err)}
 if err=p.deliver(ctx,pub);err!=nil||len(pub.events)!=1{t.Fatal("lease ignored",err)}
 if _,err=db.ExecContext(ctx,"UPDATE notification_outbox SET next_attempt=now() WHERE resource_id=$1",v.ID);err!=nil{t.Fatal(err)}
 pub.fail=false
 if err=p.deliver(ctx,pub);err!=nil||len(pub.events)!=2||pub.events[0].ID!=pub.events[1].ID{t.Fatal("retry",pub.events,err)}
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM notification_outbox WHERE resource_id=$1",v.ID).Scan(&n);err!=nil||n!=0{t.Fatal(n,err)}
}
