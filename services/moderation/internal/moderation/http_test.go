package moderation

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
type fakeIdentity struct{actor string;staff,exists bool}
func(f *fakeIdentity) Introspect(context.Context,string)(identityclient.Principal,error){
 p:=identityclient.Principal{AccountID:f.actor,Permissions:[]string{"account.self"}}
 if f.staff{p.Permissions=append(p.Permissions,"moderation.access")};return p,nil
}
func(f *fakeIdentity) AccountExists(context.Context,string)(bool,error){return f.exists,nil}
type fakePosts struct{author string;err error}
func(f *fakePosts) Author(context.Context,string,string)(string,error){return f.author,f.err}
type fakeStore struct{Store;v Case}
func(f *fakeStore) Create(_ context.Context,v Case)(Case,error){v.Status="open";f.v=v;return v,nil}
func(f *fakeStore) Get(context.Context,string)(Case,error){return f.v,nil}
func(f *fakeStore) List(context.Context,string,string,string,int)([]Case,error){return []Case{f.v},nil}
func TestModerationRoutes(t *testing.T){
 auth:=&fakeIdentity{actor:a,exists:true};posts:=&fakePosts{author:b};s:=&fakeStore{}
 h:=New(s,auth,posts)
 send:=func(method,path,body string,session bool,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("X-User-Role","admin")
  if session{r.Header.Set("Authorization","Bearer test")};w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatal(path,w.Code,w.Body.String())};return w.Body.String()
 }
 input:=`{"target_type":"post","target_id":"`+c+`","category":"spam","description":"private report"}`
 send("POST","/reports",input,false,401)
 posts.err=ErrTargetMissing;send("POST","/reports",input,true,404);posts.err=nil
 posts.author=a;send("POST","/reports",input,true,400);posts.author=b
 body:=send("POST","/reports",input,true,201)
 if strings.Contains(body,"reporter_id")||strings.Contains(body,"private report")||s.v.Subject!=b||s.v.Reporter!=a{t.Fatal(body,s.v)}
 send("GET","/cases","",true,403)
 auth.staff=true
 send("GET","/cases/"+s.v.ID,"",true,403)
 auth.actor=d
 send("GET","/cases/"+s.v.ID,"",true,200)
 auth.actor=b;auth.staff=false;s.v.Status="warned";s.v.DecisionNote="private decision";s.v.Assignee=d;s.v.AppealStatus="none"
 body=send("GET","/warnings/me","",true,200)
 for _,secret:=range []string{"reporter_id","private report","private decision","assignee_id"}{if strings.Contains(body,secret){t.Fatal("warning leaked",secret)}}
 send("POST","/warnings/"+s.v.ID+"/appeal",`{"reason":""}`,true,400)
}
func TestPostLookup(t *testing.T){
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/posts/"+c||r.Header.Get("Authorization")!="Bearer test"{t.Error("incorrect lookup");w.WriteHeader(403);return}
  w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"id":"`+c+`","author_id":"`+b+`","body":"not retained"}`))
 }));defer server.Close()
 client,err:=NewPostClient(server.URL);if err!=nil{t.Fatal(err)}
 owner,err:=client.Author(context.Background(),c,"Bearer test");if err!=nil||owner!=b{t.Fatal(owner,err)}
 if _,err=NewPostClient("http://example.com");err==nil{t.Fatal("insecure remote origin")}
}
