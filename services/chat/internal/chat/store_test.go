package chat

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
func TestPostgresChat(t *testing.T){
 dsn:=os.Getenv("CHAT_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM conversations WHERE low_id=$1 AND high_id=$2",a,b)
 id,err:=newID();if err!=nil{t.Fatal(err)}
 v,err:=p.Create(ctx,id,a,b);if err!=nil||v.PeerID!=b{t.Fatal(v,err)}
 another,err:=newID();if err!=nil{t.Fatal(err)}
 other,err:=p.Create(ctx,another,b,a);if err!=nil||other.ID!=v.ID||other.PeerID!=a{t.Fatal(other,err)}
 if _,err=p.Get(ctx,v.ID,c);!errors.Is(err,ErrMissing){t.Fatal("outsider read",err)}
 if _,err=p.History(ctx,v.ID,c,0,10);!errors.Is(err,ErrMissing){t.Fatal("outsider history",err)}
 if _,err=p.Send(ctx,v.ID,c,a,"bad");!errors.Is(err,ErrMissing){t.Fatal("outsider send",err)}
 first,err:=p.Send(ctx,v.ID,a,a,"hello");if err!=nil||first.Seq!=1{t.Fatal(first,err)}
 duplicate,err:=p.Send(ctx,v.ID,a,a,"hello");if err!=nil||duplicate.Seq!=1{t.Fatal(duplicate,err)}
 if _,err=p.Send(ctx,v.ID,a,a,"changed");!errors.Is(err,ErrConflict){t.Fatal("conflicting retry",err)}
 // Concurrent distinct sends must receive consecutive sequence numbers.
 var wg sync.WaitGroup
 for _,sender:=range []string{a,b}{
  wg.Add(1);go func(sender string){defer wg.Done();if _,e:=p.Send(ctx,v.ID,sender,b,"concurrent");e!=nil{t.Error(e)}}(sender)
 }
 wg.Wait()
 history,err:=p.History(ctx,v.ID,b,0,2);if err!=nil||len(history)!=2||history[0].Seq!=3||history[1].Seq!=2{t.Fatal(history,err)}
 older,err:=p.History(ctx,v.ID,a,2,2);if err!=nil||len(older)!=1||older[0].Seq!=1{t.Fatal(older,err)}
 if _,err=p.Read(ctx,v.ID,c,2);!errors.Is(err,ErrMissing){t.Fatal("outsider receipt",err)}
 if _,err=p.Read(ctx,v.ID,b,4);!errors.Is(err,ErrRead){t.Fatal("future receipt",err)}
 if _,err=p.Read(ctx,v.ID,b,3);err!=nil{t.Fatal(err)}
 if _,err=p.Read(ctx,v.ID,b,1);err!=nil{t.Fatal(err)}
 v,err=p.Get(ctx,v.ID,a);if err!=nil||v.LastSeq!=3||v.PeerReadSeq!=3||v.ReadSeq!=0{t.Fatal(v,err)}
 syncPage,err:=p.Sync(ctx,v.ID,a,0,2);if err!=nil||len(syncPage.Items)!=2||syncPage.Items[0].Seq!=1||syncPage.NextSeq!=2||!syncPage.HasMore{t.Fatal("sync first",syncPage,err)}
 syncPage,err=p.Sync(ctx,v.ID,a,2,2);if err!=nil||len(syncPage.Items)!=1||syncPage.NextSeq!=3||syncPage.HasMore{t.Fatal("sync next",syncPage,err)}
 if _,err=p.Sync(ctx,v.ID,c,0,2);!errors.Is(err,ErrMissing){t.Fatal("outsider sync",err)}
 if _,err=p.Sync(ctx,v.ID,a,4,2);!errors.Is(err,ErrRead){t.Fatal("future sync",err)}
 items,err:=p.List(ctx,c,"",10);if err!=nil||len(items)!=0{t.Fatal(items,err)}
}
