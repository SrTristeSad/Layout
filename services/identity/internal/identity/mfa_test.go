package identity

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "os"
 "testing"
 "time"
)

func TestTOTP(t *testing.T){
 secret:=[]byte("12345678901234567890")
 // RFC 6238 SHA-1 test vector at Unix time 59, truncated to six digits.
 if code:=totp(secret,1);code!="287082"{t.Fatalf("unexpected %s",code)}
 if step,ok:=matchTOTP(secret,"287082",time.Unix(59,0),-1);!ok||step!=1{t.Fatal("valid code rejected")}
 if _,ok:=matchTOTP(secret,"287082",time.Unix(59,0),1);ok{t.Fatal("replay accepted")}
}
func TestMFAEncryption(t *testing.T){
 m,err:=NewMFA(base64.StdEncoding.EncodeToString(make([]byte,32)));if err!=nil{t.Fatal(err)}
 secret:=[]byte("12345678901234567890")
 blob,err:=m.seal("a",secret);if err!=nil{t.Fatal(err)}
 raw,err:=m.open("a",blob);if err!=nil||string(raw)!=string(secret){t.Fatal("decrypt failed")}
 if _,err=m.open("b",blob);err==nil{t.Fatal("cross-account decrypt")}
 blob[len(blob)-1]^=1
 if _,err=m.open("a",blob);err==nil{t.Fatal("tampering accepted")}
}
func TestPostgresMFA(t *testing.T){
 dsn:=os.Getenv("IDENTITY_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 idraw,err:=randomBytes(16);if err!=nil{t.Fatal(err)}
 id:=hex.EncodeToString(idraw);c:=Credential{Account:Account{ID:id,Email:id+"@example.com"},Salt:make([]byte,16),Hash:make([]byte,32),Iterations:iterations}
 if err=p.Create(ctx,c);err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM accounts WHERE id=$1",id)
 if _,err=db.ExecContext(ctx,"UPDATE accounts SET email_verified_at=now() WHERE id=$1",id);err!=nil{t.Fatal(err)}
 token:=make([]byte,32);token[0]=1
 expires:=time.Now().Add(time.Hour)
 if err=p.CreateSession(ctx,token,id,1,expires);err!=nil{t.Fatal(err)}
 m,err:=NewMFA(base64.StdEncoding.EncodeToString(make([]byte,32)));if err!=nil{t.Fatal(err)}
 secret:=[]byte("12345678901234567890");blob,err:=m.seal(id,secret);if err!=nil{t.Fatal(err)}
 if err=p.SetupMFA(ctx,token,id,1,blob);err!=nil{t.Fatal(err)}
 step:=time.Now().Unix()/30
 recovery:=make([]byte,16);recovery[0]=7;digest:=sha256.Sum256(recovery)
 if err=p.ConfirmMFA(ctx,token,id,1,m,totp(secret,step),[][]byte{digest[:]});err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,token);!errors.Is(err,ErrMissing){t.Fatalf("old session: %v",err)}
 if err=p.CreateSession(ctx,token,id,2,expires);!errors.Is(err,ErrMissing){t.Fatalf("bypass: %v",err)}
 if err=p.CreateMFASession(ctx,token,id,2,expires,m,"");!errors.Is(err,ErrMFARequired){t.Fatalf("missing code: %v",err)}
 if err=p.CreateMFASession(ctx,token,id,2,expires,nil,"000000");!errors.Is(err,ErrMFAUnavailable){t.Fatalf("missing key: %v",err)}
 if err=p.CreateMFASession(ctx,token,id,2,expires,m,totp(secret,step));!errors.Is(err,ErrMFACode){t.Fatalf("replay: %v",err)}
 if err=p.CreateMFASession(ctx,token,id,2,expires,m,hex.EncodeToString(recovery));err!=nil{t.Fatal(err)}
 other:=make([]byte,32);other[0]=2
 if err=p.CreateMFASession(ctx,other,id,2,expires,m,hex.EncodeToString(recovery));!errors.Is(err,ErrMFACode){t.Fatalf("recovery replay: %v",err)}
 if err=p.DisableMFA(ctx,token,id,2,m,totp(secret,step+1));err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,token);!errors.Is(err,ErrMissing){t.Fatalf("disable did not revoke: %v",err)}
 if err=p.CreateSession(ctx,other,id,3,expires);err!=nil{t.Fatal(err)}
}
