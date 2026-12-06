package gateway

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"

 "github.com/gorilla/websocket"
)
func TestChatSocketProxy(t *testing.T){
 id:="00112233445566778899aabbccddeeff"
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/internal/v1/conversations/"+id+"/stream"||r.Header.Get("X-Layout-Service-Key")!=""{t.Error("invalid upstream route")}
  u:=websocket.Upgrader{}
  c,err:=u.Upgrade(w,r,nil);if err!=nil{return};defer c.Close()
  kind,body,err:=c.ReadMessage();if err==nil{_=c.WriteMessage(kind,body)}
 }));defer upstream.Close()
 h,err:=NewWithChat(upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL,upstream.URL);if err!=nil{t.Fatal(err)}
 gateway:=httptest.NewServer(h);defer gateway.Close()
 endpoint:="ws"+strings.TrimPrefix(gateway.URL,"http")+"/api/v1/chat/conversations/"+id+"/stream"
 c,_,err:=websocket.DefaultDialer.Dial(endpoint,http.Header{"X-Layout-Service-Key":{"spoof"}});if err!=nil{t.Fatal(err)};defer c.Close()
 if err=c.WriteMessage(websocket.TextMessage,[]byte("test"));err!=nil{t.Fatal(err)}
 _,body,err:=c.ReadMessage();if err!=nil||string(body)!="test"{t.Fatal(string(body),err)}
}
