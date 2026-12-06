package moderation

import(
 "context"
 "database/sql"
 "errors"
 "os"
 "strings"
 "testing"
 "time"
 "net/http"
 "net/http/httptest"
 "github.com/SrTristeSad/Layout/packages/notificationkit"
)
func TestEvidenceRetentionAndDecisionEvents(t *testing.T){
 dsn:=os.Getenv("MODERATION_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db,Notify:true};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM moderation_cases WHERE id=$1",c)
 defer db.Exec("DELETE FROM moderation_audit WHERE case_id=$1",c)
 defer db.Exec("DELETE FROM notification_outbox WHERE resource_id=$1",c)
 draft:=Case{ID:c,Reporter:a,TargetType:"post",Target:e,Subject:b,Category:"spam"}
 snap:=Snapshot{ID:e,Author:b,Body:"original text",Updated:time.Now().UTC().Truncate(time.Microsecond)}
 wrong:=snap;wrong.Author=a
 if _,err=p.CreateWithEvidence(ctx,draft,&wrong);!errors.Is(err,ErrState){t.Fatal("wrong author",err)}
 if _,err=p.CreateWithEvidence(ctx,draft,&snap);err!=nil{t.Fatal(err)}
 if _,err=p.Evidence(ctx,c,d);!errors.Is(err,ErrForbidden){t.Fatal("unassigned read",err)}
 if _,err=p.Change(ctx,c,d,"claim","");err!=nil{t.Fatal(err)}
 for _,actor:=range []string{a,b,e}{if _,err=p.Evidence(ctx,c,actor);!errors.Is(err,ErrForbidden){t.Fatal(actor,err)}}
 v,err:=p.Evidence(ctx,c,d);if err!=nil||v.Body!=snap.Body||!v.PostUpdated.Equal(snap.Updated)||v.Expires.Sub(v.Captured)<89*24*time.Hour{t.Fatal(v,err)}
 if _,err=p.Change(ctx,c,d,"warn","reviewed");err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,b,"appeal","please review");err!=nil{t.Fatal(err)}
 if _,err=p.Evidence(ctx,c,e);err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,e,"accept_appeal","reversed");err!=nil{t.Fatal(err)}
 events,err:=(notificationkit.Outbox{DB:db}).Claim(ctx);if err!=nil{t.Fatal(err)}
 want:=map[string]string{"moderation_warning":b,"moderation_report_resolved":a,"moderation_appeal_accepted":b}
 n:=0;for _,event:=range events{if event.Resource!=c{continue};n++;if !event.Valid("moderation")||event.Actor!=notificationkit.SystemActor||want[event.Kind]!=event.Recipient{t.Fatal(event)};delete(want,event.Kind)}
 if n!=3||len(want)!=0{t.Fatal(n,want)}
 entries,err:=p.Audit(ctx,c,0,50);if err!=nil{t.Fatal(err)}
 reads:=0;for _,entry:=range entries{if entry.Action=="read_evidence"{reads++;if entry.Note!=""{t.Fatal("body in audit")}}};if reads!=2{t.Fatal(reads)}
 if _,err=db.ExecContext(ctx,"UPDATE case_evidence SET expires_at=now()-interval '1 second' WHERE case_id=$1",c);err!=nil{t.Fatal(err)}
 if _,err=p.Evidence(ctx,c,d);!errors.Is(err,ErrMissing){t.Fatal("expired read",err)}
 removed,err:=p.PurgeEvidence(ctx);if err!=nil||removed!=1{t.Fatal(removed,err)}
 if _,err=p.Get(ctx,c);err!=nil{t.Fatal("case removed",err)}
}
func TestSnapshotUsesReporterAccess(t *testing.T){
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer reporter"{w.WriteHeader(404);return}
  _,_=w.Write([]byte(`{"id":"`+c+`","author_id":"`+b+`","body":"original","updated_at":"2026-01-01T00:00:00Z"}`))
 }));defer srv.Close()
 client,err:=NewPostClient(srv.URL);if err!=nil{t.Fatal(err)}
 s,err:=client.Snapshot(context.Background(),c,"Bearer reporter");if err!=nil||s.Body!="original"||!s.Valid(){t.Fatal(s,err)}
 if _,err=client.Snapshot(context.Background(),c,"Bearer stranger");!errors.Is(err,ErrTargetMissing){t.Fatal(err)}
 s.Body=strings.Repeat("x",5001);if s.Valid(){t.Fatal("oversize evidence")}
}
