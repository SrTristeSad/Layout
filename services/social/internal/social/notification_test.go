package social

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
func TestSocialNotificationOutbox(t *testing.T){
 dsn:=os.Getenv("SOCIAL_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db,Notify:true};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM relationship_pairs WHERE low_id=$1 AND high_id=$2",a,b)
 defer db.Exec("DELETE FROM notification_outbox WHERE (actor_id=$1 AND recipient_id=$2) OR (actor_id=$2 AND recipient_id=$1)",a,b)
 change:=func(actor,target,op string){t.Helper();if e:=p.Change(ctx,actor,target,op);e!=nil{t.Fatal(e)}}
 change(a,b,"follow");change(a,b,"follow")
 change(a,b,"friend-request");change(a,b,"friend-request")
 change(b,a,"friend-accept");change(b,a,"friend-accept")
 events,err:=(notificationkit.Outbox{DB:db}).Claim(ctx);if err!=nil{t.Fatal(err)}
 counts:=map[string]int{}
 for _,e:=range events{
  if (e.Actor==a&&e.Recipient==b)||(e.Actor==b&&e.Recipient==a){
   if !e.Valid("social")||e.Resource!=e.Actor{t.Fatal(e)};counts[e.Kind]++
  }
 }
 if counts["follow"]!=1||counts["friend_request"]!=1||counts["friend_accept"]!=1{t.Fatal(counts)}
 change(b,a,"block")
 for _,v:=range []struct{viewer,peer string}{{a,b},{b,a}}{
  blocked,err:=p.BlockedPeers(ctx,v.viewer);if err!=nil||len(blocked)!=1||blocked[0]!=v.peer{t.Fatal(blocked,err)}
 }
 change(b,a,"unblock")
 blocked,err:=p.BlockedPeers(ctx,a);if err!=nil||len(blocked)!=0{t.Fatal(blocked,err)}
}
