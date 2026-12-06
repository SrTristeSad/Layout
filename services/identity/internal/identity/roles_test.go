package identity

import (
 "context"
 "database/sql"
 "encoding/hex"
 "errors"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"
)

type roleMemory struct{memory; access Access; err error; changes int}
func(m *roleMemory) Access(context.Context,[]byte)(Access,error){return m.access,m.err}
func(m *roleMemory) ChangeRole(context.Context,[]byte,string,string,bool)error{m.changes++;return m.err}
func TestRoleRoutes(t *testing.T){
 m:=&roleMemory{access:Access{AccountID:"a",Roles:[]string{"user"},Permissions:[]string{"account.self"}}}
 h:=New(m)
 send:=func(method,path,body,token string,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/"+path,strings.NewReader(body))
  r.Header.Set("Content-Type","application/json");r.Header.Set("X-User-Role","admin")
  if token!=""{r.Header.Set("Authorization","Bearer "+token)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 token:=strings.Repeat("A",43)
 body:=`{"account_id":"00112233445566778899aabbccddeeff","role":"moderator"}`
 send("GET","permissions","","",401)
 send("GET","permissions","",token,200)
 send("POST","roles/grant",body,token,403)
 if m.changes!=0{t.Fatal("unauthorized change")}
 m.access.Permissions=append(m.access.Permissions,"identity.roles.manage")
 send("POST","roles/grant",body,token,204)
 send("POST","roles/revoke",body,token,204)
 send("POST","roles/grant",`{"account_id":"bad","role":"admin"}`,token,400)
 if m.changes!=2{t.Fatal("wrong number of authorized changes")}
}
func TestPostgresRoles(t *testing.T){
 dsn:=os.Getenv("IDENTITY_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 db.SetMaxOpenConns(1)
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 b,err:=randomBytes(8);if err!=nil{t.Fatal(err)}
 schema:="role_test_"+hex.EncodeToString(b)
 if _,err=db.ExecContext(ctx,"CREATE SCHEMA "+schema);err!=nil{t.Fatal(err)}
 defer db.Exec("DROP SCHEMA "+schema+" CASCADE")
 if _,err=db.ExecContext(ctx,"SET search_path TO "+schema);err!=nil{t.Fatal(err)}
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 makeAccount:=func(email string,verified bool)(string,[]byte){
  t.Helper();idraw,err:=randomBytes(16);if err!=nil{t.Fatal(err)};id:=hex.EncodeToString(idraw)
  c:=Credential{Account:Account{ID:id,Email:email},Salt:make([]byte,16),Hash:make([]byte,32),Iterations:iterations}
  if err=p.Create(ctx,c);err!=nil{t.Fatal(err)}
  if verified{if _,err=db.ExecContext(ctx,"UPDATE accounts SET email_verified_at=now() WHERE id=$1",id);err!=nil{t.Fatal(err)}}
  token,err:=randomBytes(32);if err!=nil{t.Fatal(err)}
  if err=p.CreateSession(ctx,token,id,1,time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
  return id,token
 }
 admin,at:=makeAccount("admin@example.com",true)
 user,ut:=makeAccount("user@example.com",true)
 unverified,_:=makeAccount("unverified@example.com",false)
 if err=p.BootstrapAdmin(ctx,unverified);!errors.Is(err,ErrForbidden){t.Fatalf("unverified bootstrap: %v",err)}
 if err=p.BootstrapAdmin(ctx,admin);err!=nil{t.Fatal(err)}
 if err=p.BootstrapAdmin(ctx,user);!errors.Is(err,ErrBootstrap){t.Fatalf("second bootstrap: %v",err)}
 if err=p.ChangeRole(ctx,ut,user,"admin",true);!errors.Is(err,ErrForbidden){t.Fatalf("self escalation: %v",err)}
 if err=p.ChangeRole(ctx,at,unverified,"moderator",true);!errors.Is(err,ErrForbidden){t.Fatalf("unverified staff: %v",err)}
 if err=p.ChangeRole(ctx,at,admin,"admin",false);!errors.Is(err,ErrForbidden){t.Fatalf("self revoke: %v",err)}
 if err=p.ChangeRole(ctx,at,user,"moderator",true);err!=nil{t.Fatal(err)}
 a,err:=p.Access(ctx,ut);if err!=nil||!has(a.Permissions,"moderation.access")||has(a.Permissions,"identity.roles.manage"){t.Fatalf("moderator access: %+v %v",a,err)}
 if err=p.ChangeRole(ctx,at,user,"admin",true);err!=nil{t.Fatal(err)}
 if err=p.ChangeRole(ctx,ut,admin,"admin",false);err!=nil{t.Fatal(err)}
 a,err=p.Access(ctx,at);if err!=nil||has(a.Permissions,"identity.roles.manage"){t.Fatalf("revoked access: %+v %v",a,err)}
 if err=p.ChangeRole(ctx,at,user,"moderator",false);!errors.Is(err,ErrForbidden){t.Fatalf("stale authority: %v",err)}
 var count int
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM role_audit").Scan(&count);err!=nil||count!=4{t.Fatalf("audit count: %d %v",count,err)}
}
func has(values []string,value string)bool{for _,v:=range values{if v==value{return true}};return false}
