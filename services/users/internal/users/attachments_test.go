package users

import (
 "context"
 "io"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/SrTristeSad/Layout/packages/mediaclient"
 "github.com/SrTristeSad/Layout/packages/socialclient"
)
const photoID="22112233445566778899aabbccddeeff"
type mediaFake struct{}
func(mediaFake) Exists(_ context.Context,actor,id string)error{
 if actor!=owner||id!=photoID{return mediaclient.ErrMissing};return nil
}
func(m mediaFake) Open(ctx context.Context,actor,id string)(mediaclient.Object,error){
 if err:=m.Exists(ctx,actor,id);err!=nil{return mediaclient.Object{},err}
 return mediaclient.Object{Body:io.NopCloser(strings.NewReader("image")),Type:"image/png",Size:5},nil
}
type socialFake struct{blocked bool}
func(s *socialFake) Check(_ context.Context,_ string,targets []string)(map[string]socialclient.Relation,error){
 out:=map[string]socialclient.Relation{};for _,id:=range targets{out[id]=socialclient.Relation{Blocked:s.blocked}};return out,nil
}
type profileMediaFake struct{fakeStore}
func(s *profileMediaFake) SetMedia(_ context.Context,actor,avatar,cover string)(Profile,error){
 if s.p.AccountID!=actor{return Profile{},ErrMissing};s.p.AvatarID=avatar;s.p.CoverID=cover;return s.p,nil
}
func TestProfileAttachments(t *testing.T){
 s:=&profileMediaFake{fakeStore:fakeStore{p:Profile{AccountID:owner,Username:"alex",Visibility:"private"}}}
 a:=&fakeAuth{id:owner};social:=&socialFake{}
 h:=NewWithMedia(s,a,mediaFake{},social)
 send:=func(method,path,body string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,"/internal/v1/profiles"+path,strings.NewReader(body));r.Header.Set("Authorization","Bearer test");r.Header.Set("Content-Type","application/json")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=want{t.Fatalf("%s: %d %s",path,w.Code,w.Body.String())};return w.Body.String()
 }
 send("PUT","/me/media",`{"avatar_id":"`+other+`","cover_id":""}`,404)
 send("PUT","/me/media",`{"avatar_id":"`+photoID+`","cover_id":""}`,200)
 a.id=other;send("GET","/by-username/alex/media/avatar","",404)
 s.p.Visibility="public";send("GET","/by-username/alex/media/avatar","",200)
 social.blocked=true;send("GET","/by-username/alex/media/avatar","",404)
 send("GET","/by-username/alex","",404)
 if strings.Contains(send("GET","/search?q=al","",200),photoID){t.Fatal("blocked profile leaked")}
}
