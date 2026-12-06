// Package ratelimit implements bounded, process-local fixed-window limits.
package ratelimit

import (
 "sync"
 "time"
)

type bucket struct {
 count int
 until time.Time
}
type Limiter struct {
 mu sync.Mutex
 entries map[string]bucket
 limit, capacity int
 window time.Duration
 nextSweep time.Time
}
func New(limit int, window time.Duration, capacity int) *Limiter {
 if limit<1 || window<=0 || capacity<1 { panic("invalid rate limiter configuration") }
 return &Limiter{entries:make(map[string]bucket),limit:limit,window:window,capacity:capacity}
}
// Allow counts an attempt. A saturated map rejects new keys rather than
// evicting active buckets and letting attackers reset their own limits.
func (l *Limiter) Allow(key string, now time.Time) (bool,time.Duration) {
 l.mu.Lock()
 defer l.mu.Unlock()
 if !now.Before(l.nextSweep) {
  for k,b:=range l.entries { if !now.Before(b.until) { delete(l.entries,k) } }
  l.nextSweep=now.Add(l.window)
 }
 b,ok:=l.entries[key]
 if ok && !now.Before(b.until) { delete(l.entries,key);ok=false }
 if !ok {
  if len(l.entries)>=l.capacity {
   // Sweep once on saturation to reclaim windows expired since last sweep.
   for k,v:=range l.entries { if !now.Before(v.until){delete(l.entries,k)} }
   if len(l.entries)>=l.capacity { return false,l.window }
  }
  b=bucket{until:now.Add(l.window)}
 }
 if b.count>=l.limit { return false,b.until.Sub(now) }
 b.count++
 l.entries[key]=b
 return true,0
}
