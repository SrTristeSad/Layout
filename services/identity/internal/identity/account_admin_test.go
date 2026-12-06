package identity

import (
 "context"
 "crypto/sha256"
 "encoding/base64"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
 "database/sql"
 "encoding/hex"
 "errors"
 "os"
 "testing"
 "time"
)
func TestPostgresAccountAdministration(t *testing.T){
 dsn:=os.Getenv("IDENTITY_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close();db.SetMaxOpenConns(1)
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 raw,err:=randomBytes(8);if err!=nil{t.Fatal(err)}
 schema:="admin_test_"+hex.EncodeToString(raw)
 if _,err=db.ExecContext(ctx,"CREATE SCHEMA "+schema);err!=nil{t.Fatal(err)}
 defer db.Exec("DROP SCHEMA "+schema+" CASCADE")
 if _,err=db.ExecContext(ctx,"SET search_path TO "+schema);err!=nil{t.Fatal(err)}
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 create:=func(email string)(string,[]byte){
  t.Helper();raw,e:=randomBytes(16);if e!=nil{t.Fatal(e)};id:=hex.EncodeToString(raw)
  if e=p.Create(ctx,Credential{Account:Account{ID:id,Email:email},Salt:make([]byte,16),Hash:make([]byte,32),Iterations:iterations});e!=nil{t.Fatal(e)}
  if _,e=db.ExecContext(ctx,"UPDATE accounts SET email_verified_at=now() WHERE id=$1",id);e!=nil{t.Fatal(e)}
  token,e:=randomBytes(32);if e!=nil{t.Fatal(e)}
  if e=p.CreateSession(ctx,token,id,1,time.Now().Add(time.Hour));e!=nil{t.Fatal(e)}
  return id,token
 }
 admin,at:=create("admin@example.com");user,ut:=create("user@example.com");staff,st:=create("staff@example.com")
 if err=p.BootstrapAdmin(ctx,admin);err!=nil{t.Fatal(err)}
 if err=p.ChangeRole(ctx,at,staff,"moderator",true);err!=nil{t.Fatal(err)}
 if _,err=p.AdminAccounts(ctx,ut,"",10);!errors.Is(err,ErrForbidden){t.Fatal("user access",err)}
 if err=p.AdminSetStatus(ctx,st,user,true,"no");!errors.Is(err,ErrForbidden){t.Fatal("moderator suspension",err)}
 if err=p.AdminSetStatus(ctx,at,admin,true,"no");!errors.Is(err,ErrForbidden){t.Fatal("self suspension",err)}
 if err=p.AdminSetStatus(ctx,at,staff,true,"no");!errors.Is(err,ErrForbidden){t.Fatal("staff suspension",err)}
 if err=p.AdminSetStatus(ctx,at,user,true,"policy violation");err!=nil{t.Fatal(err)}
 if err=p.AdminSetStatus(ctx,at,user,true,"retry");err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,ut);!errors.Is(err,ErrMissing){t.Fatal("session not revoked",err)}
 if _,err=p.Access(ctx,ut);!errors.Is(err,ErrMissing){t.Fatal("access not revoked",err)}
 if _,err=p.Credential(ctx,"user@example.com");!errors.Is(err,ErrMissing){t.Fatal("credential accessible",err)}
 if err=p.CreateSession(ctx,ut,user,2,time.Now().Add(time.Hour));!errors.Is(err,ErrMissing){t.Fatal("suspended login",err)}
 if err=p.CreateMFASession(ctx,ut,user,2,time.Now().Add(time.Hour),nil,"");!errors.Is(err,ErrMissing){t.Fatal("suspended MFA login",err)}
 if err=p.ChangeRole(ctx,at,user,"moderator",true);!errors.Is(err,ErrForbidden){t.Fatal("suspended role",err)}
 stats,err:=p.AdminAccountStats(ctx,at);if err!=nil||stats.Total!=3||stats.Active!=2||stats.Suspended!=1||stats.Staff!=2||stats.Verified!=3{t.Fatal(stats,err)}
 items,err:=p.AdminAccounts(ctx,at,"",10);if err!=nil||len(items)!=3{t.Fatal(items,err)}
 found:=false;for _,v:=range items{if v.ID==user&&v.Suspended{found=true}};if !found{t.Fatal("status absent")}
 if err=p.AdminSetStatus(ctx,at,user,false,"reviewed");err!=nil{t.Fatal(err)}
 if _,err=p.Session(ctx,ut);!errors.Is(err,ErrMissing){t.Fatal("old session revived",err)}
 cred,err:=p.Credential(ctx,"user@example.com");if err!=nil||cred.Version!=3{t.Fatal(cred.Version,err)}
 if err=p.CreateSession(ctx,ut,user,cred.Version,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 entries,err:=p.AdminStatusAudit(ctx,at,0,50);if err!=nil||len(entries)!=2||entries[0].Suspended||!entries[1].Suspended{t.Fatal(entries,err)}
 // Distinct case holds must not clear the independent administrator flag.
 yes,no:=true,false
 first:=AccountPenalty{CaseID:"00112233445566778899aabbccddeeff",Subject:user,Actor:admin,Version:1,Active:&yes}
 second:=first;second.CaseID="11112233445566778899aabbccddeeff"
 end:=time.Now().UTC().Truncate(time.Microsecond).Add(time.Hour);second.ExpiresAt=&end
 if err=p.SetAccountPenalty(ctx,user,first);err!=nil{t.Fatal(err)}
 if err=p.SetAccountPenalty(ctx,user,first);err!=nil{t.Fatal("duplicate",err)}
 if err=p.SetAccountPenalty(ctx,user,second);err!=nil{t.Fatal(err)}
 if _,err=p.Access(ctx,ut);!errors.Is(err,ErrMissing){t.Fatal("session not revoked",err)}
 if _,err=p.Credential(ctx,"user@example.com");!errors.Is(err,ErrMissing){t.Fatal("penalized login",err)}
 if err=p.CreateSession(ctx,ut,user,5,time.Now().Add(time.Hour));!errors.Is(err,ErrMissing){t.Fatal("penalized session",err)}
 if err=p.CreateMFASession(ctx,ut,user,5,time.Now().Add(time.Hour),nil,"");!errors.Is(err,ErrMissing){t.Fatal("penalized MFA",err)}
 if err=p.ChangeRole(ctx,at,user,"moderator",true);!errors.Is(err,ErrForbidden){t.Fatal("penalized role",err)}
 if exists,e:=p.AccountExists(ctx,user);e!=nil||exists{t.Fatal("penalized exists",exists,e)}
 // Restricted authentication shares the real password verifier and cannot
 // mint a normal bearer session even with correct credentials.
 password:="test-password-for-appeals"
 salt:=make([]byte,16);digest,err:=derive(password,salt,iterations);if err!=nil{t.Fatal(err)}
 if _,err=db.ExecContext(ctx,"UPDATE accounts SET password_hash=$2 WHERE id=$1",user,digest);err!=nil{t.Fatal(err)}
 key:=strings.Repeat("ab",32);keys,err:=serviceauth.Parse(`{"moderation":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 h:=NewWithServices(p,nil,nil,keys)
 request:=func(method,path,body,token string,internal bool,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  if token!=""{r.Header.Set("Authorization","Bearer "+token)}
  if internal{r.Header.Set(serviceauth.NameHeader,"moderation");r.Header.Set(serviceauth.KeyHeader,key)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())};return w.Body.String()
 }
 login:=`{"email":"user@example.com","password":"`+password+`"}`
 request("POST","login",login,"",false,401)
 request("POST","appeals/login",`{"email":"user@example.com","password":"bad"}`,"",false,401)
 acquire:=func()string{
  t.Helper()
  raw:=request("POST","appeals/login",login,"",false,200)
  var v struct{Token string `json:"access_token"`;Scope string `json:"scope"`}
  if json.Unmarshal([]byte(raw),&v)!=nil||v.Scope!="moderation.appeal"||len(v.Token)!=43{t.Fatal(raw)}
  return v.Token
 }
 token:=acquire()
 request("GET","me","",token,false,401)
 request("POST","session/introspect","",token,true,401)
 request("POST","appeals/introspect","",token,false,403)
 if body:=request("POST","appeals/introspect","",token,true,200);!strings.Contains(body,user)||strings.Contains(body,"account.self"){t.Fatal(body)}
 fresh:=acquire()
 request("POST","appeals/introspect","",token,true,401)
 request("POST","appeals/logout","",fresh,false,204)
 request("POST","appeals/introspect","",fresh,true,401)
 token=acquire()
 hash:=sha256.Sum256([]byte(token))
 if _,err=db.ExecContext(ctx,"UPDATE appeal_sessions SET expires_at=now()-interval '1 second' WHERE token_hash=$1",hash[:]);err!=nil{t.Fatal(err)}
 request("POST","appeals/introspect","",token,true,401)
 // A credential rotation invalidates all restricted sessions, not merely normal ones.
 token=acquire()
 if _,err=db.ExecContext(ctx,"UPDATE accounts SET credential_version=credential_version+1 WHERE id=$1",user);err!=nil{t.Fatal(err)}
 request("POST","appeals/introspect","",token,true,401)
 normal:=base64.RawURLEncoding.EncodeToString(make([]byte,32))
 request("POST","appeals/introspect","",normal,true,401)
 staffHold:=first;staffHold.Subject=staff;staffHold.CaseID="22112233445566778899aabbccddeeff"
 if err=p.SetAccountPenalty(ctx,staff,staffHold);!errors.Is(err,ErrConflict){t.Fatal("staff penalty",err)}
 release:=first;release.Version=2;release.Active=&no
 if err=p.SetAccountPenalty(ctx,user,release);err!=nil{t.Fatal(err)}
 if err=p.SetAccountPenalty(ctx,user,first);err!=nil{t.Fatal(err)}
 if _,err=p.Credential(ctx,"user@example.com");!errors.Is(err,ErrMissing){t.Fatal("second hold lost",err)}
 if err=p.AdminSetStatus(ctx,at,user,true,"manual hold");err!=nil{t.Fatal(err)}
 // Advance the fixture expiry instead of sleeping. Identity evaluates the
 // expiry directly, independently of any delivery worker.
 if _,err=db.ExecContext(ctx,"UPDATE account_penalties SET expires_at=now()-interval '1 second' WHERE case_id=$1",second.CaseID);err!=nil{t.Fatal(err)}
 if _,err=p.Credential(ctx,"user@example.com");!errors.Is(err,ErrMissing){t.Fatal("manual hold lost",err)}
 if err=p.AdminSetStatus(ctx,at,user,false,"manual release");err!=nil{t.Fatal(err)}
 cred,err=p.Credential(ctx,"user@example.com");if err!=nil{t.Fatal("expiration did not restore eligibility",err)}
 if _,err=p.Session(ctx,ut);!errors.Is(err,ErrMissing){t.Fatal("old session revived",err)}
 if err=p.CreateSession(ctx,ut,user,cred.Version,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 stats,err=p.AdminAccountStats(ctx,at);if err!=nil||stats.Suspended!=0{t.Fatal(stats,err)}
}
