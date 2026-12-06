package identity

import (
 "context"
 "database/sql"
 "errors"
 "encoding/hex"
 "os"
 "testing"
 "time"
)

func TestPostgres(t *testing.T){
 dsn:=os.Getenv("IDENTITY_TEST_DATABASE_URL")
 if dsn==""{t.Skip("set IDENTITY_TEST_DATABASE_URL to a disposable test database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db}
 if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=randomBytes(16);if err!=nil{t.Fatal(err)}
 account:=Account{ID:hex.EncodeToString(id),Email:hex.EncodeToString(id)+"@example.com"}
 c:=Credential{Account:account,Salt:make([]byte,16),Hash:make([]byte,32),Iterations:iterations}
 if err=p.Create(ctx,c);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM accounts WHERE id=$1",account.ID)
 if err=p.Create(ctx,c);!errors.Is(err,ErrConflict){t.Fatalf("duplicate: %v",err)}
 stored,err:=p.Credential(ctx,account.Email);if err!=nil||stored.ID!=account.ID{t.Fatalf("credential: %v",err)}
 hash,err:=randomBytes(32);if err!=nil{t.Fatal(err)}
 if err=p.CreateSession(ctx,hash,account.ID,stored.Version,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 a,err:=p.Session(ctx,hash);if err!=nil||a.ID!=account.ID{t.Fatalf("session: %v",err)}
 if err=p.Revoke(ctx,hash);err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,hash);!errors.Is(err,ErrMissing){t.Fatalf("revocation: %v",err)}
 hash2,err:=randomBytes(32);if err!=nil{t.Fatal(err)}
 if err=p.CreateSession(ctx,hash,account.ID,stored.Version,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 if err=p.CreateSession(ctx,hash2,account.ID,stored.Version,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 if err=p.RevokeAll(ctx,hash);err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,hash2);!errors.Is(err,ErrMissing){t.Fatalf("all sessions: %v",err)}
 if err=p.CreateSession(ctx,hash,account.ID,stored.Version,time.Now().Add(-time.Hour));err!=nil{t.Fatal(err)}
 if n,err:=p.PurgeExpired(ctx);err!=nil||n<1{t.Fatalf("purge: %d %v",n,err)}
 if err=p.RevokeAll(ctx,hash);!errors.Is(err,ErrMissing){t.Fatalf("expired session: %v",err)}
 verify,err:=randomBytes(32);if err!=nil{t.Fatal(err)}
 if err=p.IssueAction(ctx,account.Email,"reset",verify,time.Now().Add(time.Hour));!errors.Is(err,ErrMissing){t.Fatalf("unverified reset: %v",err)}
 if err=p.IssueAction(ctx,account.Email,"verify",verify,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 if err=p.ConsumeAction(ctx,"verify",verify,Credential{});err!=nil{t.Fatal(err)}
 if err=p.ConsumeAction(ctx,"verify",verify,Credential{});!errors.Is(err,ErrMissing){t.Fatalf("verify replay: %v",err)}
 verified,err:=p.Credential(ctx,account.Email);if err!=nil||!verified.EmailVerified{t.Fatalf("verification: %v",err)}
 if err=p.CreateSession(ctx,hash,account.ID,stored.Version,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 reset,err:=randomBytes(32);if err!=nil{t.Fatal(err)}
 if err=p.IssueAction(ctx,account.Email,"reset",reset,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 if err=p.ConsumeAction(ctx,"reset",reset,c);err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,hash);!errors.Is(err,ErrMissing){t.Fatalf("old session survives: %v",err)}
 if err=p.CreateSession(ctx,hash,account.ID,stored.Version,time.Now().Add(time.Hour));!errors.Is(err,ErrMissing){t.Fatalf("old credentials allowed: %v",err)}
 if err=p.ConsumeAction(ctx,"reset",reset,c);!errors.Is(err,ErrMissing){t.Fatalf("reset replay: %v",err)}
}
