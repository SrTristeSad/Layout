package posts

import (
 "context"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/identityclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type fakeAuth struct{actor string;err error}
func(f *fakeAuth) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:f.actor,Permissions:[]string{"account.self"}},f.err}
type fakeSocial struct{relations map[string]socialclient.Relation;err error}
func(f *fakeSocial) Check(_ context.Context,_ string,targets []string)(map[string]socialclient.Relation,error){out:=map[string]socialclient.Relation{};for _,v:=range targets{out[v]=f.relations[v]};return out,f.err}
type fakeStore struct{Store;p Post;rows []Comment;reactions int}
func(f *fakeStore) Get(context.Context,string)(Post,error){return f.p,nil}
func(f *fakeStore) Create(_ context.Context,p Post)(Post,error){f.p=p;return p,nil}
func(f *fakeStore) Comments(context.Context,string,string,int)([]Comment,error){return f.rows,nil}
func(f *fakeStore) React(context.Context,string,string,string,int64)error{f.reactions++;return nil}
func TestVisibility(t *testing.T){
 s:=&fakeStore{p:Post{ID:a,AuthorID:b,Body:"secret",Visibility:"friends",Revision:1},rows:[]Comment{{ID:a,AuthorID:b,Body:"visible"},{ID:b,AuthorID:c,Body:"hidden"}}}
 auth:=&fakeAuth{actor:a};social:=&fakeSocial{relations:map[string]socialclient.Relation{}}
 h:=New(s,auth,social)
 send:=func(method,path,body string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/posts"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("Authorization","Bearer test");r.Header.Set("X-User-ID",b)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())};return w.Body.String()
 }
 send("GET","/"+a,"",404)
 social.relations[b]=socialclient.Relation{Friends:true};send("GET","/"+a,"",200)
 social.relations[c]=socialclient.Relation{Blocked:true}
 result:=send("GET","/"+a+"/comments","",200)
 if strings.Contains(result,"hidden")||!strings.Contains(result,"visible"){t.Fatal("comment privacy",result)}
 social.relations[b]=socialclient.Relation{Blocked:true};send("PUT","/"+a+"/reaction",`{"kind":"like"}`,404)
 if s.reactions!=0{t.Fatal("blocked reaction")}
 social.err=socialclient.ErrUnavailable;send("GET","/"+a,"",503);social.err=nil
 s.p.Visibility="private";send("GET","/"+a,"",404)
 auth.actor=b;send("GET","/"+a,"",200)
 auth.actor=a;send("POST","",`{"body":"hello","author_id":"fake"}`,400)
 send("POST","",`{"body":"hello"}`,201)
 if s.p.AuthorID!=a||s.p.Visibility!="private"{t.Fatal("unsafe create defaults")}
}
