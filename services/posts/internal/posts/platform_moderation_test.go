package posts

import (
 "context"
 "database/sql"
 "errors"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
func TestPlatformHolds(t *testing.T){
 dsn:=os.Getenv("POSTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 defer db.Exec("DELETE FROM posts WHERE id=$1",id)
 if _,err=p.Create(ctx,Post{ID:id,AuthorID:a,Visibility:"public",Body:"test"});err!=nil{t.Fatal(err)}
 yes,no:=true,false
 first:=PlatformHold{Case:b,Subject:a,Actor:c,Version:1,Active:&yes}
 second:=first;second.Case=c
 if err=p.SetPlatformHold(ctx,id,first);err!=nil{t.Fatal(err)}
 if err=p.SetPlatformHold(ctx,id,first);err!=nil{t.Fatal(err)}
 if err=p.SetPlatformHold(ctx,id,second);err!=nil{t.Fatal(err)}
 v,err:=p.Get(ctx,id);if err!=nil||!v.PlatformHidden||v.Revision!=3{t.Fatal(v,err)}
 if _,err=p.Update(ctx,Post{ID:id,AuthorID:a,Body:"edit",Visibility:"public"});!errors.Is(err,ErrMissing){t.Fatal(err)}
 if _,err=p.SetMedia(ctx,id,a,[]string{b});!errors.Is(err,ErrMissing){t.Fatal(err)}
 own,err:=p.Own(ctx,a,"",50);if err!=nil{t.Fatal(err)};for _,v:=range own{if v.ID==id{t.Fatal("hidden own post")}}
 feed,err:=p.FeedPosts(ctx,feedkit.Query{Viewer:a,Limit:50});if err!=nil{t.Fatal(err)};for _,v:=range feed{if v.ID==id{t.Fatal("hidden feed")}}
 restore:=first;restore.Version=2;restore.Active=&no
 if err=p.SetPlatformHold(ctx,id,restore);err!=nil{t.Fatal(err)}
 if err=p.SetPlatformHold(ctx,id,first);err!=nil{t.Fatal(err)}
 v,err=p.Get(ctx,id);if err!=nil||!v.PlatformHidden||v.Revision!=4{t.Fatal(v,err)}
 restore.Case=c
 if err=p.SetPlatformHold(ctx,id,restore);err!=nil{t.Fatal(err)}
 v,err=p.Get(ctx,id);if err!=nil||v.PlatformHidden{t.Fatal(v,err)}
 if err=p.SetPlatformHold(ctx,id,second);err!=nil{t.Fatal(err)}
 v,err=p.Get(ctx,id);if err!=nil||v.PlatformHidden{t.Fatal("old command revived hold",v,err)}
 bad:=first;bad.Subject=b;bad.Version=3
 if err=p.SetPlatformHold(ctx,id,bad);!errors.Is(err,ErrChanged){t.Fatal(err)}
}
type platformFake struct{fakeStore;calls int}
func(f *platformFake) SetPlatformHold(_ context.Context,_ string,_ PlatformHold)error{f.calls++;return nil}
func TestPlatformHoldAuth(t *testing.T){
 key:=strings.Repeat("ab",32);keys,err:=serviceauth.Parse(`{"moderation":"`+key+`"}`);if err!=nil{t.Fatal(err)}
 s:=&platformFake{};h:=NewWithServices(s,&fakeAuth{actor:a},&fakeSocial{},nil,keys)
 body:=`{"case_id":"`+b+`","subject_id":"`+a+`","actor_id":"`+c+`","version":1,"active":true}`
 for _,valid:=range []bool{false,true}{
  r:=httptest.NewRequest("PUT","/internal/v1/platform-moderation/posts/"+a,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  if valid{r.Header.Set(serviceauth.NameHeader,"moderation");r.Header.Set(serviceauth.KeyHeader,key)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);want:=403;if valid{want=204};if w.Code!=want{t.Fatal(w.Code,w.Body.String())}
 }
 if s.calls!=1{t.Fatal(s.calls)}
}
