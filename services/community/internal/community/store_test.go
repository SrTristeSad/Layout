package community

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"
)
const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"
const c="22112233445566778899aabbccddeeff"
const d="33112233445566778899aabbccddeeff"
func TestPostgresCommunity(t *testing.T){
 dsn:=os.Getenv("COMMUNITY_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 v,err:=p.Create(ctx,Community{ID:id,OwnerID:a,Kind:"group",Name:"test",Visibility:"private"});if err!=nil||v.Role!="owner"{t.Fatal(v,err)}
 defer db.Exec("DELETE FROM communities WHERE id=$1",id)
 if _,err=p.Get(ctx,id,b);!errors.Is(err,ErrMissing){t.Fatal("private leaked",err)}
 if role,e:=p.Join(ctx,id,b);e!=nil||role!="pending"{t.Fatal(role,e)}
 if _,err=p.Get(ctx,id,b);!errors.Is(err,ErrMissing){t.Fatal("pending access",err)}
 if _,err=p.Members(ctx,id,b,"",10,false);!errors.Is(err,ErrMissing){t.Fatal("pending member list",err)}
 if err=p.Change(ctx,id,b,b,"approve");!errors.Is(err,ErrForbidden){t.Fatal("self approval",err)}
 if requests,e:=p.Members(ctx,id,a,"",10,true);e!=nil||len(requests)!=1||requests[0].AccountID!=b{t.Fatal(requests,e)}
 if err=p.Change(ctx,id,a,b,"approve");err!=nil{t.Fatal(err)}
 if v,e:=p.Get(ctx,id,b);e!=nil||v.Role!="member"{t.Fatal(v,e)}
 if err=p.Change(ctx,id,a,b,"admin");err!=nil{t.Fatal(err)}
 if _,err=p.Update(ctx,id,b,Community{Name:"changed",Visibility:"public"});!errors.Is(err,ErrForbidden){t.Fatal("admin visibility",err)}
 if _,err=p.Update(ctx,id,b,Community{Name:"changed",Visibility:"private"});err!=nil{t.Fatal(err)}
 if role,e:=p.Join(ctx,id,c);e!=nil||role!="pending"{t.Fatal(role,e)}
 if err=p.Change(ctx,id,b,c,"approve");err!=nil{t.Fatal(err)}
 if err=p.Change(ctx,id,b,c,"moderator");!errors.Is(err,ErrForbidden){t.Fatal("admin promoted",err)}
 if err=p.Change(ctx,id,a,c,"moderator");err!=nil{t.Fatal(err)}
 if err=p.Change(ctx,id,c,b,"remove");!errors.Is(err,ErrForbidden){t.Fatal("moderator removed admin",err)}
 if err=p.Change(ctx,id,b,a,"remove");!errors.Is(err,ErrForbidden){t.Fatal("owner removed",err)}
 if err=p.Leave(ctx,id,a);!errors.Is(err,ErrForbidden){t.Fatal("owner left",err)}
 if _,err=p.Update(ctx,id,a,Community{Name:"public",Visibility:"public"});err!=nil{t.Fatal(err)}
 if role,e:=p.Join(ctx,id,d);e!=nil||role!="member"{t.Fatal(role,e)}
 if _,err=p.Members(ctx,id,d,"",10,true);!errors.Is(err,ErrForbidden){t.Fatal("member pending list",err)}
 if err=p.Change(ctx,id,c,d,"remove");err!=nil{t.Fatal(err)}
 if v,e:=p.Get(ctx,id,d);e!=nil||v.Role!="none"{t.Fatal(v,e)}
 if err=p.Leave(ctx,id,b);err!=nil{t.Fatal(err)}
 own,e:=p.List(ctx,b,"",50,true);if e!=nil||len(own)!=0{t.Fatal(own,e)}
}
