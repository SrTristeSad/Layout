package users

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"
)
func TestPostgresProfiles(t *testing.T){
 dsn:=os.Getenv("USERS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM profiles WHERE account_id IN ($1,$2)",owner,other)
 v:=Profile{AccountID:owner,Username:"test_name",DisplayName:"Test",Visibility:"private"}
 if _,err=p.Create(ctx,v);err!=nil{t.Fatal(err)}
 dupe:=v;dupe.AccountID=other
 if _,err=p.Create(ctx,dupe);!errors.Is(err,ErrConflict){t.Fatalf("duplicate: %v",err)}
 if _,err=p.Visible(ctx,other,v.Username);!errors.Is(err,ErrMissing){t.Fatalf("private visible: %v",err)}
 if _,err=p.Visible(ctx,owner,v.Username);err!=nil{t.Fatal(err)}
 v.Visibility="public";if _,err=p.Update(ctx,v);err!=nil{t.Fatal(err)}
 if _,err=p.Visible(ctx,other,v.Username);err!=nil{t.Fatal(err)}
 dupe.Username="testxname";dupe.Visibility="public"
 if _,err=p.Create(ctx,dupe);err!=nil{t.Fatal(err)}
 list,err:=p.Search(ctx,"test_","",10)
 if err!=nil||len(list)!=1||list[0].Username!=v.Username{t.Fatalf("literal underscore search: %+v %v",list,err)}
 list,err=p.Search(ctx,"test",v.Username,10)
 if err!=nil||len(list)!=1||list[0].Username!=dupe.Username{t.Fatalf("cursor: %+v %v",list,err)}
}
