package posts

import (
 "context"
 "io"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
type mediaFake struct{owner string;opened int}
func(m *mediaFake) Exists(_ context.Context,owner,id string)error{
 if owner!=m.owner||id!=c{return mediaclient.ErrMissing};return nil
}
func(m *mediaFake) Open(ctx context.Context,owner,id string)(mediaclient.Object,error){
 if err:=m.Exists(ctx,owner,id);err!=nil{return mediaclient.Object{},err}
 m.opened++;return mediaclient.Object{Body:io.NopCloser(strings.NewReader("image")),Type:"image/png",Size:5},nil
}
type attachmentFake struct{fakeStore}
func(s *attachmentFake) SetMedia(_ context.Context,id,actor string,ids []string)(Post,error){
 if s.p.ID!=id||s.p.AuthorID!=actor{return Post{},ErrMissing}
 s.p.MediaIDs=ids;s.p.Revision++;return s.p,nil
}
func TestPostAttachments(t *testing.T){
 s:=&attachmentFake{fakeStore:fakeStore{p:Post{ID:a,AuthorID:a,Visibility:"friends",Revision:1}}}
 auth:=&fakeAuth{actor:a};social:=&fakeSocial{relations:map[string]socialclient.Relation{}}
 media:=&mediaFake{owner:a};h:=NewWithMedia(s,auth,social,media)
 send:=func(method,path,body string,want int){
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/posts/"+a+path,strings.NewReader(body))
  r.Header.Set("Authorization","Bearer test");r.Header.Set("Content-Type","application/json")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())}
 }
 send("PUT","/media",`{"media_ids":["`+b+`"]}`,404)
 send("PUT","/media",`{"media_ids":["`+c+`","`+c+`"]}`,400)
 send("PUT","/media",`{"media_ids":["`+c+`"]}`,200)
 auth.actor=b;send("GET","/media/"+c,"",404)
 social.relations[a]=socialclient.Relation{Friends:true};send("GET","/media/"+c,"",200)
 social.relations[a]=socialclient.Relation{Friends:true,Blocked:true};send("GET","/media/"+c,"",404)
 send("PUT","/media",`{"media_ids":[]}`,404)
 auth.actor=a;send("PUT","/media",`{"media_ids":[]}`,200)
 send("GET","/media/"+c,"",404)
 if media.opened!=1{t.Fatalf("unexpected reads %d",media.opened)}
}
