package notificationkit

import (
 "crypto/sha256"
 "encoding/hex"
 "regexp"
)
var ID=regexp.MustCompile("^[0-9a-f]{32}$")
var EventID=regexp.MustCompile("^[0-9a-f]{64}$")
type Event struct{
 ID string `json:"event_id"`
 Kind string `json:"kind"`
 Recipient string `json:"recipient_id"`
 Actor string `json:"actor_id"`
 Resource string `json:"resource_id"`
}
func KindAllowed(source,kind string)bool{
 switch source{case "chat":return kind=="message";case "posts":return kind=="comment"||kind=="reaction";case "social":return kind=="follow"||kind=="friend_request"||kind=="friend_accept"}
 return false
}
func(e Event) Valid(source string)bool{return EventID.MatchString(e.ID)&&KindAllowed(source,e.Kind)&&ID.MatchString(e.Recipient)&&ID.MatchString(e.Actor)&&ID.MatchString(e.Resource)&&e.Actor!=e.Recipient}
func MessageEvent(conversation,sender,recipient,clientID string)Event{
 sum:=sha256.Sum256([]byte("chat:message:"+conversation+":"+sender+":"+clientID))
 return Event{ID:hex.EncodeToString(sum[:]),Kind:"message",Recipient:recipient,Actor:sender,Resource:conversation}
}
