package feed

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"

 "github.com/SrTristeSad/Layout/packages/feedkit"
 "github.com/SrTristeSad/Layout/packages/identityclient"
)
const me="00112233445566778899aabbccddeeff"
const friend="11112233445566778899aabbccddeeff"
const follow="22112233445566778899aabbccddeeff"
type authFake struct{err error}
func(a authFake) Introspect(context.Context,string)(identityclient.Principal,error){return identityclient.Principal{AccountID:me,Permissions:[]string{"account.self"}},a.err}
type graphFake struct{calls int;err error;changed bool}
func(g *graphFake) Authors(context.Context,string)([]feedkit.Author,error){
 g.calls++
 if g.changed&&g.calls%2==0{return []feedkit.Author{{ID:follow}},g.err}
 return []feedkit.Author{{ID:friend,Friend:true},{ID:follow}},g.err
}
type postsFake struct{query feedkit.Query;err error}
func(p *postsFake) Posts(_ context.Context,q feedkit.Query)([]feedkit.Post,error){
 p.query=q;now:=time.Now().UTC()
 return []feedkit.Post{{ID:friend,AuthorID:friend,Visibility:"friends",CreatedAt:now},{ID:me,AuthorID:me,Visibility:"private",CreatedAt:now.Add(-time.Second)},{ID:follow,AuthorID:follow,Visibility:"public",CreatedAt:now.Add(-2*time.Second)}},p.err
}
func TestTimeline(t *testing.T){
 graph:=&graphFake{changed:true};posts:=&postsFake{}
 h:=New(authFake{},graph,posts)
 send:=func(handler interface{ServeHTTP(http.ResponseWriter,*http.Request)},query string,authorized bool,want int)*httptest.ResponseRecorder{
  t.Helper();r:=httptest.NewRequest("GET","/internal/v1/timeline"+query,nil)
  if authorized{r.Header.Set("Authorization","Bearer test")};r.Header.Set("X-User-ID",follow)
  w:=httptest.NewRecorder();handler.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",query,w.Code,w.Body.String())};return w
 }
 send(h,"",false,401)
 send(h,"?limit=51",true,400)
 send(h,"?before=bad",true,400)
 send(h,"?limit=2&limit=3",true,400)
 w:=send(h,"?limit=2",true,200)
 var result struct{Items []feedkit.Post `json:"items"`;Next string `json:"next_cursor"`}
 if err:=json.Unmarshal(w.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
 if len(result.Items)!=1||result.Items[0].AuthorID!=me||result.Next==""||posts.query.Viewer!=me||posts.query.Limit!=3{t.Fatal("bad result",result,posts.query)}
 cursor,err:=feedkit.Decode(result.Next);if err!=nil||cursor.ID!=me{t.Fatal("cursor",cursor,err)}
 graph.err=feedkit.ErrGraphLimit;send(h,"",true,409);graph.err=feedkit.ErrUnavailable;send(h,"",true,503)
 send(New(authFake{err:identityclient.ErrInvalidSession},graph,posts),"",true,401)
}
