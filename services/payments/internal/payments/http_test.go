package payments

import(
 "context"
 "net/http/httptest"
 "strings"
 "testing"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
const a="00112233445566778899aabbccddeeff"
const b="11112233445566778899aabbccddeeff"
const c="22112233445566778899aabbccddeeff"
type fakeIdentity struct{admin,exists bool;err error}
func(f *fakeIdentity) Introspect(context.Context,string)(identityclient.Principal,error){
 p:=identityclient.Principal{AccountID:a,Permissions:[]string{"account.self"}}
 if f.admin{p.Permissions=append(p.Permissions,"administration.access")};return p,f.err
}
func(f *fakeIdentity) AccountExists(context.Context,string)(bool,error){return f.exists,nil}
type fakeStore struct{Store;owner string;cmd Command;calls int}
func(f *fakeStore) Balance(_ context.Context,owner string)(int64,error){f.owner=owner;return 42,nil}
func(f *fakeStore) Apply(_ context.Context,cmd Command)(Entry,error){f.cmd=cmd;f.calls++;return Entry{Seq:1,Command:cmd},nil}
func TestPaymentAuthorization(t *testing.T){
 auth:=&fakeIdentity{exists:true};s:=&fakeStore{};h:=New(s,auth)
 send:=func(method,path,body string,session bool,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("X-User-ID",b);r.Header.Set("X-User-Role","admin")
  if session{r.Header.Set("Authorization","Bearer test")};w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(path,w.Code,w.Body.String())};return w.Body.String()
 }
 send("GET","/wallet","",false,401)
 body:=send("GET","/wallet?account_id="+b,"",true,200);if s.owner!=a||!strings.Contains(body,`"redeemable":false`){t.Fatal(body,s.owner)}
 grant:=`{"request_id":"`+c+`","account_id":"`+b+`","amount":10,"reason":"seed"}`
 send("POST","/admin/grants",grant,true,403)
 transfer:=`{"request_id":"`+c+`","recipient_id":"`+b+`","amount":10}`
 send("POST","/transfers",strings.Replace(transfer,`"amount":10`,`"amount":1.5`,1),true,400)
 send("POST","/transfers",strings.Replace(transfer,b,a,1),true,400)
 send("POST","/transfers",strings.Replace(transfer,`"amount":10`,`"amount":10,"actor_id":"`+b+`"`,1),true,400)
 auth.exists=false;send("POST","/transfers",transfer,true,404);auth.exists=true
 send("POST","/transfers",transfer,true,200)
 if s.cmd.Actor!=a||s.cmd.Debit!=a||s.cmd.Credit!=b||s.cmd.Amount!=10{t.Fatal(s.cmd)}
 auth.admin=true;send("POST","/admin/grants",grant,true,200)
 if s.cmd.Actor!=a||s.cmd.Debit!=Treasury||s.cmd.Credit!=b||s.cmd.Kind!="grant"{t.Fatal(s.cmd)}
 auth.exists=false;send("POST","/admin/revocations",grant,true,200)
 if s.cmd.Debit!=b||s.cmd.Credit!=Treasury||s.cmd.Kind!="revoke"{t.Fatal(s.cmd)}
 auth.err=identityclient.ErrInvalidSession;send("GET","/wallet","",true,401)
 if s.calls!=3{t.Fatal(s.calls)}
}
