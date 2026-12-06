package notifications

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"
const c="22112233445566778899aabbccddeeff"
func TestPostgresNotifications(t *testing.T){
 dsn:=os.Getenv("NOTIFICATIONS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM notifications WHERE recipient_id=$1",a)
 defer db.Exec("DELETE FROM notification_preferences WHERE account_id=$1",a)
 e:=notificationkit.MessageEvent(c,b,a,a)
 if err=p.Ingest(ctx,"chat",e);err!=nil{t.Fatal(err)}
 if err=p.Ingest(ctx,"chat",e);err!=nil{t.Fatal(err)}
 changed:=e;changed.Resource=b
 if err=p.Ingest(ctx,"chat",changed);!errors.Is(err,ErrConflict){t.Fatal("conflicting retry",err)}
 n,err:=p.Count(ctx,a);if err!=nil||n!=1{t.Fatal(n,err)}
 items,err:=p.List(ctx,a,0,10,true);if err!=nil||len(items)!=1||items[0].Actor!=b{t.Fatal(items,err)}
 if err=p.Read(ctx,b,items[0].Seq);!errors.Is(err,ErrMissing){t.Fatal("outsider read",err)}
 if err=p.Read(ctx,a,items[0].Seq);err!=nil{t.Fatal(err)}
 if n,err=p.Count(ctx,a);err!=nil||n!=0{t.Fatal(n,err)}
 if err=p.SetPreference(ctx,a,"message",false);err!=nil{t.Fatal(err)}
 suppressed:=notificationkit.MessageEvent(c,b,a,b)
 if err=p.Ingest(ctx,"chat",suppressed);err!=nil{t.Fatal(err)}
 if err=p.SetPreference(ctx,a,"message",true);err!=nil{t.Fatal(err)}
 if err=p.Ingest(ctx,"chat",suppressed);err!=nil{t.Fatal(err)}
 if n,err=p.Count(ctx,a);err!=nil||n!=0{t.Fatal("suppressed retry leaked",n,err)}
 fresh:=notificationkit.MessageEvent(c,b,a,c)
 if err=p.Ingest(ctx,"chat",fresh);err!=nil{t.Fatal(err)}
 items,err=p.List(ctx,a,0,1,false);if err!=nil||len(items)!=1||items[0].Read{t.Fatal(items,err)}
 if err=p.ReadAll(ctx,a,items[0].Seq);err!=nil{t.Fatal(err)}
 if n,err=p.Count(ctx,a);err!=nil||n!=0{t.Fatal(n,err)}
 if v,e:=p.Preferences(ctx,a);e!=nil||!v["message"]||!v["reaction"]{t.Fatal(v,e)}
 e.ID=strings.Repeat("a",64);e.Kind="reaction"
 if err=p.Ingest(ctx,"chat",e);!errors.Is(err,ErrConflict){t.Fatal("source scope",err)}
}
