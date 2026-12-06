package ratelimit

import (
 "sync"
 "sync/atomic"
 "testing"
 "time"
)
func TestWindowAndCapacity(t *testing.T){
 l:=New(2,time.Minute,1)
 now:=time.Unix(1000,0)
 for i:=0;i<2;i++{if ok,_:=l.Allow("a",now);!ok{t.Fatal("unexpected limit")}}
 if ok,retry:=l.Allow("a",now.Add(time.Second));ok||retry!=59*time.Second{t.Fatal("wrong limit")}
 if ok,_:=l.Allow("b",now);ok{t.Fatal("capacity exceeded")}
 if ok,_:=l.Allow("b",now.Add(time.Minute));!ok{t.Fatal("expired key not reclaimed")}
}
func TestConcurrentLimit(t *testing.T){
 l:=New(10,time.Minute,100)
 now:=time.Now()
 var wg sync.WaitGroup
 var allowed atomic.Int32
 for i:=0;i<100;i++{wg.Add(1);go func(){defer wg.Done();if ok,_:=l.Allow("a",now);ok{allowed.Add(1)}}()}
 wg.Wait()
 if allowed.Load()!=10{t.Fatalf("allowed %d",allowed.Load())}
}
