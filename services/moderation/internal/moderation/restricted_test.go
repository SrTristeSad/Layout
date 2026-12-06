package moderation

import(
 "context"
 "net/http/httptest"
 "strings"
 "testing"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type restrictedIdentity struct{fakeIdentity}
func(f *restrictedIdentity) Introspect(ctx context.Context,auth string)(identityclient.Principal,error){
 if auth=="Bearer restricted"{return identityclient.Principal{},identityclient.ErrInvalidSession}
 return f.fakeIdentity.Introspect(ctx,auth)
}
func(f *restrictedIdentity) AppealSubject(_ context.Context,auth string)(string,error){
 if auth!="Bearer restricted"{return "",identityclient.ErrInvalidSession};return f.actor,nil
}
type restrictedStore struct{fakeStore;actor,filter string}
func(s *restrictedStore) List(_ context.Context,actor,filter,after string,limit int)([]Case,error){
 s.actor=actor;s.filter=filter
 if actor!=s.v.Subject{return []Case{},nil};return []Case{s.v},nil
}
func(s *restrictedStore) Change(_ context.Context,id,actor,action,note string)(Case,error){
 if id!=s.v.ID||actor!=s.v.Subject{return Case{},ErrMissing}
 if action!="appeal"{return Case{},ErrForbidden}
 if s.v.AppealStatus!="none"{return Case{},ErrState}
 s.v.AppealStatus="pending";s.v.AppealText=note;return s.v,nil
}
func TestRestrictedAppeals(t *testing.T){
 auth:=&restrictedIdentity{fakeIdentity:fakeIdentity{actor:b,staff:true}}
 s:=&restrictedStore{fakeStore:fakeStore{v:Case{ID:c,Reporter:a,Subject:b,TargetType:"account",Target:b,Category:"spam",Status:"warned",AppealStatus:"none",Description:"private allegation",DecisionNote:"private decision",Assignee:d}}}
 h:=New(s,auth,nil)
 send:=func(method,path,body,token string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  if token!=""{r.Header.Set("Authorization","Bearer "+token)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(path,w.Code,w.Body.String())};return w.Body.String()
 }
 send("GET","/appeals/warnings","","",401)
 send("GET","/appeals/warnings","","normal",401)
 body:=send("GET","/appeals/warnings","","restricted",200)
 if s.actor!=b||s.filter!="warnings"{t.Fatal(s.actor,s.filter)}
 for _,secret:=range []string{"reporter_id","private allegation","private decision","assignee_id"}{if strings.Contains(body,secret){t.Fatal(body)}}
 send("POST","/appeals/warnings/"+d,`{"reason":"review"}`,"restricted",404)
 send("POST","/appeals/warnings/"+c,`{"reason":"review"}`,"restricted",200)
 send("POST","/appeals/warnings/"+c,`{"reason":"again"}`,"restricted",409)
 send("GET","/cases","","restricted",401)
 send("GET","/reports/me","","restricted",401)
 send("POST","/reports","{}","restricted",401)
 send("PUT","/cases/"+c+"/action","{}","restricted",401)
}
