package moderation

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "sync"
 "testing"
 "time"
)
const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"
const c="22112233445566778899aabbccddeeff"
const d="33112233445566778899aabbccddeeff"
const e="44112233445566778899aabbccddeeff"
func TestPostgresCases(t *testing.T){
 dsn:=os.Getenv("MODERATION_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM moderation_cases WHERE id IN ($1,$2)",c,d)
 defer db.Exec("DELETE FROM moderation_audit WHERE case_id IN ($1,$2)",c,d)
 v,err:=p.Create(ctx,Case{ID:c,Reporter:a,TargetType:"account",Target:b,Subject:b,Category:"spam",Description:"report"});if err!=nil||v.Status!="open"{t.Fatal(v,err)}
 if _,err=p.Create(ctx,Case{ID:d,Reporter:a,TargetType:"account",Target:b,Subject:b,Category:"spam"});!errors.Is(err,ErrState){t.Fatal("duplicate",err)}
 if _,err=p.Change(ctx,c,a,"claim","");!errors.Is(err,ErrForbidden){t.Fatal("reporter claim",err)}
 if _,err=p.Change(ctx,c,b,"claim","");!errors.Is(err,ErrForbidden){t.Fatal("subject claim",err)}
 var wg sync.WaitGroup
 results:=make(chan error,2)
 for _,actor:=range []string{d,e}{wg.Add(1);go func(actor string){defer wg.Done();_,err:=p.Change(ctx,c,actor,"claim","");results<-err}(actor)}
 wg.Wait();close(results)
 success:=0;for err:=range results{if err==nil{success++}else if !errors.Is(err,ErrState){t.Fatal(err)}}
 if success!=1{t.Fatal("concurrent claim",success)}
 v,err=p.Get(ctx,c);if err!=nil||v.Status!="assigned"{t.Fatal(v,err)}
 owner:=v.Assignee;other:=d;if owner==d{other=e}
 if _,err=p.Change(ctx,c,other,"warn","wrong reviewer");!errors.Is(err,ErrForbidden){t.Fatal(err)}
 if _,err=p.Change(ctx,c,owner,"release","");err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,owner,"claim","");err!=nil{t.Fatal(err)}
 v,err=p.Change(ctx,c,owner,"warn","reviewed");if err!=nil||v.Status!="warned"{t.Fatal(v,err)}
 if _,err=p.Change(ctx,c,a,"appeal","not mine");!errors.Is(err,ErrMissing){t.Fatal(err)}
 v,err=p.Change(ctx,c,b,"appeal","please review");if err!=nil||v.AppealStatus!="pending"{t.Fatal(v,err)}
 if _,err=p.Change(ctx,c,b,"appeal","again");!errors.Is(err,ErrState){t.Fatal(err)}
 if _,err=p.Change(ctx,c,owner,"accept_appeal","own decision");!errors.Is(err,ErrForbidden){t.Fatal(err)}
 pending,err:=p.List(ctx,other,"appeals","",10);if err!=nil||len(pending)!=1{t.Fatal(pending,err)}
 v,err=p.Change(ctx,c,other,"accept_appeal","reversed");if err!=nil||v.AppealStatus!="accepted"||warning(v).Active{t.Fatal(v,err)}
 entries,err:=p.Audit(ctx,c,0,50);if err!=nil||len(entries)!=7||entries[0].Action!="accept_appeal"{t.Fatal(entries,err)}
 mine,err:=p.List(ctx,b,"warnings","",10);if err!=nil||len(mine)!=1{t.Fatal(mine,err)}
 if _,err=p.Create(ctx,Case{ID:d,Reporter:a,TargetType:"account",Target:b,Subject:b,Category:"spam"});err!=nil{t.Fatal("resolved case blocked future report",err)}
}
