package social

import (
 "context"
 "net/http"
 "time"

 "github.com/SrTristeSad/Layout/packages/httpkit"
 "github.com/SrTristeSad/Layout/packages/ratelimit"
 "github.com/SrTristeSad/Layout/packages/serviceauth"
)
const maxBlockedPeers=5000
type blockedStore interface{BlockedPeers(context.Context,string)([]string,error)}
func(p Postgres) BlockedPeers(ctx context.Context,viewer string)([]string,error){
 rows,err:=p.DB.QueryContext(ctx,"SELECT CASE WHEN low_id=$1 THEN high_id ELSE low_id END FROM relationship_pairs WHERE (low_id=$1 OR high_id=$1) AND (low_blocks OR high_blocks) LIMIT $2",viewer,maxBlockedPeers+1)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]string{}
 for rows.Next(){var id string;if err=rows.Scan(&id);err!=nil{return nil,err};out=append(out,id)}
 if err=rows.Err();err!=nil{return nil,err}
 if len(out)>maxBlockedPeers{return nil,ErrState}
 return out,nil
}
func registerBlockedPeers(mux *http.ServeMux,store Store,keys *serviceauth.Keyring){
 limit:=ratelimit.New(2400,time.Minute,1)
 mux.HandleFunc("GET /internal/v1/blocked-peers/{id}",func(w http.ResponseWriter,r *http.Request){
  name,ok:=keys.Authenticate(r);if !ok||name!="notifications"{fail(w,403,"service_forbidden");return}
  if ok,_:=limit.Allow(name,time.Now());!ok{fail(w,429,"rate_limited");return}
  id:=r.PathValue("id");if !validID(id){fail(w,400,"invalid_account");return}
  s,ok:=store.(blockedStore);if !ok{fail(w,503,"storage_unavailable");return}
  peers,err:=s.BlockedPeers(r.Context(),id);if err!=nil{fail(w,503,"blocks_unavailable");return}
  httpkit.JSON(w,200,peers)
 })
}
