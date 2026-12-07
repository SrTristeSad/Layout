package payments

import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "os"
 "strings"
 "sync"
 "testing"
 "time"
)
func TestPostgresCatalog(t *testing.T){
 dsn:=os.Getenv("PAYMENTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close();db.SetMaxOpenConns(8)
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 admin,buyer,creator,stranger:=testID(t),testID(t),testID(t),testID(t)
 content:=Product{ID:testID(t),Creator:creator,Kind:"content",Title:"Article",Content:"private text",Price:30}
 sub:=Product{ID:testID(t),Creator:creator,Kind:"subscription",Title:"Plan",Content:"members text",Price:10,Duration:30}
 for _,v:=range []Product{content,sub}{
  out,e:=p.CreateProduct(ctx,v);if e!=nil||!out.Active{t.Fatal(out,e)}
  raw,_:=json.Marshal(out);if strings.Contains(string(raw),v.Content){t.Fatal("catalog leaked content")}
 }
 if _,err=p.Access(ctx,content.ID,buyer);!errors.Is(err,ErrMissing){t.Fatal("unpaid access",err)}
 if _,err=p.Access(ctx,content.ID,creator);err!=nil{t.Fatal(err)}
 if _,err=p.Buy(ctx,buyer,content.ID,testID(t),30);!errors.Is(err,ErrInsufficient){t.Fatal("unfunded",err)}
 if _,err=p.Apply(ctx,Command{Actor:admin,Request:testID(t),Kind:"grant",Debit:Treasury,Credit:buyer,Amount:100,Reason:"seed"});err!=nil{t.Fatal(err)}
 request:=testID(t)
 if _,err=p.Buy(ctx,buyer,content.ID,request,31);!errors.Is(err,ErrConflict){t.Fatal("wrong price",err)}
 if _,err=p.Buy(ctx,creator,content.ID,testID(t),30);!errors.Is(err,ErrInvalid){t.Fatal("self buy",err)}
 // Concurrent identical purchases must create one receipt and one debit.
 var wg sync.WaitGroup;receipts:=make(chan Purchase,6);errs:=make(chan error,6)
 for i:=0;i<6;i++{wg.Add(1);go func(){defer wg.Done();v,e:=p.Buy(ctx,buyer,content.ID,request,30);receipts<-v;errs<-e}()}
 wg.Wait();close(receipts);close(errs)
 for e:=range errs{if e!=nil{t.Fatal(e)}}
 var first Purchase
 for v:=range receipts{if first.Seq==0{first=v};if v.Seq!=first.Seq||v.ExpiresAt!=nil{t.Fatal(v)}}
 if _,err=p.Buy(ctx,buyer,content.ID,testID(t),30);!errors.Is(err,ErrOwned){t.Fatal("double purchase",err)}
 if _,err=p.Buy(ctx,buyer,sub.ID,request,10);!errors.Is(err,ErrConflict){t.Fatal("cross-product key",err)}
 if _,err=p.Apply(ctx,Command{Actor:buyer,Request:request,Kind:"transfer",Debit:buyer,Credit:creator,Amount:30});!errors.Is(err,ErrConflict){t.Fatal("cross-operation key",err)}
 if v,e:=p.Access(ctx,content.ID,buyer);e!=nil||v.Content!=content.Content{t.Fatal(v,e)}
 if _,err=p.Access(ctx,content.ID,stranger);!errors.Is(err,ErrMissing){t.Fatal(err)}
 if _,err=p.SetActive(ctx,content.ID,stranger,false);!errors.Is(err,ErrMissing){t.Fatal(err)}
 if _,err=p.SetActive(ctx,content.ID,creator,false);err!=nil{t.Fatal(err)}
 if _,err=p.Buy(ctx,stranger,content.ID,testID(t),30);!errors.Is(err,ErrUnavailable){t.Fatal(err)}
 if _,err=p.Access(ctx,content.ID,buyer);err!=nil{t.Fatal("deactivation revoked access",err)}
 if v,e:=p.Buy(ctx,buyer,content.ID,request,30);e!=nil||v.Seq!=first.Seq{t.Fatal("retry after delisting",v,e)}
 one,err:=p.Buy(ctx,buyer,sub.ID,testID(t),10);if err!=nil||one.ExpiresAt==nil{t.Fatal(one,err)}
 two,err:=p.Buy(ctx,buyer,sub.ID,testID(t),10);if err!=nil||two.ExpiresAt==nil||two.ExpiresAt.Sub(*one.ExpiresAt)!=30*24*time.Hour{t.Fatal(two,err)}
 if _,err=p.Access(ctx,sub.ID,buyer);err!=nil{t.Fatal(err)}
 if _,err=db.ExecContext(ctx,"UPDATE product_entitlements SET expires_at=now()-interval '1 second' WHERE buyer_id=$1 AND product_id=$2",buyer,sub.ID);err!=nil{t.Fatal(err)}
 if _,err=p.Access(ctx,sub.ID,buyer);!errors.Is(err,ErrMissing){t.Fatal("expired entitlement",err)}
 three,err:=p.Buy(ctx,buyer,sub.ID,testID(t),10);if err!=nil||three.ExpiresAt==nil||!three.ExpiresAt.After(time.Now()){t.Fatal(three,err)}
 if _,err=p.Access(ctx,sub.ID,buyer);err!=nil{t.Fatal(err)}
 if n,e:=p.Balance(ctx,buyer);e!=nil||n!=40{t.Fatal(n,e)}
 if n,e:=p.Balance(ctx,creator);e!=nil||n!=60{t.Fatal(n,e)}
 purchases,err:=p.Purchases(ctx,buyer,0,50);if err!=nil||len(purchases)!=4{t.Fatal(purchases,err)}
 if v,e:=p.Purchases(ctx,stranger,0,50);e!=nil||len(v)!=0{t.Fatal(v,e)}
}
