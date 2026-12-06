package community

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "testing"
 "time"
)
func TestCommunityAdministration(t *testing.T){
 dsn:=os.Getenv("COMMUNITY_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 if _,err=p.Create(ctx,Community{ID:id,OwnerID:a,Kind:"group",Name:"admin",Visibility:"public"});err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM communities WHERE id=$1",id)
 if _,err=p.Join(ctx,id,b);err!=nil{t.Fatal(err)}
 if _,err=p.Join(ctx,id,c);err!=nil{t.Fatal(err)}
 if err=p.Transfer(ctx,id,a,b);!errors.Is(err,ErrState){t.Fatal("nonadmin transfer",err)}
 if err=p.Change(ctx,id,a,b,"admin");err!=nil{t.Fatal(err)}
 if _,err=p.SetMedia(ctx,id,b,c,d);!errors.Is(err,ErrForbidden){t.Fatal("nonowner media",err)}
 v,err:=p.SetMedia(ctx,id,a,c,d);if err!=nil||v.AvatarID!=c||v.CoverID!=d{t.Fatal(v,err)}
 if err=p.Change(ctx,id,a,c,"ban");err!=nil{t.Fatal(err)}
 counts,err:=p.Counts(ctx,id,a);if err!=nil||counts.Members!=2||counts.Banned==nil||*counts.Banned!=1{t.Fatal(counts,err)}
 counts,err=p.Counts(ctx,id,d);if err!=nil||counts.Members!=2||counts.Banned!=nil||counts.Pending!=nil{t.Fatal(counts,err)}
 if err=p.Transfer(ctx,id,a,b);err!=nil{t.Fatal(err)}
 v,err=p.Get(ctx,id,b);if err!=nil||v.OwnerID!=b||v.Role!="owner"||v.AvatarID!=""||v.CoverID!=""{t.Fatal(v,err)}
 v,err=p.Get(ctx,id,a);if err!=nil||v.Role!="admin"{t.Fatal(v,err)}
 if err=p.Archive(ctx,id,a,true);!errors.Is(err,ErrForbidden){t.Fatal("former owner archive",err)}
 if err=p.Archive(ctx,id,b,true);err!=nil{t.Fatal(err)}
 if _,err=p.Get(ctx,id,b);!errors.Is(err,ErrMissing){t.Fatal("archived read",err)}
 if _,err=p.Join(ctx,id,d);!errors.Is(err,ErrMissing){t.Fatal("archived join",err)}
 access,err:=p.Access(ctx,id,b);if err!=nil||access.Read||access.Interact||access.Publish||access.Moderate{t.Fatal(access,err)}
 if _,err=p.Audit(ctx,id,a,0,50);!errors.Is(err,ErrForbidden){t.Fatal("audit nonowner",err)}
 entries,err:=p.Audit(ctx,id,b,0,50);if err!=nil||len(entries)!=6||entries[0].Action!="archive"{t.Fatal(entries,err)}
 if err=p.Archive(ctx,id,b,false);err!=nil{t.Fatal(err)}
 access,err=p.Access(ctx,id,b);if err!=nil||!access.Read||!access.Moderate{t.Fatal(access,err)}
 entries,err=p.Audit(ctx,id,b,0,1);if err!=nil||len(entries)!=1||entries[0].Action!="restore"{t.Fatal(entries,err)}
}
