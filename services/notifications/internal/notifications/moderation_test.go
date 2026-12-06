package notifications

import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func TestModerationNotifications(t *testing.T){
 dsn:=os.Getenv("NOTIFICATIONS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM notifications WHERE recipient_id=$1",a)
 defer db.Exec("DELETE FROM notification_preferences WHERE account_id=$1",a)
 event:=notificationkit.Event{ID:strings.Repeat("a",64),Kind:"moderation_warning",Recipient:a,Actor:notificationkit.SystemActor,Resource:c}
 if err=p.Ingest(ctx,"chat",event);!errors.Is(err,ErrConflict){t.Fatal("source scope",err)}
 wrong:=event;wrong.Actor=b;if err=p.Ingest(ctx,"moderation",wrong);!errors.Is(err,ErrConflict){t.Fatal("actor disclosure",err)}
 if err=p.Ingest(ctx,"moderation",event);err!=nil{t.Fatal(err)}
 if err=p.Ingest(ctx,"moderation",event);err!=nil{t.Fatal(err)}
 items,err:=p.ListVisible(ctx,a,0,10,false,[]string{notificationkit.SystemActor});if err!=nil||len(items)!=1||items[0].Actor!=""||items[0].Resource!=c{t.Fatal(items,err)}
 n,err:=p.CountVisible(ctx,a,[]string{notificationkit.SystemActor});if err!=nil||n!=1{t.Fatal(n,err)}
 if err=p.SetPreference(ctx,a,"moderation_appeal_accepted",false);err!=nil{t.Fatal(err)}
 event.ID=strings.Repeat("b",64);event.Kind="moderation_appeal_accepted"
 if err=p.Ingest(ctx,"moderation",event);err!=nil{t.Fatal(err)}
 if n,err=p.Count(ctx,a);err!=nil||n!=1{t.Fatal(n,err)}
}
func TestModerationEventScope(t *testing.T){
 key:=strings.Repeat("ab",32);keys,err:=serviceauth.Parse(`{"moderation":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 s:=&storeFake{};h:=New(s,authFake{},keys)
 event:=notificationkit.Event{ID:strings.Repeat("a",64),Kind:"moderation_warning",Recipient:a,Actor:notificationkit.SystemActor,Resource:c}
 send:=func(event notificationkit.Event,want int){t.Helper();data,_:=json.Marshal(event);r:=httptest.NewRequest("POST","/internal/v1/events",strings.NewReader(string(data)));r.Header.Set("Content-Type","application/json");r.Header.Set(serviceauth.NameHeader,"moderation");r.Header.Set(serviceauth.KeyHeader,key);w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(w.Code,w.Body.String())}}
 send(event,204);event.Actor=b;send(event,400);event.Actor=notificationkit.SystemActor;event.Kind="message";send(event,400)
 if s.events!=1{t.Fatal(s.events)}
}
