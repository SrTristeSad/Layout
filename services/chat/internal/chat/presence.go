package chat

import (
 "sync"
 "time"
)

const typingTTL=6*time.Second

// Ephemeral state is deliberately scoped to a single conversation and
// process. Only authorized streams join. The hub never stores message
// bodies or session credentials; wakeups carry no data.
type PeerState struct{
 Online bool `json:"peer_online"`
 Typing bool `json:"peer_typing"`
}
type subscription struct{
 conversation,actor string
 wake chan struct{}
 typingUntil time.Time
}
type presenceHub struct{
 mu sync.Mutex
 rooms map[string]map[*subscription]struct{}
}
func newPresenceHub()*presenceHub{return &presenceHub{rooms:map[string]map[*subscription]struct{}{}}}
func(h *presenceHub) notifyLocked(id string){
 for s:=range h.rooms[id]{select{case s.wake<-struct{}{}:default:}}
}
func(h *presenceHub) notify(id string){h.mu.Lock();defer h.mu.Unlock();h.notifyLocked(id)}
func(h *presenceHub) join(id,actor string)*subscription{
 h.mu.Lock();defer h.mu.Unlock()
 s:=&subscription{conversation:id,actor:actor,wake:make(chan struct{},1)}
 if h.rooms[id]==nil{h.rooms[id]=map[*subscription]struct{}{}}
 h.rooms[id][s]=struct{}{}
 h.notifyLocked(id)
 return s
}
func(h *presenceHub) leave(s *subscription){
 h.mu.Lock();defer h.mu.Unlock()
 delete(h.rooms[s.conversation],s)
 if len(h.rooms[s.conversation])==0{delete(h.rooms,s.conversation);return}
 h.notifyLocked(s.conversation)
}
func(h *presenceHub) typing(s *subscription,active bool,now time.Time){
 h.mu.Lock();defer h.mu.Unlock()
 if _,ok:=h.rooms[s.conversation][s];!ok{return}
 was:=now.Before(s.typingUntil)
 if active{s.typingUntil=now.Add(typingTTL)}else{s.typingUntil=time.Time{}}
 if was!=active{h.notifyLocked(s.conversation)}
}
func(h *presenceHub) peer(s *subscription,now time.Time)PeerState{
 h.mu.Lock();defer h.mu.Unlock()
 var state PeerState
 for other:=range h.rooms[s.conversation]{
  if other.actor==s.actor{continue}
  state.Online=true
  if now.Before(other.typingUntil){state.Typing=true}
 }
 return state
}
