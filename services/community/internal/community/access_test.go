package community

import (
 "context"
 "database/sql"
 "errors"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/communityclient"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func TestCommunityAccessAndBan(t *testing.T){
 dsn:=os.Getenv("COMMUNITY_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 if _,err=p.Create(ctx,Community{ID:id,OwnerID:a,Kind:"page",Name:"official",Visibility:"public"});err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM communities WHERE id=$1",id)
 check:=func(actor string,read,interact,publish bool){
  t.Helper();v,e:=p.Access(ctx,id,actor);if e!=nil||v.Read!=read||v.Interact!=interact||v.Publish!=publish||v.Kind!="page"{t.Fatal(v,e)}
 }
 check(a,true,true,true);check(b,true,false,false)
 if _,err=p.Join(ctx,id,b);err!=nil{t.Fatal(err)}
 check(b,true,true,false)
 if err=p.Change(ctx,id,a,b,"admin");err!=nil{t.Fatal(err)}
 check(b,true,true,true)
 if err=p.Change(ctx,id,a,b,"ban");err!=nil{t.Fatal(err)}
 check(b,false,false,false)
 if _,err=p.Join(ctx,id,b);!errors.Is(err,ErrForbidden){t.Fatal("ban bypass",err)}
 if err=p.Leave(ctx,id,b);!errors.Is(err,ErrForbidden){t.Fatal("ban removal",err)}
 if _,err=p.Get(ctx,id,b);!errors.Is(err,ErrMissing){t.Fatal("banned metadata",err)}
 if list,e:=p.Members(ctx,id,a,"",10,false);e!=nil||len(list)!=1{t.Fatal(list,e)}
 if list,e:=p.Bans(ctx,id,a,"",10);e!=nil||len(list)!=1||list[0].AccountID!=b{t.Fatal(list,e)}
 key:=strings.Repeat("ab",32);keys,err:=serviceauth.Parse(`{"posts":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 srv:=httptest.NewServer(NewWithServices(p,authFake{},keys));defer srv.Close()
 client,err:=communityclient.New(srv.URL,key);if err!=nil{t.Fatal(err)}
 if v,e:=client.Check(ctx,id,b);e!=nil||v.Read{t.Fatal(v,e)}
 if err=p.Change(ctx,id,a,b,"unban");err!=nil{t.Fatal(err)}
 check(b,true,false,false)
 if _,err=p.Join(ctx,id,b);err!=nil{t.Fatal(err)}
 check(b,true,true,false)
}
