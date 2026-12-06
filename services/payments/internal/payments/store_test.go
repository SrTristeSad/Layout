package payments

import(
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "os"
 "sync"
 "testing"
 "time"
)
func testID(t *testing.T)string{
 t.Helper();var raw [16]byte;if _,err:=rand.Read(raw[:]);err!=nil{t.Fatal(err)};return hex.EncodeToString(raw[:])
}
func TestPostgresCreditLedger(t *testing.T){
 dsn:=os.Getenv("PAYMENTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close();db.SetMaxOpenConns(8)
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 admin,a,b,c:=testID(t),testID(t),testID(t),testID(t)
 balance:=func(id string,want int64){t.Helper();v,e:=p.Balance(ctx,id);if e!=nil||v!=want{t.Fatal(id,v,want,e)}}
 balance(a,0)
 grant:=Command{Actor:admin,Request:testID(t),Kind:"grant",Debit:Treasury,Credit:a,Amount:100,Reason:"test seed"}
 first,err:=p.Apply(ctx,grant);if err!=nil{t.Fatal(err)}
 retry,err:=p.Apply(ctx,grant);if err!=nil||first.Seq!=retry.Seq||first.Command!=retry.Command{t.Fatal(first,retry,err)}
 changed:=grant;changed.Amount++
 if _,err=p.Apply(ctx,changed);!errors.Is(err,ErrConflict){t.Fatal("changed replay",err)}
 balance(a,100)
 transfer:=Command{Actor:a,Request:testID(t),Kind:"transfer",Debit:a,Credit:b,Amount:50}
 // Concurrent identical requests must produce exactly one ledger entry.
 var wg sync.WaitGroup;results:=make(chan Entry,8);errs:=make(chan error,8)
 for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();v,e:=p.Apply(ctx,transfer);results<-v;errs<-e}()}
 wg.Wait();close(results);close(errs)
 for e:=range errs{if e!=nil{t.Fatal(e)}}
 var seq int64;for v:=range results{if seq==0{seq=v.Seq};if v.Seq!=seq{t.Fatal("duplicate debit")}}
 balance(a,50);balance(b,50)
 // Independent requests compete for a limited balance.
 cmds:=[]Command{};for i:=0;i<10;i++{cmds=append(cmds,Command{Actor:a,Request:testID(t),Kind:"transfer",Debit:a,Credit:c,Amount:10})}
 errs=make(chan error,len(cmds))
 for _,cmd:=range cmds{wg.Add(1);go func(cmd Command){defer wg.Done();_,e:=p.Apply(ctx,cmd);errs<-e}(cmd)}
 wg.Wait();close(errs)
 success,insufficient:=0,0
 for e:=range errs{if e==nil{success++}else if errors.Is(e,ErrInsufficient){insufficient++}else{t.Fatal(e)}}
 if success!=5||insufficient!=5{t.Fatal(success,insufficient)}
 balance(a,0);balance(c,50)
 revoke:=Command{Actor:admin,Request:testID(t),Kind:"revoke",Debit:b,Credit:Treasury,Amount:20,Reason:"test adjustment"}
 if _,err=p.Apply(ctx,revoke);err!=nil{t.Fatal(err)}
 balance(b,30)
 bad:=revoke;bad.Request=testID(t);bad.Amount=31
 if _,err=p.Apply(ctx,bad);!errors.Is(err,ErrInsufficient){t.Fatal(err)}
 balance(b,30)
 var rows int;if err=db.QueryRowContext(ctx,"SELECT count(*) FROM credit_ledger WHERE actor_id=$1 AND request_id=$2",bad.Actor,bad.Request).Scan(&rows);err!=nil||rows!=0{t.Fatal("failed write retained",rows,err)}
 // Reconcile stored balances with independent ledger sums.
 for _,id:=range []string{a,b,c}{
  var derived int64
  if err=db.QueryRowContext(ctx,"SELECT COALESCE(sum(CASE WHEN credit_id=$1 THEN amount ELSE -amount END),0) FROM credit_ledger WHERE debit_id=$1 OR credit_id=$1",id).Scan(&derived);err!=nil{t.Fatal(err)}
  balance(id,derived)
 }
 items,err:=p.History(ctx,b,0,10);if err!=nil||len(items)!=2||items[0].Delta!=-20||items[0].Counterparty!=""||items[1].Delta!=50||items[1].Counterparty!=a{t.Fatal(items,err)}
 older,err:=p.History(ctx,b,items[0].Seq,10);if err!=nil||len(older)!=1||older[0].Seq!=items[1].Seq{t.Fatal(older,err)}
 if _,err=db.ExecContext(ctx,"UPDATE credit_ledger SET amount=1 WHERE seq=$1",first.Seq);err==nil{t.Fatal("ledger mutation accepted")}
 if _,err=db.ExecContext(ctx,"DELETE FROM credit_ledger WHERE seq=$1",first.Seq);err==nil{t.Fatal("ledger deletion accepted")}
 // Capacity guard: seed a dedicated boundary fixture without touching
 // the actual ledger scenarios above.
 capID:=testID(t)
 if _,err=db.ExecContext(ctx,"INSERT INTO credit_wallets(account_id,balance) VALUES($1,$2)",capID,MaxBalance);err!=nil{t.Fatal(err)}
 capGrant:=grant;capGrant.Request=testID(t);capGrant.Credit=capID;capGrant.Amount=1
 if _,err=p.Apply(ctx,capGrant);!errors.Is(err,ErrCapacity){t.Fatal("capacity",err)}
 balance(capID,MaxBalance)
 if _,err=db.ExecContext(ctx,"DELETE FROM credit_wallets WHERE account_id=$1",capID);err!=nil{t.Fatal(err)}
}
