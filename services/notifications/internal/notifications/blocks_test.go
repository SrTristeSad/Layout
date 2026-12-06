package notifications

import (
 "context"
 "database/sql"
 "os"
 "testing"
 "time"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
func TestPostgresBlockedNotifications(t *testing.T){
 dsn:=os.Getenv("NOTIFICATIONS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM notifications WHERE recipient_id=$1",a)
 visible:=notificationkit.MessageEvent(c,b,a,a)
 blocked:=notificationkit.MessageEvent(c,b,a,b)
 if err=p.IngestFiltered(ctx,"chat",visible,false);err!=nil{t.Fatal(err)}
 if err=p.IngestFiltered(ctx,"chat",blocked,true);err!=nil{t.Fatal(err)}
 if err=p.IngestFiltered(ctx,"chat",blocked,false);err!=nil{t.Fatal(err)}
 n,err:=p.CountVisible(ctx,a,nil);if err!=nil||n!=1{t.Fatal(n,err)}
 n,err=p.CountVisible(ctx,a,[]string{b});if err!=nil||n!=0{t.Fatal(n,err)}
 items,err:=p.ListVisible(ctx,a,0,10,false,[]string{b});if err!=nil||len(items)!=0{t.Fatal(items,err)}
 items,err=p.ListVisible(ctx,a,0,10,false,nil);if err!=nil||len(items)!=1{t.Fatal(items,err)}
}
