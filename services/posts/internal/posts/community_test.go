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

 "github.com/SrTristeSad/Layout/packages/communityclient"
 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type communityFake struct{access communityclient.Access;err error}
func(f *communityFake) Check(context.Context,string,string)(communityclient.Access,error){return f.access,f.err}
type communityPostFake struct{attachmentFake}
func(f *communityPostFake) CommunityTimeline(context.Context,string,feedkit.Cursor,int)([]Post,error){return []Post{f.p},nil}
func(f *communityPostFake) UpdateCommunity(_ context.Context,p Post)(Post,error){if f.p.ID!=p.ID||f.p.AuthorID!=p.AuthorID||f.p.CommunityID!=p.CommunityID{return Post{},ErrMissing};f.p.Body=p.Body;return f.p,nil}
func TestCommunityPostAPI(t *testing.T){
 s:=&communityPostFake{attachmentFake:attachmentFake{fakeStore:fakeStore{p:Post{ID:a,AuthorID:b,CommunityID:c,Visibility:"private",Body:"secret",MediaIDs:[]string{c}}}}}
 auth:=&fakeAuth{actor:a};social:=&fakeSocial{relations:map[string]socialclient.Relation{}}
 access:=&communityFake{access:communityclient.Access{Kind:"group"}}
 h:=NewWithCommunity(s,auth,social,&mediaFake{owner:b},nil,access)
 send:=func(method,path,body string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1"+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");r.Header.Set("Authorization","Bearer test")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())};return w.Body.String()
 }
 post:="/posts/"+a;timeline:="/communities/"+c+"/posts"
 send("GET",post,"",404);send("GET",post+"/media/"+c,"",404);send("GET",timeline,"",404)
 auth.actor=b;send("GET",post,"",404);send("PUT",post+"/media",`{"media_ids":[]}`,404)
 auth.actor=a;access.access.Read=true;send("GET",post,"",200)
 send("PUT",post+"/reaction",`{"kind":"like"}`,403)
 send("POST",timeline,`{"body":"new"}`,403)
 social.relations[b]=socialclient.Relation{Blocked:true}
 send("GET",post,"",404)
 if strings.Contains(send("GET",timeline,"",200),"secret"){t.Fatal("blocked author leaked")}
 social.relations[b]=socialclient.Relation{}
 access.access.Interact=true;send("PUT",post+"/reaction",`{"kind":"like"}`,204)
 access.err=communityclient.ErrUnavailable;send("GET",post,"",503);access.err=nil
 access.access.Publish=true;send("POST",timeline,`{"body":"new"}`,201)
 if s.p.CommunityID!=c||s.p.AuthorID!=a||s.p.Visibility!="private"{t.Fatal(s.p)}
}
func TestPostgresCommunityPosts(t *testing.T){
 dsn:=os.Getenv("POSTS_TEST_DATABASE_URL");if dsn==""{t.Skip("requires disposable PostgreSQL database")}
 db,err:=sql.Open("postgres",dsn);if err!=nil{t.Fatal(err)};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 p:=Postgres{DB:db};if err=p.Migrate(ctx);err!=nil{t.Fatal(err)}
 id,err:=newID();if err!=nil{t.Fatal(err)}
 v,err:=p.Create(ctx,Post{ID:id,AuthorID:a,CommunityID:c,Visibility:"private",Body:"scoped"});if err!=nil||v.CommunityID!=c{t.Fatal(v,err)}
 defer db.Exec("DELETE FROM posts WHERE id=$1",id)
 if _,err=p.Update(ctx,Post{ID:id,AuthorID:a,Visibility:"public",Body:"leak"});!errors.Is(err,ErrMissing){t.Fatal("personal update",err)}
 own,err:=p.Own(ctx,a,"",50);if err!=nil{t.Fatal(err)};for _,post:=range own{if post.ID==id{t.Fatal("personal listing leak")}}
 feed,err:=p.FeedPosts(ctx,feedkit.Query{Viewer:a,Limit:50});if err!=nil{t.Fatal(err)};for _,post:=range feed{if post.ID==id{t.Fatal("personal feed leak")}}
 items,err:=p.CommunityTimeline(ctx,c,feedkit.Cursor{},50);if err!=nil||len(items)!=1||items[0].ID!=id{t.Fatal(items,err)}
 if _,err=p.UpdateCommunity(ctx,Post{ID:id,AuthorID:b,CommunityID:c,Body:"bad"});!errors.Is(err,ErrMissing){t.Fatal("wrong author",err)}
 if _,err=p.UpdateCommunity(ctx,Post{ID:id,AuthorID:a,CommunityID:c,Body:"edited"});err!=nil{t.Fatal(err)}
}
