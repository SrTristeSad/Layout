package moderation

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"
)
type fakeEnforcer struct{commands []Command;fail bool}
func(f *fakeEnforcer) Apply(_ context.Context,c Command)(string,error){
 f.commands=append(f.commands,c);if f.fail{return "",ErrState};return "applied",nil
}
func TestPostgresEnforcement(t *testing.T){
 dsn:=os.Getenv("MODERATION_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM moderation_cases WHERE id=$1",c)
 defer db.Exec("DELETE FROM moderation_audit WHERE case_id=$1",c)
 defer db.Exec("DELETE FROM case_enforcement WHERE case_id=$1",c)
 if _,err=p.Create(ctx,Case{ID:c,Reporter:a,Subject:b,TargetType:"post",Target:e,Category:"spam"});err!=nil{t.Fatal(err)}
 if _,err=p.SetEnforcement(ctx,c,d,"early",true,false);!errors.Is(err,ErrState){t.Fatal(err)}
 if _,err=p.Change(ctx,c,d,"claim","");err!=nil{t.Fatal(err)}
 if _,err=p.Requeue(ctx,c,a,"conflict");!errors.Is(err,ErrForbidden){t.Fatal(err)}
 if _,err=p.Requeue(ctx,c,e,"staff unavailable");err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,d,"claim","");err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,d,"warn","reviewed");err!=nil{t.Fatal(err)}
 if _,err=p.SetEnforcement(ctx,c,e,"not assigned",true,true);!errors.Is(err,ErrForbidden){t.Fatal(err)}
 v,err:=p.SetEnforcement(ctx,c,d,"hide",true,false);if err!=nil||v.Version!=1||!v.Active||v.Outcome!="pending"{t.Fatal(v,err)}
 retry,err:=p.SetEnforcement(ctx,c,d,"hide",true,false);if err!=nil||retry.Version!=1{t.Fatal(retry,err)}
 if _,err=p.SetEnforcement(ctx,c,e,"restore",false,false);!errors.Is(err,ErrForbidden){t.Fatal(err)}
 pub:=&fakeEnforcer{fail:true}
 if err=p.Deliver(ctx,pub);err!=nil||len(pub.commands)!=1{t.Fatal(pub.commands,err)}
 if err=p.Deliver(ctx,pub);err!=nil||len(pub.commands)!=1{t.Fatal("lease ignored",err)}
 if _,err=db.ExecContext(ctx,"UPDATE case_enforcement SET next_attempt=now() WHERE case_id=$1",c);err!=nil{t.Fatal(err)}
 pub.fail=false
 if err=p.Deliver(ctx,pub);err!=nil||len(pub.commands)!=2||pub.commands[0]!=pub.commands[1]{t.Fatal(pub.commands,err)}
 v,err=p.Enforcement(ctx,c);if err!=nil||v.Outcome!="applied"||v.AppliedVersion!=1{t.Fatal(v,err)}
 if _,err=p.Change(ctx,c,b,"appeal","review");err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,e,"accept_appeal","reversed");err!=nil{t.Fatal(err)}
 v,err=p.Enforcement(ctx,c);if err!=nil||v.Active||v.Version!=2||v.Outcome!="pending"||v.AppliedVersion!=1{t.Fatal(v,err)}
 if err=p.Deliver(ctx,pub);err!=nil||len(pub.commands)!=3||pub.commands[2].Active{t.Fatal(pub.commands,err)}
 v,err=p.Enforcement(ctx,c);if err!=nil||v.AppliedVersion!=2||v.Outcome!="applied"{t.Fatal(v,err)}
 if _,err=p.SetEnforcement(ctx,c,d,"again",true,false);!errors.Is(err,ErrState){t.Fatal(err)}
}

func TestPostgresTimedAccountEnforcement(t *testing.T){
 dsn:=os.Getenv("MODERATION_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM moderation_cases WHERE id=$1",c)
 defer db.Exec("DELETE FROM moderation_audit WHERE case_id=$1",c)
 defer db.Exec("DELETE FROM case_enforcement WHERE case_id=$1",c)
 if _,err=p.Create(ctx,Case{ID:c,Reporter:a,Subject:b,TargetType:"account",Target:b,Category:"harassment"});err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,d,"claim","");err!=nil{t.Fatal(err)}
 if _,err=p.Change(ctx,c,d,"warn","reviewed");err!=nil{t.Fatal(err)}
 duration:=int64(3600)
 if _,err=p.SetTimedEnforcement(ctx,c,d,"suspend",true,false,&duration);!errors.Is(err,ErrForbidden){t.Fatal("nonadmin suspension",err)}
 invalid:=int64(0)
 if _,err=p.SetTimedEnforcement(ctx,c,d,"suspend",true,true,&invalid);!errors.Is(err,ErrState){t.Fatal(err)}
 v,err:=p.SetTimedEnforcement(ctx,c,d,"suspend",true,true,&duration)
 if err!=nil||v.ExpiresAt==nil||!v.ExpiresAt.After(time.Now())||v.Version!=1{t.Fatal(v,err)}
 repeated,err:=p.SetTimedEnforcement(ctx,c,d,"suspend",true,true,&duration);if err!=nil||repeated.Version!=1||!repeated.ExpiresAt.Equal(*v.ExpiresAt){t.Fatal(repeated,err)}
 pub:=&fakeEnforcer{}
 if err=p.Deliver(ctx,pub);err!=nil||len(pub.commands)!=1{t.Fatal(pub.commands,err)}
 cmd:=pub.commands[0];if cmd.TargetType!="account"||cmd.PostID!=b||cmd.Subject!=b||cmd.ExpiresAt==nil||!cmd.ExpiresAt.Equal(*v.ExpiresAt){t.Fatal(cmd)}
 if _,err=p.SetTimedEnforcement(ctx,c,d,"own reversal",false,true,nil);!errors.Is(err,ErrForbidden){t.Fatal(err)}
 v,err=p.SetTimedEnforcement(ctx,c,e,"restore",false,true,nil);if err!=nil||v.Active||v.Version!=2{t.Fatal(v,err)}
 if err=p.Deliver(ctx,pub);err!=nil||len(pub.commands)!=2||pub.commands[1].Active{t.Fatal(pub.commands,err)}
}
